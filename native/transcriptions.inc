// Included in server-context.cpp to reuse its queue and model state.
static std::string voxt_trim(const std::string & value) {
    const auto first = value.find_first_not_of(" \t\r\n");
    return first == std::string::npos ? "" : value.substr(first, value.find_last_not_of(" \t\r\n") - first + 1);
}

static std::string voxt_ascii_lower(std::string value) {
    for (auto & letter : value) {
        if (letter >= 'A' && letter <= 'Z') {
            letter += 'a' - 'A';
        }
    }
    return value;
}

static std::string voxt_language(std::string value) {
    static const std::map<std::string, std::string> languages = {
        {"ar", "Arabic"}, {"yue", "Cantonese"}, {"zh", "Chinese"}, {"cs", "Czech"},
        {"da", "Danish"}, {"nl", "Dutch"}, {"en", "English"}, {"fil", "Filipino"},
        {"fi", "Finnish"}, {"fr", "French"}, {"de", "German"}, {"el", "Greek"},
        {"hi", "Hindi"}, {"hu", "Hungarian"}, {"id", "Indonesian"}, {"it", "Italian"},
        {"ja", "Japanese"}, {"ko", "Korean"}, {"mk", "Macedonian"}, {"ms", "Malay"},
        {"fa", "Persian"}, {"pl", "Polish"}, {"pt", "Portuguese"}, {"ro", "Romanian"},
        {"ru", "Russian"}, {"es", "Spanish"}, {"sv", "Swedish"}, {"th", "Thai"},
        {"tr", "Turkish"}, {"vi", "Vietnamese"},
    };
    value = voxt_trim(value);
    const auto lower = voxt_ascii_lower(value);
    if (lower == "cn" || lower.rfind("zh-", 0) == 0 || lower.rfind("zh_", 0) == 0) {
        return "Chinese";
    }
    for (const auto & [code, name] : languages) {
        if (lower == code || lower == voxt_ascii_lower(name)) {
            return name;
        }
    }
    return value;
}

static int voxt_budget(const json & fields, double seconds) {
    const auto value = json_value(fields, "max_new_tokens", std::string());
    if (value.empty()) {
        return static_cast<int>(std::clamp(std::ceil(seconds * 10), 128.0, 8192.0));
    }
    int tokens = 0;
    const auto last = value.data() + value.size();
    const auto [end, error] = std::from_chars(value.data(), last, tokens);
    if (error != std::errc() || end != last || tokens < 1 || tokens > 8192) {
        throw std::invalid_argument("max_new_tokens must be an integer from 1 to 8192");
    }
    return tokens;
}

// Each request carries all audio through this step and the preceding raw decode.
// The client owns that small state, so independent recordings cannot share text.
struct voxt_preview {
    int step = -1;
    bool final = false;
    std::string session;
    std::string cache_mode;
    std::string prefix;
    size_t previous_tokens = 0;
    size_t prefix_tokens = 0;
    size_t audio_positions = 0;
    size_t before_audio = 0;
};

