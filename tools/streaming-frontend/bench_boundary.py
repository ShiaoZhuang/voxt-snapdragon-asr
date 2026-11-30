"""Measure a 40-sample lookahead at 8-second audio-window boundaries on a local pilot.
Use a 16 kHz mono PCM16 WAV of at most 60 seconds (one uninterrupted pilot segment).
Stores per-request measurements and transcripts only in the supplied output directory.
"""
import argparse
import hashlib
import io
import json
from pathlib import Path
import statistics
import sys
import uuid
import wave

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts/win-arm64"))
from measure_hetero_suite import verify_log
from measure_htp_suite import load_samples, server, transcription_event
from measure_streaming_preview import CHUNK, RATE, wav_bytes


def endpoints(count, lookahead):
    for nominal in range(CHUNK, count, CHUNK):
        # The last frame of an 800-frame window is centered at sample
        # 799*160, and its exclusive right edge is another 200 samples.
        offset = 40 if lookahead and nominal % (8 * RATE) == 0 else 0
        if nominal + offset < count:
            yield nominal + offset, False
    yield count, True


def capture(port, pcm, lookahead):
    previous = ""
    rows = []
    session = uuid.uuid4().hex
    for step, (end, finish) in enumerate(endpoints(len(pcm) // 2, lookahead)):
        fields = dict(stream="true", include_generation_metadata="true", previous_raw=previous,
                      preview_step=str(step), preview_session=session,
                      preview_final=str(finish).lower())
        elapsed, event = transcription_event(port, wav_bytes(pcm[:2 * end]), fields)
        meta = event["generation_metadata"]
        if meta["finish_reason"] != "stop":
            raise RuntimeError(f"Incomplete step {step}: {meta['finish_reason']}")
        previous = meta["preview_raw"]
        rows.append(dict(step=step, samples=end, ms=elapsed, text=event["text"], **meta))
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--wav", type=Path, help="optional local mono 16 kHz PCM16 WAV; defaults to the first 23.55 s of public long-zh")
    for name in ("server", "assets", "ops", "logs"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--backend", choices=("cpu", "hexagon"), default="cpu")
    args = parser.parse_args()
    fixtures = load_samples(args.assets / "eval")
    source = str(args.wav) if args.wav else io.BytesIO(fixtures["long-zh"][0])
    with wave.open(source, "rb") as wav:
        if (wav.getnchannels(), wav.getsampwidth(), wav.getframerate()) != (1, 2, RATE):
            parser.error("expected mono 16 kHz PCM16")
        frames = wav.getnframes() if args.wav else min(wav.getnframes(), round(23.55 * RATE))
        if not 8 * RATE < frames <= 60 * RATE:
            parser.error("use one segment longer than 8 seconds and at most 60 seconds")
        pcm = wav.readframes(frames)
    args.logs.mkdir(parents=True, exist_ok=True)
    warmup = fixtures["en-3"][0]
    times = {"fixed": [], "lookahead": []}
    reference = None
    comparisons = []
    for i, name in enumerate(("fixed", "lookahead", "lookahead", "fixed")):
        logfile = args.logs / f"{i}-{name}.log"
        device = "hexagon" if args.backend == "hexagon" else None
        env = dict(VOXT_EXPERIMENTAL_ENCODER_CACHE="1", VOXT_EXPERIMENTAL_TARGET_KV="1",
                   VOXT_PROFILE_ENCODER_CACHE="0", OMNI_DFLASH_PROFILE="0")
        with server(args, True, False, 512, logfile, target_backend=args.backend,
                    draft_backend=device, audio_backend=device, extra_env=env) as (port, _):
            transcription_event(port, warmup, dict(stream="true", language="en"))
            rows = capture(port, pcm, name == "lookahead")
        if device:
            verify_log(logfile, "hexagon", "hexagon", False)
        (args.logs / f"{i}-{name}.json").write_text(json.dumps(rows, ensure_ascii=False), encoding="utf-8")
        if reference is None:
            reference = rows
        def signature(row):
            return (row["text"], row["preview_raw"], row["token_ids"])
        elapsed = sum(r["ms"] for r in rows)
        times[name].append(elapsed)
        result = dict(run=name, ms=elapsed, last_ms=rows[-1]["ms"],
                      cached_positions=sum(r["prompt_cached_positions"] for r in rows),
                      same_step_count=len(reference) == len(rows),
                      differing_steps=[r["step"] for a, r in zip(reference, rows) if signature(a) != signature(r)],
                      final_text_equal=rows[-1]["text"] == reference[-1]["text"])
        comparisons.append(result)
        print(result, flush=True)
    saved = 100 * (1 - statistics.mean(times["lookahead"]) / statistics.mean(times["fixed"]))
    equal = all(c["same_step_count"] and not c["differing_steps"] and c["final_text_equal"] for c in comparisons)
    summary = dict(runs=comparisons, saved_pct=saved, all_steps_equal=equal, samples=frames,
                   pcm_sha256=hashlib.sha256(pcm).hexdigest(), backend=args.backend)
    (args.logs / "summary.json").write_text(json.dumps(summary, indent=2), encoding="utf-8")
    print(f"Measured change in cumulative request time: {saved:.2f}% saved")


if __name__ == "__main__":
    main()
