"""Replay public labeled speech through the installed cumulative streaming HTTP endpoint."""
import argparse
import hashlib
import io
import json
from pathlib import Path
import statistics
import uuid
import wave

from bench_boundary import endpoints
from measure_hetero_suite import verify_log
from measure_htp_suite import errors, server, transcription_event
from measure_streaming_preview import RATE, wav_bytes

MODES = ("off", "basic", "enhanced")
COUNTERS = (
    "prompt_positions", "prompt_cached_positions", "encoder_cache_hits", "encoder_cache_misses",
    "incremental_mel_reused_frames", "incremental_mel_computed_frames", "incremental_mel_us",
    "audio_encoder_us", "kv_prepare_us", "generated_token_count", "previous_token_count", "prefix_token_count",
)
FLAGS = ("incremental_mel_used", "incremental_mel_verified", "incremental_mel_fallback", "incremental_mel_mismatch")
STAGES = ("input_prepare_ms", "prefill_other_ms", "slot_generation_ms")


def public_fixture(folder):
    catalog = json.loads((folder / "clips.json").read_text(encoding="utf-8"))
    clips = {item["id"]: item for item in catalog["clips"]}
    long = next(item for item in catalog["long"] if item["id"] == "long-zh")
    ids = long["of"][:3]
    pcm = bytearray()
    labels = []
    silences = []
    gap = round(long["gap"] * RATE)
    for key in ids:
        if labels:
            start = len(pcm) // 2
            pcm.extend(bytes(2 * gap))
            silences.append((start, start + gap, " ".join(labels)))
        with wave.open(str(folder / (key + ".wav")), "rb") as wav:
            if (wav.getnchannels(), wav.getsampwidth(), wav.getframerate()) != (1, 2, RATE):
                raise ValueError(f"{key}: expected mono 16 kHz PCM16")
            pcm.extend(wav.readframes(wav.getnframes()))
        labels.append(clips[key]["text"])
    return bytes(pcm), " ".join(labels), silences, ids


def orders(repeats):
    if repeats not in (3, 6):
        raise ValueError("use three or six rounds for position balance")
    permutations = []
    for cycle in (MODES, tuple(reversed(MODES))):
        permutations.extend(cycle[i:] + cycle[:i] for i in range(3))
    return permutations[:repeats]


def quality(reference, text):
    edits, total = errors(reference, text)
    return dict(edits=edits, reference_units=total, mixed_error_rate=edits / total)


def check_row(meta, mode, step):
    if meta["streaming_cache_mode"] != mode or meta["finish_reason"] != "stop":
        raise ValueError(f"{mode} step {step}: response mode/finish mismatch")
    for key in COUNTERS:
        if type(meta[key]) is not int or meta[key] < 0:
            raise ValueError(f"{mode} step {step}: invalid {key}")
    for key in FLAGS:
        if type(meta[key]) is not bool:
            raise ValueError(f"{mode} step {step}: invalid {key}")
    if mode != "enhanced" and any(meta[k] for k in (*FLAGS, "incremental_mel_reused_frames", "incremental_mel_computed_frames", "incremental_mel_us")):
        raise ValueError(f"{mode} step {step}: incremental frontend ran unexpectedly")
    if (mode == "off" or step == 0) and (meta["prompt_cached_positions"] or meta["encoder_cache_hits"]):
        raise ValueError(f"{mode} step {step}: unexpected cross-request reuse")
    if meta["incremental_mel_used"] and (meta["incremental_mel_fallback"] or meta["incremental_mel_mismatch"]):
        raise ValueError(f"{mode} step {step}: inconsistent fallback")
    if not isinstance(meta["token_ids"], list) or not isinstance(meta["preview_raw"], str):
        raise ValueError(f"{mode} step {step}: missing token trace or rollback state")
    if meta["prefix_token_count"] > meta["previous_token_count"]:
        raise ValueError(f"{mode} step {step}: invalid rollback token counts")