static voxt_preview voxt_read_preview(const json & fields, const llama_vocab * vocab, bool stream_metadata) {
    voxt_preview preview;
    if (fields.contains("streaming_cache_mode")) {
        preview.cache_mode = fields.at("streaming_cache_mode").get<std::string>();
        if (preview.cache_mode != "off" && preview.cache_mode != "basic" && preview.cache_mode != "enhanced") {
            throw std::invalid_argument("streaming_cache_mode must be off, basic or enhanced");
        }
    }
    if (!fields.contains("preview_step")) {
        if (fields.contains("previous_raw") || fields.contains("preview_final") || fields.contains("preview_session")) {
            throw std::invalid_argument("preview_step is required for cumulative preview");
        }
        return preview;
    }
    const auto step = fields.at("preview_step").get<std::string>();
    const char * end = step.data() + step.size();
    const auto parsed = std::from_chars(step.data(), end, preview.step);
    if (parsed.ec != std::errc() || parsed.ptr != end || preview.step < 0 || !stream_metadata) {
        throw std::invalid_argument("preview_step requires a nonnegative integer, stream=true and include_generation_metadata=true");
    }
    const auto tail = json_value(fields, "preview_final", std::string("false"));
    if (tail != "true" && tail != "false") {
        throw std::invalid_argument("preview_final must be true or false");
    }
    preview.final = tail == "true";
    preview.session = json_value(fields, "preview_session", std::string());
    const auto raw = json_value(fields, "previous_raw", std::string());
    if (!raw.empty()) {
        auto ids = common_tokenize(vocab, raw, false, true);
        preview.previous_tokens = ids.size();
        // Qwen3-ASR defaults: reset the first two decodes, then roll back five
        // tokenizer IDs. Its final tail keeps at least one existing token.
        if (preview.step >= 2 && !ids.empty()) {
            size_t keep = ids.size() > 5 ? ids.size() - 5 : size_t(preview.final);
            std::vector<size_t> ends{0};
            for (size_t i = 0; i < keep; ++i) {
                preview.prefix += common_token_to_piece(vocab, ids[i], true);
                ends.push_back(preview.prefix.size());
            }
            // A token can end inside a Chinese character. Retreat to a valid
            // token boundary before inserting the prefix into the next prompt.
            const size_t replacement = preview.prefix.find("\xef\xbf\xbd");
            size_t limit = std::min(validate_utf8(preview.prefix), replacement);
            while (keep && ends[keep] > limit) {
                preview.prefix.resize(ends[--keep]);
                limit = std::min(limit, validate_utf8(preview.prefix));
            }
            preview.prefix_tokens = keep;
        }
    }
    return preview;
}

