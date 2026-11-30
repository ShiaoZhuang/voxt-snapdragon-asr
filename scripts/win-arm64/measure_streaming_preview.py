"""Replay one public utterance in cumulative two-second requests on the pilot backend."""
import argparse
import io
import json
from pathlib import Path
import statistics
import uuid
import wave

from measure_hetero_suite import verify_log
from measure_htp_suite import load_samples, server, transcription_event

RATE = 16000
CHUNK = 2 * RATE
# Include an unaligned final flush after two complete encoder windows.
END = 18 * RATE + RATE // 2
ARMS = {"off": (0, 0), "encoder": (1, 0), "target-kv": (0, 1), "both": (1, 1)}


def wav_bytes(pcm):
    data = io.BytesIO()
    with wave.open(data, "wb") as wav:
        wav.setparams((1, 2, RATE, 0, "NONE", ""))
        wav.writeframes(pcm)
    return data.getvalue()


def replay(port, pcm, lang, record):
    session = uuid.uuid4().hex
    previous = ""
    rows = []
    count = len(pcm) // 2
    for index, end in enumerate([*range(CHUNK, count, CHUNK), count]):
        fields = dict(language=lang, stream="true", include_generation_metadata="true",
                      preview_session=session, preview_step=str(index), previous_raw=previous,
                      preview_final=str(end == count and end % CHUNK != 0).lower())
        ms, done = transcription_event(port, wav_bytes(pcm[:2*end]), fields)
        meta = done["generation_metadata"]
        if meta["finish_reason"] != "stop":
            raise RuntimeError(f"Incomplete preview at step {index}: {meta['finish_reason']}")
        previous = meta["preview_raw"]
        row = dict(step=index, samples=end, request_ms=ms, text=done["text"], **meta)
        rows.append(row)
        record(row)
    if not rows[-1]["text"].strip():
        raise RuntimeError("The final transcript of the public speech fixture was empty")
    return rows


def estimate(rows):
    # Shadow mode executes every encoder window and times the exact matches.
    # KV time is a separate projection: assume prefill cost per position is
    # uniform and that the draft auxiliary states can be restored for free.
    enc_saved = target_saved = envelope = 0.0
    for row in rows:
        enc_saved += row["encoder_cache_eligible_us"] / 1000
        encoder = row["audio_encoder_us"] / 1000
        prefill = row["prefill_other_ms"]
        prompt = row["prompt_positions"]
        audio = row["audio_prompt_positions"]
        matched = row["encoder_cache_prefix_tokens"]
        if min(encoder, prefill, matched) < 0 or not 0 <= matched <= audio <= prompt or not prompt:
            raise ValueError("Invalid stage timing or prefix count")
        if row["step"]:
            reusable = row["pre_audio_prompt_positions"] + matched
            target_saved += prefill * min(1, reusable / prompt)
            envelope += encoder + prefill
    return enc_saved, target_saved, envelope


