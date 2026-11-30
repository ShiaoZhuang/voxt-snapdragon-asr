    // One bounded cache per slot. The decoder and acoustic-window caches have independent lifetimes.
    std::shared_ptr<voxt_mel_cache> incremental_features;
    std::string incremental_session;
    int32_t incremental_step = -1;
    bool incremental_disabled = false;

    void clear_incremental_mel() {
        incremental_features.reset();
        incremental_session.clear();
        incremental_step = -1;
    }

    void prepare_incremental_mel(server_task & request) {
        static const bool enabled = [] {
            const char * mode = std::getenv("VOXT_INCREMENTAL_MEL");
            return mode && std::strcmp(mode, "1") == 0;
        }();
        if (!enabled || incremental_disabled) {
            return;
        }
        static const bool verify = [] {
            const char * mode = std::getenv("VOXT_VERIFY_INCREMENTAL_MEL");
            return mode && std::strcmp(mode, "1") == 0;
        }();
        const auto & p = request.params;
        if (!mctx || !p.voxt_final || p.voxt_preview_step < 0 || p.voxt_preview_session.empty() ||
            p.voxt_preview_session.size() > 128) {
            clear_incremental_mel();
            return;
        }
        if (incremental_session != p.voxt_preview_session || p.voxt_preview_step == 0 ||
            int64_t(p.voxt_preview_step) != int64_t(incremental_step) + 1) {
            clear_incremental_mel();
        }
        const auto start = ggml_time_us();
        voxt_mel_measurement stats;
        bool accepted = false;
        try {
            if (!incremental_features) {
                incremental_features.reset(voxt_mel_cache_new(), voxt_mel_cache_free);
            }
            for (size_t i = 0; i < request.tokens.size(); ++i) {
                if (request.tokens[i] == LLAMA_TOKEN_NULL) {
                    accepted = voxt_mel_prepare(mctx, request.tokens.find_chunk(i).get(),
                                                incremental_features.get(), verify, stats);
                    break;
                }
            }
        } catch (const std::exception &) {
            // Leave the original lazy source available to the standard encoder.
        }
        if (stats.reference_mismatch) {
            incremental_disabled = true;
        }
        if (!accepted || p.voxt_preview_final) {
            clear_incremental_mel();
        } else {
            incremental_session = p.voxt_preview_session;
            incremental_step = p.voxt_preview_step;
        }
        SLT_INF(*this, "VOXT_INCREMENTAL_MEL step=%d final=%d accepted=%d verified=%d mismatch=%d "
                "reused_frames=%zu computed_frames=%zu retained=%d prepare_us=%" PRId64 "\n",
                p.voxt_preview_step, int(p.voxt_preview_final), int(accepted), int(stats.reference_checked),
                int(stats.reference_mismatch), stats.reused_frames, stats.computed_frames,
                int(bool(incremental_features)), ggml_time_us() - start);
    }
