#include "incremental_mel.h"
#include "nlohmann/json.hpp"

#include <chrono>
#include <fstream>
#include <iostream>
#include <stdexcept>

using json = nlohmann::ordered_json;
using windows = std::vector<mtmd_audio_mel>;

static size_t differences(const mtmd_audio_mel & a, const mtmd_audio_mel & b) {
    if (a.n_mel != b.n_mel || a.n_len != b.n_len || a.n_len_org != b.n_len_org || a.data.size() != b.data.size()) {
        throw std::runtime_error("mel shapes differ");
    }
    size_t count = 0;
    for (size_t i = 0; i < a.data.size(); ++i) {
        count += std::memcmp(&a.data[i], &b.data[i], sizeof(float)) != 0;
    }
    return count;
}

static void require_exact(const windows & a, const windows & b, size_t n) {
    if (a.size() != b.size()) { throw std::runtime_error("different window counts"); }
    size_t count = 0;
    for (size_t w = 0; w < a.size(); ++w) { count += differences(a[w], b[w]); }
    if (count) { throw std::runtime_error(std::to_string(n) + " samples: " + std::to_string(count) + " mismatched mel floats"); }
}

template<typename F>
static double timed(F f) {
    const auto start = std::chrono::steady_clock::now();
    if (!f()) { throw std::runtime_error("frontend failed"); }
    return std::chrono::duration<double, std::milli>(std::chrono::steady_clock::now() - start).count();
}

