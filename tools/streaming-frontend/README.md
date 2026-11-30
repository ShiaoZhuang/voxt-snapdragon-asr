# Streaming audio frontend experiments

The default Windows verifier installs Technical Preview 1.5. Its desktop applies voxt-technical-preview.patch to combine the Enhanced schedule with the backend basic mode (full Mel, encoder and Target KV caches). LongMel remains an explicit experiment using the Pilot 1.4 snapshot. Its packaged Windows ARM64 Go probe uses the Pilot 1.4 desktop streaming adapter, with long-mel/lookahead.patch applied only in the probe so both backend modes use the Enhanced schedule. bench_cache_modes.py replays the same public speech through off, basic and enhanced modes, warms each server, balances run order and checks text and token IDs against an uncached replay with matching sample endpoints. The desktop applies voxt-streaming-cache-settings.patch after voxt-window-lookahead.patch to persist the same setting in Features > Transcribe. The earlier Pilot 1.3 scheduling and frequency-domain experiments are described below.

## Preview scheduling

Use the Windows PreviewBoundary route in Handoff.MD to benchmark the installed backend. The replay verifies device placement, and writes per-request texts, token IDs, timings and cached positions locally. A preview within 40 samples of the final boundary can be coalesced into the final request. When step counts differ, use the per-run final comparison separately. These are sums of serial HTTP requests. A desktop microphone callback and rendering have their own latency.

The desktop candidate is voxt-window-lookahead.patch. Apply it on top of the Pilot 1.3 desktop patch at the pinned Voxt revision, then set VOXT_PREVIEW_WINDOW_LOOKAHEAD=1 for the candidate process. Each recording segment waits for 40 extra real samples only at 8-second preview boundaries. Stop flushes the available audio. The patch includes Go tests for the schedule, in-flight requests and short final tails.

## Incremental log-Mel

bench_mel.py compiles the local C++ benchmark against the Qwen3-ASR frontend used in the Pilot build. Provide a mono 16 kHz PCM16 WAV and an output JSON. It alternates the original and incremental paths, compares the actual padded encoder input byte-for-byte at each step, and reports timings. See its module docstring for the command.

build_server_probe.py uses the existing macOS build/voxt-e97aa47bf370 compile commands and objects to relink an isolated server under .local. Run this server with VOXT_INCREMENTAL_MEL=1 to opt in and VOXT_VERIFY_INCREMENTAL_MEL=1 to compare its feature tensors with ordinary preprocessing on every request. Non-CPU schedulers always compare. Keep this verification cost separate from the timings of the fast CPU path. Statistics in the server log include mismatches, recomputed frames and retained sessions at finalization.