def measure(args):
    args.logs.mkdir(parents=True, exist_ok=True)
    samples = load_samples(args.assets / "eval")
    with wave.open(io.BytesIO(samples["long-zh"][0]), "rb") as wav:
        pcm = wav.readframes(END)
    if len(pcm) != 2 * END:
        raise ValueError("long-zh public fixture is shorter than required")
    lang = samples["long-zh"][2]
    pairs = []
    flush_ms = {arm: [] for arm in ARMS}
    counters = {arm: [] for arm in ARMS}
    profile_rows = []
    reference = None
    differences = {}
    with (args.logs / "preview-steps.jsonl").open("w", encoding="utf-8") as raw:
        for trial in range(args.pairs + 1):
            pair = {}
            profiling = trial == args.pairs
            order = list(ARMS) if trial % 2 == 0 else list(reversed(ARMS))
            for arm in (["off"] if profiling else order):
                encoder_cache, target_kv = ARMS[arm]
                run = "shadow-profile" if profiling else f"pair-{trial+1}-{arm}"
                log = args.logs / f"{run}.log"
                print(f"[voxt] Cumulative preview: {run}", flush=True)
                target = args.backend
                device = target if target == "hexagon" else None
                env = {"VOXT_EXPERIMENTAL_ENCODER_CACHE": str(encoder_cache),
                       "VOXT_EXPERIMENTAL_TARGET_KV": str(target_kv),
                       "VOXT_PROFILE_ENCODER_CACHE": str(int(profiling)), "OMNI_DFLASH_PROFILE": "0"}
                with server(args, True, False, 512, log, target_backend=target, draft_backend=device,
                            audio_backend=device, extra_env=env) as (port, _):
                    transcription_event(port, samples["en-3"][0], {"language": "en", "stream": "true"})

                    def record(row):
                        raw.write(json.dumps(dict(run=run, arm=arm, shadow=profiling, **row), ensure_ascii=False) + "\n")
                        raw.flush()

                    rows = replay(port, pcm, lang, record)
                if target == "hexagon":
                    verify_log(log, "hexagon", "hexagon", False)
                signature = [(r["text"], r["preview_raw"], r["token_ids"]) for r in rows]
                if reference is None:
                    reference = signature
                if signature != reference:
                    step = next(i for i, (a, b) in enumerate(zip(signature, reference)) if a != b)
                    differences.setdefault(run, step)
                if profiling:
                    profile_rows = rows
                    continue
                pair[arm] = sum(r["request_ms"] for r in rows)
                flush_ms[arm].append(rows[-1]["request_ms"])
                counters[arm].append((sum(r["encoder_cache_hits"] for r in rows),
                                      sum(r["prompt_cached_positions"] for r in rows)))
            if not profiling:
                pairs.append(pair)
    profile_total = sum(r["request_ms"] for r in profile_rows)
    enc_pct, target_pct, envelope_pct = [100 * value / profile_total for value in estimate(profile_rows)]
    baseline = sum(p["off"] for p in pairs)
    lines = [
        f"{args.backend} | public long-zh first 18.5 s | {len(reference)} cumulative updates | {args.pairs} paired trials",
        ("Same partials, final text and generated token IDs across all arms." if not differences else
         "Output mismatch (run: first differing step): " + str(differences)),
        f"Projected cumulative request time saved: encoder {enc_pct:.1f}% + Target prefill {target_pct:.1f}% = {enc_pct+target_pct:.1f}% of the shadow baseline. Encoder uses timed exact matches; Target is a proportional-cost projection with zero cache/restore overhead.",
        f"Encoder + other prompt time after the first update: {envelope_pct:.1f}% of the shadow baseline (stage-only ceiling).",
    ]
    for arm in ARMS:
        if any(run.endswith("-" + arm) or run.endswith("-off") for run in differences):
            lines.append(f"{arm}: timing excluded because the comparison produced different tokens or text.")
            continue
        measured = 100 * (1 - sum(p[arm] for p in pairs) / baseline)
        times = "/".join(f"{p[arm]:.0f}" for p in pairs)
        lines.append(f"{arm}: {measured:+.1f}% cumulative request time saved vs off | paired totals {times} ms | "
                     f"last flush median {statistics.median(flush_ms[arm]):.0f} ms | "
                     f"(encoder hits, cached prompt positions) {counters[arm]}")
    lines.append("HTTP round trips exclude recording time. Last flush excludes pending work at a live stop. "
                 "The desktop session log measures user-visible latency.")
    report = "\n".join(lines) + "\n"
    print(report, end="")
    filename = "preview-incomplete.txt" if differences else "preview-summary.txt"
    (args.logs / filename).write_text(report, encoding="utf-8")
    if differences:
        raise RuntimeError(f"Preview outputs differed; see {args.logs / filename}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("server", "assets", "ops", "logs"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--backend", choices=("cpu", "hexagon"), default="hexagon")
    parser.add_argument("--pairs", type=int, choices=(1,2,3,4), default=2)
    measure(parser.parse_args())