int main(int argc, char ** argv) try {
    if (argc < 4) { throw std::runtime_error("expected thread and trial counts; stdin is mono 16-kHz s16le"); }
    const int threads = std::stoi(argv[1]), trials = std::stoi(argv[2]);
    if (threads < 1 || trials < 1) { throw std::runtime_error("thread and trial counts must be positive"); }
    std::vector<float> pcm;
    for (unsigned char s[2]; std::cin.read(reinterpret_cast<char *>(s), 2);) {
        const int sample = s[0] + 256 * static_cast<int>(s[1]) - (s[1] >= 128 ? 65536 : 0);
        pcm.push_back(static_cast<float>(sample) / 32768.0f);
    }
    if (pcm.empty()) { throw std::runtime_error("empty audio"); }

    ggml_backend_load_all();
    mtmd_backends backend(nullptr, threads, 8192, nullptr, nullptr);
    mtmd_model model;
    auto & h = model.hparams;
    h.n_mel_bins = 128;
    h.audio_sample_rate = 16000;
    h.audio_window_len = h.audio_n_fft = 400;
    h.audio_hop_len = 160;
    mtmd_audio_preprocessor_qwen3a ref(&model);
    ref.initialize();
    ref.mel_config.n_threads = threads;
    ref.mel_config.sched = backend.sched.get();

    // Exercise the reflection boundary, an immutable-prefix mismatch, a shorter
    // request and an identical retry. These calls are outside all measured runs.
    {
        std::vector<float> probe(64001);
        uint32_t rng = 41;
        for (auto & sample : probe) {
            rng = 1664525 * rng + 1013904223;
            sample = static_cast<float>(static_cast<int32_t>(rng >> 16) - 32768) / 32768.0f;
        }
        voxt_incremental_mel cache;
        auto check = [&](size_t n) {
            windows a, b;
            if (!ref.process(probe.data(), n, a, false) || !cache.process(ref.mel_config, probe.data(), n, b)) {
                throw std::runtime_error("boundary frontend failed");
            }
            require_exact(a, b, n);
        };
        for (size_t n : {1, 159, 160, 199, 200, 201, 319, 320, 321, 400, 31999, 32000, 32001, 64001}) { check(n); }
        check(probe.size()); // retry
        probe[13] *= -1.0f;
        check(probe.size()); // same length, changed PCM
        if (cache.reused_frames != 0) { throw std::runtime_error("edited PCM reused"); }
        check(317);
        if (cache.reused_frames != 0) { throw std::runtime_error("shorter request reused"); }
        // A pulse immediately before the old boundary is mirrored there. A real
        // zero tail removes that reflected pulse, so the global peak falls.
        std::fill(probe.begin(), probe.end(), 0.0f);
        for (size_t i = 31920; i < 32000; ++i) { probe[i] = 0.875f; }
        check(32000);
        float edge_peak = cache.current_peak.value;
        check(probe.size());
        if (cache.current_peak.value >= edge_peak) { throw std::runtime_error("right-edge peak failed to decrease"); }
    }

    json report = {{"threads", threads}, {"samples", pcm.size()}, {"trials", trials}, {"steps", json::array()},
                   {"full_ms_trials", json::array()}, {"incremental_ms_trials", json::array()}};
    std::vector<size_t> ends;
    if (argc > 4) {
        for (int i = 4; i < argc; ++i) {
            size_t n = std::stoull(argv[i]);
            if (!n || n > pcm.size() || (!ends.empty() && n <= ends.back())) {
                throw std::runtime_error("end samples must increase and fit the input");
            }
            ends.push_back(n);
        }
    } else {
        for (size_t n = 32000; n < pcm.size(); n += 32000) { ends.push_back(n); }
    }
    if (ends.empty() || ends.back() < pcm.size()) { ends.push_back(pcm.size()); }
    for (int run = -1; run < trials; ++run) {
        voxt_incremental_mel cache;
        double full_total = 0, inc_total = 0;
        windows previous;
        for (size_t step = 0; step < ends.size(); ++step) {
            size_t n = ends[step];
            windows full, incremental;
            auto full_pass = [&] { return ref.process(pcm.data(), n, full, false); };
            auto inc_pass = [&] { return cache.process(ref.mel_config, pcm.data(), n, incremental); };
            double full_ms, inc_ms;
            if (run % 2 == 0) { full_ms = timed(full_pass); inc_ms = timed(inc_pass); }
            else { inc_ms = timed(inc_pass); full_ms = timed(full_pass); }
            require_exact(full, incremental, n);
            if (run == -1) {
                json changed = json::array();
                for (size_t w = 0; w < previous.size(); ++w) {
                    if (previous[w].n_len_org == 800) {
                        std::vector<size_t> changed_frames;
                        const auto & old = previous[w];
                        for (size_t t = 0; t < 800; ++t) {
                            for (size_t m = 0; m < 128; ++m) {
                                const size_t i = m * 800 + t;
                                if (std::memcmp(&old.data[i], &full[w].data[i], sizeof(float)) != 0) {
                                    changed_frames.push_back(800 * w + t);
                                    break;
                                }
                            }
                        }
                        changed.push_back({{"window", w}, {"changed_cells", differences(full[w], old)},
                                           {"changed_frames", changed_frames}, {"cells", old.data.size()}});
                    }
                }
                const size_t begin = step ? ends[step - 1] : 0;
                auto amp_less = [](float a, float b) { return std::abs(a) < std::abs(b); };
                auto peak_pcm = std::max_element(pcm.begin() + begin, pcm.begin() + n, amp_less);
                auto global_pcm = std::max_element(pcm.begin(), pcm.begin() + n, amp_less);
                voxt_incremental_mel::peak chunk_peak;
                const auto & raw = cache.raw_bands();
                for (size_t m = 0; m < raw.size(); ++m) {
                    for (size_t t = (begin + 159) / 160; t < raw[m].size(); ++t) {
                        chunk_peak.observe(raw[m][t], t, m);
                    }
                }
                if (*argv[3] && n == pcm.size()) {
                    std::ofstream file(argv[3], std::ios::binary);
                    file.exceptions(std::ios::badbit | std::ios::failbit);
                    for (const auto & band : raw) {
                        file.write(reinterpret_cast<const char *>(band.data()), band.size() * sizeof(float));
                    }
                    report["matrix"] = {{"dtype", "float32-native-endian"}, {"axes", {"mel_bin", "frame"}},
                                        {"shape", {raw.size(), raw.front().size()}}, {"layout", "row-major"},
                                        {"value", "raw log10-mel (before utterance normalization)"},
                                        {"padding", "no window padding; reflected STFT edges included"}};
                }
                const auto & peak = cache.current_peak;
                report["steps"].push_back({
                    {"samples", n}, {"end_s", n / 16000.0}, {"pcm_chunk_abs_peak", std::abs(*peak_pcm)},
                    {"pcm_chunk_peak_sample", peak_pcm-pcm.begin()}, {"pcm_global_abs_peak", std::abs(*global_pcm)},
                    {"pcm_global_peak_sample", global_pcm-pcm.begin()}, {"raw_log10_mel_max", peak.value},
                    {"raw_log10_mel_floor", double(peak.value) - 8.0}, {"normalized_peak", (double(peak.value) + 4.0) / 4.0},
                    {"normalized_floor", (double(peak.value) - 4.0) / 4.0}, {"peak_frame", peak.frame},
                    {"peak_frame_center_s", peak.frame * .01}, {"peak_mel_bin", peak.band},
                    {"chunk_raw_log10_mel_max", chunk_peak.value}, {"chunk_peak_frame", chunk_peak.frame},
                    {"chunk_peak_mel_bin", chunk_peak.band},
                    {"frames_reused", cache.reused_frames}, {"frames_recomputed", cache.calculated_frames},
                    {"prior_complete_windows", changed}, {"byte_exact", true}, {"full_ms", json::array()}, {"incremental_ms", json::array()}
                });
                previous = std::move(full);
            } else {
                report["steps"][step]["full_ms"].push_back(full_ms);
                report["steps"][step]["incremental_ms"].push_back(inc_ms);
            }
            full_total += full_ms; inc_total += inc_ms;
        }
        if (run >= 0) {
            report["full_ms_trials"].push_back(full_total);
            report["incremental_ms_trials"].push_back(inc_total);
        }
    }
    std::cout << report.dump(2) << '\n';
    return 0;
} catch (const std::exception & e) {
    std::cerr << e.what() << '\n';
    return 1;
}