static json voxt_done(server_task_result_cmpl_final & final, const llama_vocab * vocab,
                      std::string language, bool metadata, const voxt_preview & preview) {
    std::string text = final.content.text;
    const auto generated_ids = voxt_trace_enabled() ? final.tokens : llama_tokens{};
    if (final.stop == STOP_TYPE_EOS && !final.tokens.empty()) {
        final.tokens.pop_back();
    }
    if (final.stopping_word == "voxt_token_loop") {
        voxt_collapse_loop(final.tokens);
        text = common_detokenize(vocab, final.tokens, false);
    }
    text.insert(0, preview.prefix);
    const std::string raw = preview.step >= 0 ? text : std::string();
    constexpr std::string_view marker = "<asr_text>";
    const auto marker_pos = text.find(marker);
    if (marker_pos != std::string::npos && marker_pos >= 9 && text.rfind("language ", 0) == 0) {
        const auto detected = voxt_trim(text.substr(9, marker_pos - 9));
        if (language.empty() && voxt_ascii_lower(detected) != "none") {
            language = voxt_language(detected);
        }
        text.erase(0, marker_pos + marker.size());
    }
    json event = {{"type", "transcript.text.done"}, {"text", text}};
    if (metadata) {
        const auto & stats = final.stats;
        auto & gen = event["generation_metadata"];
        gen = {{"generated_token_count", std::max(0, final.n_decoded - (final.stop == STOP_TYPE_EOS ? 1 : 0))},
               {"language", language.empty() ? json(nullptr) : json(language)},
               {"finish_reason", final.stop == STOP_TYPE_LIMIT ? "length" : "stop"},
               {"verify_round_count", stats.n_draft_verif_steps},
               {"live_verify_round_count", stats.voxt_live_verify_rounds},
               {"proposed_draft_token_count", stats.n_draft_tokens},
               {"accepted_draft_token_count", stats.n_draft_accepted}};
        if (preview.step >= 0) {
            gen["preview_raw"] = raw;
            gen["previous_token_count"] = preview.previous_tokens;
            gen["prefix_token_count"] = preview.prefix_tokens;
            gen["audio_prompt_positions"] = preview.audio_positions;
            gen["pre_audio_prompt_positions"] = preview.before_audio;
            gen["prompt_cached_positions"] = stats.n_prompt_cached;
            gen["kv_prepare_us"] = stats.voxt_kv_prepare_us;
            gen["streaming_cache_mode"] = preview.cache_mode.empty() ? "legacy" : preview.cache_mode;
            gen["incremental_mel_used"] = stats.voxt_incremental_mel_used;
            gen["incremental_mel_verified"] = stats.voxt_mel.verified;
            gen["incremental_mel_mismatch"] = stats.voxt_mel.mismatch;
            gen["incremental_mel_fallback"] = stats.voxt_incremental_mel_fallback;
            gen["incremental_mel_reused_frames"] = stats.voxt_mel.reused_frames;
            gen["incremental_mel_computed_frames"] = stats.voxt_mel.computed_frames;
            gen["incremental_mel_us"] = stats.voxt_incremental_mel_us;
            gen["encoder_cache_hits"] = stats.voxt_encoder_cache_hits;
            gen["encoder_cache_misses"] = stats.voxt_encoder_cache_misses;
            gen["encoder_cache_eligible"] = stats.voxt_encoder_cache_eligible;
            gen["encoder_cache_eligible_us"] = stats.voxt_encoder_cache_eligible_us;
            gen["encoder_cache_prefix_windows"] = stats.voxt_encoder_cache_prefix_windows;
            gen["encoder_cache_prefix_tokens"] = stats.voxt_encoder_cache_prefix_tokens;
            gen["prefill_other_ms"] = stats.t_prompt_ms() - stats.voxt_audio_microseconds / 1000.0;
        }
        if (preview.step >= 0 || voxt_trace_enabled()) {
            gen["prompt_positions"] = stats.n_prompt_processed;
            gen["slot_prompt_ms"] = stats.t_prompt_ms();
            gen["slot_generation_ms"] = stats.t_gen_ms();
            gen["audio_encoder_us"] = stats.voxt_audio_microseconds;
            gen["audio_encoder_htp_events"] = stats.voxt_audio_htp_events;
        }
        if (voxt_trace_enabled()) {
            gen["token_ids"] = generated_ids;
            gen["first_verify_rounds"] = stats.voxt_first_rounds;
        }
        if (voxt_profile_enabled()) {
            gen["draft_ms"] = stats.voxt_draft_microseconds / 1000.0;
            gen["target_ms"] = stats.voxt_verify_microseconds / 1000.0;
            gen["draft_context_ms"] = stats.voxt_context_microseconds / 1000.0;
        }
    }
    return event;
}

