// Included only in the probe's copy of mtmd.cpp, after the internal types are complete.
#include "incremental_probe_api.h"
#include "incremental_mel.h"

struct voxt_mel_cache {
    voxt_incremental_mel features;
    mtmd_context * owner = nullptr;
    ggml_backend_sched_t scheduler = nullptr;
    int threads = 0;
};

voxt_mel_cache * voxt_mel_cache_new() { return new voxt_mel_cache; }
void voxt_mel_cache_free(voxt_mel_cache * cache) { delete cache; }

bool voxt_mel_prepare(mtmd_context * ctx, mtmd_input_chunk * chunk, voxt_mel_cache * cache,
                      bool verify, voxt_mel_measurement & stats) {
    auto * audio = chunk->tokens_audio.get();
    if (!ctx->ctx_a || ctx->ctx_a->model.proj_type != PROJECTOR_TYPE_QWEN3A || !ctx->audio_preproc ||
        !audio || audio->source_idx || audio->track || !audio->source) {
        return false;
    }
    std::lock_guard<std::mutex> lock(ctx->compute_mutex);
    auto & src = *audio->source;
    const auto & cfg = ctx->audio_preproc->mel_config;
    if (!src.needs_compute() || src.samples.size() > 60 * 16000 || !cfg.sched || cfg.sample_rate != 16000) {
        return false;
    }
    if (cache->owner != ctx || cache->scheduler != cfg.sched || cache->threads != cfg.n_threads) {
        cache->features.reset();
        cache->owner = ctx;
        cache->scheduler = cfg.sched;
        cache->threads = cfg.n_threads;
    }
    // A backend can choose a different kernel when the tail graph has fewer frames.
    // Any scheduler with an unvalidated non-CPU backend always requires exact shadow verification.
    for (int i = 0; i < ggml_backend_sched_get_n_backends(cfg.sched); ++i) {
        const auto backend = ggml_backend_sched_get_backend(cfg.sched, i);
        const auto device = ggml_backend_get_device(backend);
        if (!device || ggml_backend_dev_type(device) != GGML_BACKEND_DEVICE_TYPE_CPU) {
            verify = true;
        }
    }

    std::vector<mtmd_audio_mel> candidate;
    if (!cache->features.process(cfg, src.samples.data(), src.samples.size(), candidate) ||
        candidate.empty() || candidate.size() != src.entries.size()) {
        return false;
    }
    stats.reused_frames = cache->features.reused_frames;
    stats.computed_frames = cache->features.calculated_frames;
    for (size_t i = 0; i < candidate.size(); ++i) {
        const auto & w = candidate[i];
        const auto & entry = src.entries[i];
        if (entry.nx() != w.n_len || entry.ny() != w.n_mel || entry.audio_n_ctx != w.n_ctx ||
            w.data.size() != static_cast<size_t>(entry.nx()) * entry.ny()) {
            return false;
        }
    }
    if (verify) {
        // Keep the original lazy source intact if the reference path throws or fails.
        auto reference = src;
        if (!ctx->audio_preproc->compute(reference)) {
            return false;
        }
        src = std::move(reference);
        stats.reference_checked = true;
        if (src.entries.size() != candidate.size()) {
            stats.reference_mismatch = true;
            return false;
        }
        for (size_t i = 0; i < candidate.size(); ++i) {
            const auto & ref = src.entries[i].get_ro_buf();
            const auto & test = candidate[i].data;
            if (src.entries[i].nx() != candidate[i].n_len || src.entries[i].ny() != candidate[i].n_mel ||
                src.entries[i].audio_n_ctx != candidate[i].n_ctx || ref.size() != test.size() ||
                std::memcmp(ref.data(), test.data(), ref.size() * sizeof(float))) {
                stats.reference_mismatch = true;
                return false; // Downstream consumers already have the authoritative full result.
            }
        }
        return true;
    }
    // Build the replacement before committing changes to the lazy source.
    auto entries = src.entries;
    for (size_t i = 0; i < candidate.size(); ++i) {
        entries[i].cpy_buf(candidate[i].data);
    }
    src.entries.swap(entries);
    std::vector<float>().swap(src.samples);
    return true;
}