def capture(port, pcm, mode, lookahead, labels, reference, record):
    session = uuid.uuid4().hex
    previous = ""
    rows = []
    for step, (end, final) in enumerate(endpoints(len(pcm) // 2, lookahead)):
        fields = dict(stream="true", include_generation_metadata="true", preview_session=session,
                      preview_step=str(step), preview_final=str(final).lower(), previous_raw=previous,
                      streaming_cache_mode=mode)
        elapsed, event = transcription_event(port, wav_bytes(pcm[:2 * end]), fields)
        meta = event["generation_metadata"]
        check_row(meta, mode, step)
        previous = meta["preview_raw"]
        row = dict(step=step, samples=end, final=final, request_ms=elapsed, text=event["text"], **meta)
        label = reference if final else next((text for lo, hi, text in labels if lo <= end <= hi), None)
        if label:
            row["label_quality"] = quality(label, row["text"])
        rows.append(row)
        record(row)
    if not rows[-1]["text"].strip():
        raise ValueError(f"{mode}: empty final transcript")
    return rows


def signature(row):
    return row["text"], row["preview_raw"], row["token_ids"]


def summarize(runs, audit, samples, reference, ids, backend, pcm_hash):
    fixed = next(rows for _, mode, rows in runs if mode == "off")
    results, failures = [], []
    for trial, mode, rows in runs:
        ref = audit if mode == "enhanced" else fixed
        if [r["samples"] for r in rows] != [r["samples"] for r in ref]:
            raise ValueError("quality reference uses different audio endpoints")
        exact_differences = [r["step"] for r, s in zip(rows, ref) if signature(r) != signature(s)]
        if exact_differences:
            failures.append(f"round {trial} {mode}: text/raw/token mismatch vs off on matched inputs at {exact_differences}")
        # Compare display at each nominal update across the different schedules.
        fixed_by_step = {r["step"]: r for r in fixed[:-1]}
        display_changes = [r["step"] for r in rows[:-1] if r["step"] not in fixed_by_step or
                           r["text"] != fixed_by_step[r["step"]]["text"]]
        if rows[-1]["text"] != fixed[-1]["text"]:
            failures.append(f"round {trial} {mode}: final display differs from fixed off")
        totals = {key: sum(r[key] for r in rows) for key in (*COUNTERS, *FLAGS, *STAGES)}
        if mode != "off" and not totals["prompt_cached_positions"]:
            failures.append(f"round {trial} {mode}: no cached Target positions")
        totals["accepted_mel_reused_frames"] = sum(
            r["incremental_mel_reused_frames"] for r in rows if r["incremental_mel_used"])
        totals["shadow_checked_mel_reused_frames"] = sum(
            r["incremental_mel_reused_frames"] for r in rows if r["incremental_mel_used"] and r["incremental_mel_verified"])
        totals["fast_mel_reused_frames"] = totals["accepted_mel_reused_frames"] - totals["shadow_checked_mel_reused_frames"]
        if mode == "enhanced" and not totals["accepted_mel_reused_frames"]:
            failures.append(f"round {trial} enhanced: no accepted stable-frame reuse; "
                            f"{totals['incremental_mel_fallback']}/{len(rows)} requests fell back")
        results.append(dict(trial=trial, mode=mode, steps=len(rows), cumulative_request_ms=sum(r["request_ms"] for r in rows),
                            final_request_ms=rows[-1]["request_ms"], same_schedule_mismatch_steps=exact_differences,
                            nominal_partial_text_differences=display_changes, final_matches_fixed_off=rows[-1]["text"] == fixed[-1]["text"],
                            final_quality=rows[-1]["label_quality"], labeled_partials=[
                                dict(step=r["step"], samples=r["samples"], **r["label_quality"])
                                for r in rows[:-1] if "label_quality" in r], totals=totals))
    per_mode = {}
    for mode in MODES:
        group = [r for r in results if r["mode"] == mode]
        paired = []
        for r in group:
            baseline = next(b for b in results if b["mode"] == "off" and b["trial"] == r["trial"])
            paired.append(100 * (1 - r["cumulative_request_ms"] / baseline["cumulative_request_ms"]))
        labeled = [partial for r in group for partial in r["labeled_partials"]]
        labeled_units = sum(p["reference_units"] for p in labeled)
        per_mode[mode] = dict(
            labeled_partial_mer=(sum(p["edits"] for p in labeled) / labeled_units if labeled_units else None),
            median_cumulative_ms=statistics.median(r["cumulative_request_ms"] for r in group),
            median_final_ms=statistics.median(r["final_request_ms"] for r in group),
            paired_saved_pct=paired, median_paired_saved_pct=statistics.median(paired),
            median_final_mer=statistics.median(r["final_quality"]["mixed_error_rate"] for r in group),
            same_schedule_exact=all(not r["same_schedule_mismatch_steps"] for r in group),
            final_matches_fixed_off=all(r["final_matches_fixed_off"] for r in group),
            nominal_partial_differing_steps=sorted({step for r in group for step in r["nominal_partial_text_differences"]}),
            median_counters={k: statistics.median(r["totals"][k] for r in group) for k in (*COUNTERS, *FLAGS, *STAGES, "accepted_mel_reused_frames",
                                                                                      "shadow_checked_mel_reused_frames", "fast_mel_reused_frames")})
    return dict(schema_version=1, passed=not failures, failures=failures, backend=backend, fixture_ids=ids,
                pcm_sha256=pcm_hash, samples=samples, reference_text=reference, runs=results, modes=per_mode,
                quality_control="Untimed off replay of enhanced audio endpoints; timings exclude startup and warm-up.")


def report_lines(result):
    lines = [f"Streaming cache replay | {result['backend']} | {result['samples']/RATE:.2f} s public speech | "
             f"{len(result['runs']) // 3} balanced rounds"]
    for mode, m in result["modes"].items():
        cnt = m["median_counters"]
        partial_mer = m["labeled_partial_mer"]
        partial_score = f"{partial_mer:.1%}" if partial_mer is not None else "unavailable"
        lines.append(f"{mode}: cumulative {m['median_cumulative_ms']:.0f} ms, final request {m['median_final_ms']:.0f} ms, "
                     f"paired time saved vs off {m['median_paired_saved_pct']:+.1f}%, final MER {m['median_final_mer']:.1%}, "
                     f"silence-aligned partial MER {partial_score}, matched-input text/raw/IDs {'equal' if m['same_schedule_exact'] else 'differ'}, "
                     f"nominal partials changed at {m['nominal_partial_differing_steps']}, "
                     f"cached positions {cnt['prompt_cached_positions']:g}, fast-path mel frames reused {cnt['fast_mel_reused_frames']:g}, "
                     f"candidate frames also checked by full frontend {cnt['shadow_checked_mel_reused_frames']:g}, "
                     f"verified/fallback requests {cnt['incremental_mel_verified']:g}/{cnt['incremental_mel_fallback']:g}")
    lines.extend(result["failures"])
    return lines


def measure(args):
    args.logs.mkdir(parents=True, exist_ok=True)
    marker = args.logs / "summary.json"
    marker.unlink(missing_ok=True)
    text_report = args.logs / "summary.txt"
    text_report.write_text("Streaming cache replay in progress. Completed runs follow.\n", encoding="utf-8")
    eval_dir = args.assets / "eval"
    pcm, ref, silence, ids = public_fixture(eval_dir)
    wav_warmup = (eval_dir / "en-3.wav").read_bytes()
    runs = []
    with (args.logs / "steps.jsonl").open("w", encoding="utf-8") as data:
        def run(trial, mode, lookahead, name):
            log = args.logs / (name + ".log")
            print(f"[voxt] Streaming replay {name}", flush=True)
            device = "hexagon" if args.backend == "hexagon" else None
            env = dict(VOXT_PROFILE_ENCODER_CACHE="0", OMNI_DFLASH_PROFILE="0",
                       VOXT_EXPERIMENTAL_ENCODER_CACHE="0", VOXT_EXPERIMENTAL_TARGET_KV="0",
                       VOXT_INCREMENTAL_MEL="0", VOXT_VERIFY_INCREMENTAL_MEL="0")
            with server(args, True, False, 512, log, target_backend=args.backend, draft_backend=device,
                        audio_backend=device, extra_env=env) as (port, _):
                with wave.open(io.BytesIO(wav_warmup), "rb") as w:
                    warm_pcm = w.readframes(w.getnframes())
                capture(port, warm_pcm, mode, lookahead, [], "", lambda r: None)

                def save(row):
                    data.write(json.dumps(dict(run=name, trial=trial, mode=mode, **row), ensure_ascii=False) + "\n")
                    data.flush()

                rows = capture(port, pcm, mode, lookahead, silence, ref, save)
                line = (f"{name} | {len(rows)} updates | cumulative {sum(r['request_ms'] for r in rows):.0f} ms | "
                        f"final {rows[-1]['request_ms']:.0f} ms | final MER {rows[-1]['label_quality']['mixed_error_rate']:.1%}")
                with text_report.open("a", encoding="utf-8") as progress:
                    print(line, file=progress)
                print(f"[voxt] {line}", flush=True)
            if device:
                verify_log(log, "hexagon", "hexagon", False)
            return rows

        # Keep the quality control outside all timed rounds.
        audit = run(0, "off", True, "quality-off-enhanced-schedule")
        for trial, order in enumerate(orders(args.repeats), 1):
            for mode in order:
                rows = run(trial, mode, mode == "enhanced", f"round-{trial}-{mode}")
                runs.append((trial, mode, rows))
    summary = summarize(runs, audit, len(pcm) // 2, ref, ids, args.backend, hashlib.sha256(pcm).hexdigest())
    artifacts = [args.server]
    # On the macOS host, the HTTP implementation and audio frontend are dynamically linked.
    for lib in ("libllama-server-impl.dylib", "libmtmd.1.dylib"):
        path = args.server.parent / lib
        if path.is_file():
            artifacts.append(path)
    summary["binary_sha256"] = {p.name: hashlib.sha256(p.read_bytes()).hexdigest() for p in artifacts}
    manifest = args.assets / "verify_manifest.json"
    if manifest.is_file():
        files = json.loads(manifest.read_text(encoding="utf-8-sig"))["files"]
        summary["model_manifest_sha256"] = {f: h for f, h in files.items() if f.startswith("models/")}
    lines = report_lines(summary)
    (args.logs / "summary.txt").write_text("\n".join(lines) + "\n", encoding="utf-8")
    for line in lines:
        print(f"[voxt] {line}", flush=True)
    temp = marker.with_suffix(".tmp")
    temp.write_text(json.dumps(summary, ensure_ascii=False, indent=2), encoding="utf-8")
    temp.replace(marker)
    if not summary["passed"]:
        raise RuntimeError(f"Streaming-cache quality checks failed. See {marker}")


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    for key in ("server", "assets", "ops", "logs"):
        ap.add_argument("--" + key, type=Path, required=True)
    ap.add_argument("--backend", choices=("cpu", "hexagon"), default="hexagon")
    ap.add_argument("--repeats", type=int, choices=(3, 6), default=3)
    options = ap.parse_args()
    try:
        measure(options)
    except Exception as exc:
        if options.logs.is_dir():
            with (options.logs / "summary.txt").open("a", encoding="utf-8") as progress:
                print(f"Incomplete: {exc}", file=progress)
        print(f"[voxt] Incomplete: {exc}", flush=True)
        raise