server_http_res_ptr server_routes::voxt_transcriptions(const server_http_req & req, const std::atomic<bool> & stopping) {
    auto response = create_response();
    response->set_req(&req);
    const auto * vocab = ctx_server.vocab;
    bool metadata = false;
    bool stream = false;
    int64_t prepare_us = 0;
    std::string lang;
    voxt_preview preview;
    try {
        const auto file = req.files.find("file");
        if (file == req.files.end()) {
            throw std::invalid_argument("file is required");
        }
        const auto & audio = file->second.data;
        if (audio.size() < 12 || std::memcmp(audio.data(), "RIFF", 4) != 0 ||
            std::memcmp(audio.data() + 8, "WAVE", 4) != 0) {
            throw std::invalid_argument("file must be a WAV");
        }
        mtmd_helper_media_meta media = {};
        if (mtmd_helper_get_media_meta(file->second.data.data(), file->second.data.size(), ctx_server.init_opt, &media) != 0 ||
            media.type != MTMD_HELPER_MEDIA_TYPE_AUDIO || media.sample_rate != 16000 || media.duration <= 0 ||
            media.audio_channels != 1 || !std::isfinite(media.duration)) {
            throw std::invalid_argument("file must contain 16 kHz mono audio");
        }
        const auto fields = json::parse(req.body);
        const auto flag = [&](const char * name) { return json_value(fields, name, std::string()) == "true"; };
        stream = flag("stream");
        metadata = flag("include_generation_metadata");
        if (metadata && !stream) {
            throw std::invalid_argument("include_generation_metadata requires stream=true");
        }
        const auto prepare_start = ggml_time_us();
        preview = voxt_read_preview(fields, vocab, stream && metadata);
        lang = voxt_language(json_value(fields, "language", std::string()));
        const auto context = voxt_trim(json_value(fields, "prompt", std::string()));
        std::string prompt = "<|im_start|>system\n" + context + "<|im_end|>\n<|im_start|>user\n" +
                            get_media_marker() + "<|im_end|>\n<|im_start|>assistant\n";
        if (!lang.empty()) {
            prompt += "language " + lang + "<asr_text>";
        }

        server_task task(SERVER_TASK_TYPE_COMPLETION);
        task.id = response->rd.get_new_id();
        task.tokens = process_mtmd_prompt(ctx_server.mctx, prompt, {file->second.data}, ctx_server.init_opt);
        if (preview.step >= 0) {
            for (size_t i = 0; i < task.tokens.size(); ++i) {
                if (task.tokens[i] == LLAMA_TOKEN_NULL) {
                    if (preview.audio_positions == 0) { preview.before_audio = i; }
                    ++preview.audio_positions;
                }
            }
            // Tokenize only the retained text (the multimodal marker in generated
            // text must never be interpreted as a request for an extra audio file).
            for (auto id : common_tokenize(vocab, preview.prefix, false, true)) {
                task.tokens.push_back(id);
            }
        }
        prepare_us = ggml_time_us() - prepare_start;
        task.params = server_schema::eval_llama_cmpl_schema(
            vocab, params, meta->logit_bias_eog,
            {{"n_predict", voxt_budget(fields, media.duration)}, {"temperature", 0}, {"cache_prompt", false},
             {"return_tokens", true}});
        task.params.voxt_final = true;
        task.params.voxt_preview_step = preview.step;
        task.params.voxt_preview_session = preview.session;
        task.params.voxt_preview_final = preview.final;
        task.params.voxt_streaming_cache_mode = preview.cache_mode;
        task.params.voxt_stop_on_loop = flag("stop_on_token_loop");
        task.params.voxt_eos = common_tokenize(vocab, "<|im_end|>", false, true).at(0);
        if (flag("stop_at_end_of_text")) {
            task.params.voxt_eot = common_tokenize(vocab, "<|endoftext|>", false, true).at(0);
        }
        response->rd.post_task(std::move(task));
    } catch (const std::exception & error) {
        response->error(format_error_response(error.what(), ERROR_TYPE_INVALID_REQUEST));
        return response;
    }

    if (!stream) {
        auto result = response->rd.next([&] { return req.should_stop() || stopping.load(); });
        if (result && result->is_error()) {
            response->error(result->to_json());
        } else if (result) {
            auto & final = static_cast<server_task_result_cmpl_final &>(*result);
            response->ok({{"text", voxt_done(final, vocab, lang, false, preview)["text"]}});
        }
        return response;
    }

    response->content_type = "text/event-stream";
    response->headers["Cache-Control"] = "no-cache";
    response->status = 200;
    response->set_next([res = response.get(), vocab, lang, metadata, prepare_us, preview = std::move(preview), &stopping](std::string & output) {
        if (res->should_stop() || stopping.load() || !res->rd.has_next()) {
            return false;
        }
        auto result = res->rd.next([] { return true; }, std::chrono::milliseconds(250));
        if (!result) {
            output = ":\n\n";
        } else if (result->is_error()) {
            output = format_oai_sse({{"type", "error"}, {"error", {{"code", "transcription_failed"}}}});
        } else {
            auto & final = static_cast<server_task_result_cmpl_final &>(*result);
            auto event = voxt_done(final, vocab, lang, metadata, preview);
            if (metadata && (preview.step >= 0 || voxt_trace_enabled())) {
                event["generation_metadata"]["input_prepare_ms"] = prepare_us / 1000.0;
            }
            output = format_oai_sse(event);
        }
        if (result) {
            output += "data: [DONE]\n\n";
        }
        return true;
    });
    return response;
}
