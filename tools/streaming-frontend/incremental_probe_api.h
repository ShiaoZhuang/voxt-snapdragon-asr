#pragma once
#include "mtmd.h"

struct voxt_mel_cache;
struct voxt_mel_measurement {
    size_t reused_frames = 0;
    size_t computed_frames = 0;
    bool reference_checked = false;
    bool reference_mismatch = false;
};

MTMD_API voxt_mel_cache * voxt_mel_cache_new();
MTMD_API void voxt_mel_cache_free(voxt_mel_cache * cache);
MTMD_API bool voxt_mel_prepare(mtmd_context * ctx, mtmd_input_chunk * chunk, voxt_mel_cache * cache,
                               bool verify, voxt_mel_measurement & stats);
