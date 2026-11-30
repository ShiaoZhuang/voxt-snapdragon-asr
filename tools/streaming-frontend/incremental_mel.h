// Experiment for the Qwen3-ASR frontend at the llama.cpp revision in sources.lock.json.
// One instance per recording and fixed scheduler/model configuration. Call under the
// same compute lock as the upstream mel graph. Outputs include all padded windows.
#pragma once
#include "mtmd-audio.h"
#include "mtmd-subcontext.h"

#include <algorithm>
#include <cmath>
#include <cstring>
#include <limits>
#include <utility>

class voxt_incremental_mel {
public:
    struct peak {
        float value = -std::numeric_limits<float>::infinity();
        size_t frame = 0, band = 0;

        void observe(float v, size_t t, size_t m) {
            if (v > value || (v == value && (t < frame || (t == frame && m < band)))) {
                value = v;
                frame = t;
                band = m;
            }
        }
    };
    peak current_peak;
    size_t reused_frames = 0;
    size_t calculated_frames = 0;

    // Unpadded log10-mel values; the harness can inspect or export these out of band.
    const std::vector<std::vector<float>> & raw_bands() const { return raw; }

    void reset() { *this = voxt_incremental_mel{}; }

    bool process(const mtmd_audio_mel_config & cfg, const float * pcm, size_t n,
                 std::vector<mtmd_audio_mel> & output) {
        constexpr size_t fft = 400, pad = 200, hop = 160, bands = 128;
        if (!n || !pcm || !cfg.cache || !cfg.sched || cfg.n_fft_bins != 201 ||
                cfg.hop_length != hop || cfg.n_mel != bands || cfg.hann_window_size != fft) {
            return false;
        }
        if (n < previous_pcm.size() || (!previous_pcm.empty() &&
                std::memcmp(pcm, previous_pcm.data(), previous_pcm.size() * sizeof(float)) != 0)) {
            reset();
        }

        const size_t frames = n / hop + 1;
        // Center t*hop reads [center-pad, center+pad). A left reflection
        // reads pcm[pad] for the first frame, which exists only when n > pad.
        const size_t stable = n > pad ? (n - pad) / hop + 1 : 0;
        reused_frames = stable_frames;
        calculated_frames = frames - reused_frames;
        const size_t n_new = calculated_frames;
        std::vector<float> padded((n_new - 1) * hop + fft);
        for (size_t j = 0; j < padded.size(); ++j) {
            const int64_t i = static_cast<int64_t>(reused_frames * hop + j) - static_cast<int64_t>(pad);
            const int64_t index = i < 0 ? -i : (i >= static_cast<int64_t>(n) ? 2 * static_cast<int64_t>(n) - 2 - i : i);
            padded[j] = index >= 0 && index < static_cast<int64_t>(n) ? pcm[index] : 0.0f;
        }
        std::vector<float> tail(n_new * bands);
        if (!mtmd_audio_log_mel(cfg, padded.data(), cfg.cache->hann_window.data(), n_new, tail.data())) {
            return false;
        }

        // A peak from the previous provisional tail must be allowed to decrease.
        // Only frames to the left of both reflection boundaries enter stable_peak.
        peak stable_next = stable_peak;
        current_peak = stable_peak;
        if (raw.empty()) { raw.resize(bands); }
        for (size_t m = 0; m < bands; ++m) {
            auto & row = raw[m];
            row.resize(frames);
            for (size_t t = reused_frames; t < frames; ++t) {
                const float v = tail[m * n_new + t - reused_frames];
                row[t] = v;
                current_peak.observe(v, t, m);
                if (t < stable) { stable_next.observe(v, t, m); }
            }
        }
        stable_frames = stable;
        stable_peak = stable_next;
        previous_pcm.insert(previous_pcm.end(), pcm + previous_pcm.size(), pcm + n);

        const double floor = static_cast<double>(current_peak.value) - 8.0;
        output.clear();
        for (size_t off = 0; off < frames; off += 800) {
            const size_t used = std::min<size_t>(800, frames - off);
            const size_t width = (used + 99) / 100 * 100;
            mtmd_audio_mel win{};
            win.n_mel = bands;
            win.n_len = width;
            win.n_len_org = used;
            win.data.assign(bands * width, 0.0f);
            for (size_t m = 0; m < bands; ++m) {
                for (size_t t = 0; t < used; ++t) {
                    win.data[m * width + t] = (std::max(static_cast<double>(raw[m][off + t]), floor) + 4.0) / 4.0;
                }
            }
            output.push_back(std::move(win));
        }
        return true;
    }
private:
    std::vector<float> previous_pcm;
    std::vector<std::vector<float>> raw;
    size_t stable_frames = 0;
    peak stable_peak;
};
