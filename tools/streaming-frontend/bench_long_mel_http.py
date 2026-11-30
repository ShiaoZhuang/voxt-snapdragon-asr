"""Paced HTP replay through the installed backend if Windows cannot start the desktop probe."""
import argparse
from bisect import bisect_right
import hashlib
import json
import math
from pathlib import Path
import time
import uuid

from bench_cache_modes import check_row, endpoints, public_fixture
from measure_hetero_suite import verify_log
from measure_htp_suite import server, transcription_event
from measure_streaming_preview import RATE, wav_bytes


def replay(port, pcm, arm, trial, paced, log):
    # Match the Go adapter: 20 ms microphone callbacks, latest eligible prefix,
    # one outstanding request, and the full remaining recording on Finish.
    schedule = list(endpoints(len(pcm) // 2, True))
    ready = [math.ceil(n / 320) * .02 if not final else n / RATE for n, final in schedule]
    mode = "enhanced" if arm == "dual" else "basic"
    session = uuid.uuid4().hex
    previous = ""
    ends = []
    texts = []
    request_ms = 0
    cached = False
    start = time.perf_counter()
    index = 0
    while index < len(schedule):
        if paced:
            time.sleep(max(0, start + ready[index] - time.perf_counter()))
            index = max(index, bisect_right(ready, time.perf_counter() - start) - 1)
        n, final = schedule[index]
        fields = dict(stream="true", response_format="json", include_generation_metadata="true",
                      max_new_tokens=str(max(256, min(8192, math.ceil(28 * n / RATE) + 64))),
                      audio_layout="voxt_swift", stop_at_end_of_text="true", stop_on_token_loop="true",
                      preview_session=session, preview_step=str(len(ends)), previous_raw=previous,
                      streaming_cache_mode=mode)
        fields["preview_final" if final else "preview"] = "true"
        sent = time.perf_counter()
        _, event = transcription_event(port, wav_bytes(pcm[:2*n]), fields)
        received = time.perf_counter()
        elapsed = (received - sent) * 1000
        meta = event["generation_metadata"]
        check_row(meta, mode, len(ends))
        if meta["incremental_mel_used"] != (arm == "dual") or meta["incremental_mel_verified"] != (arm == "dual") or meta["incremental_mel_fallback"]:
            raise ValueError(f"unexpected Mel path in {arm}, step {len(ends)}")
        cached |= meta["prompt_cached_positions"] > 0
        previous = meta["preview_raw"]
        ends.append(n)
        texts.append(event["text"])
        request_ms += elapsed
        print(json.dumps(dict(arm=arm, trial=trial, paced=paced, samples=n, request_ms=elapsed,
                              final=final, text=texts[-1], cached_positions=meta["prompt_cached_positions"]),
                         ensure_ascii=False), file=log, flush=True)
        index += 1
    if not cached or not texts[-1].strip():
        raise ValueError(f"{arm}: missing prefix reuse or empty final")
    row = dict(Arm=arm, Round=trial, RequestMS=round(request_ms), FinalText=texts[-1],
               AudioEndsSamples=ends, TimingSource="http")
    if paced:
        row["StopToFinalMS"] = round((received - start - ready[-1]) * 1000)
    return row, texts


def run(args):
    pcm, _, _, _ = public_fixture(args.eval)
    if hashlib.sha256(pcm).hexdigest() != "44c49d311ce5d7e8341c53a81277db3e97bc8e12c0b71cb01c37799dc72bdfdf":
        raise ValueError("the 24.78 s long recording differs from the desktop fixture")
    device = "hexagon" if args.backend == "hexagon" else None
    rows = []
    stderr = args.logs / "http-server.log"
    env = dict(VOXT_VERIFY_INCREMENTAL_MEL="1", OMNI_DFLASH_PROFILE="0")
    with server(args, True, False, 512, stderr, target_backend=args.backend, audio_backend=device,
                draft_backend=device, extra_env=env) as (port, _), (args.logs / "http-steps.jsonl").open("w", encoding="utf-8") as log:
        _, warm = transcription_event(port, wav_bytes(pcm), dict(stream="true", include_generation_metadata="true",
                                                                 audio_layout="voxt_swift"))
        if not warm["text"].strip() or warm["generation_metadata"]["finish_reason"] != "stop":
            raise ValueError("long recording warm-up failed")
        if device:
            verify_log(stderr, device, device, False)
        with (args.logs / "runs.jsonl").open("w", encoding="utf-8") as out:
            for trial, order in enumerate((("dual", "full-only"), ("full-only", "dual")), 1):
                for arm in order:
                    print(f"[voxt] HTTP long replay {trial}/2: {arm}", flush=True)
                    row, _ = replay(port, pcm, arm, trial, True, log)
                    print(json.dumps(row, ensure_ascii=False), file=out, flush=True)
                    print(f"[voxt] {arm}: {len(row['AudioEndsSamples'])} requests | cumulative {row['RequestMS']} ms"
                          f" | STOP -> HTTP final {row['StopToFinalMS']} ms", flush=True)
                    rows.append(row)
        if any(r["AudioEndsSamples"] != rows[0]["AudioEndsSamples"] for r in rows):
            print("[voxt] Coalescing differed. Comparing fixed 13-prefix workloads.", flush=True)
            with (args.logs / "fixed.jsonl").open("w", encoding="utf-8") as fixed:
                dual, dual_texts = replay(port, pcm, "dual", 0, False, fixed)
                full, full_texts = replay(port, pcm, "full-only", 0, False, fixed)
            print(f"[voxt] Fixed cumulative dual/full-only {dual['RequestMS']}/{full['RequestMS']} ms"
                  f" | all previews equal: {dual_texts == full_texts} | final equal: {dual_texts[-1] == full_texts[-1]}", flush=True)
            if dual_texts[-1] != full_texts[-1]:
                raise ValueError("fixed-input final text differs")
    if any(r["FinalText"] != rows[0]["FinalText"] for r in rows):
        raise ValueError("paced final transcripts differ")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ("server", "assets", "ops", "logs", "eval"):
        parser.add_argument("--" + key, required=True, type=Path)
    parser.add_argument("--backend", choices=("hexagon", "cpu"), default="hexagon")
    try:
        run(parser.parse_args())
    except Exception as exc:
        print(f"[voxt] HTTP replay failed: {exc}", flush=True)
        raise SystemExit(1) from exc
