import io
import unittest
from unittest.mock import patch
import wave

import bench_cache_modes as bench


def metadata(mode, step):
    result = dict.fromkeys(bench.COUNTERS, 0)
    result.update(dict.fromkeys(bench.FLAGS, False))
    result.update(dict.fromkeys(bench.STAGES, 0.0))
    result.update(streaming_cache_mode=mode, finish_reason="stop", token_ids=[step], preview_raw=str(step))
    if mode != "off" and step:
        result["prompt_cached_positions"] = 9
    if mode == "enhanced":
        result.update(incremental_mel_used=True, incremental_mel_reused_frames=step * 50)
    return result


class CacheReplayTests(unittest.TestCase):
    def test_orders_balance_position_and_all_six_permutations(self):
        for count in (3, 6):
            orders = bench.orders(count)
            for i in range(3):
                for mode in bench.MODES:
                    self.assertEqual([row[i] for row in orders].count(mode), count // 3)
        self.assertEqual(len(set(bench.orders(6))), 6)

    def test_wire_state_real_lookahead_and_short_final(self):
        sample_count = 8 * bench.RATE + 400
        pcm = bytes((i % 251 for i in range(2 * sample_count)))
        requests = []

        def fake_request(port, wav, fields):
            with wave.open(io.BytesIO(wav)) as audio:
                n = audio.getnframes()
                self.assertEqual(audio.readframes(n), pcm[:2 * n])
            requests.append((n, fields))
            return 2.0, dict(text="声", generation_metadata=metadata(fields["streaming_cache_mode"], len(requests)-1))

        with patch.object(bench, "transcription_event", side_effect=fake_request):
            rows = bench.capture(1, pcm, "enhanced", True, [(1, 40000, "声")], "声", lambda r: None)
        self.assertEqual([n for n, _ in requests], [32000, 64000, 96000, 128040, sample_count])
        self.assertEqual(len({f["preview_session"] for _, f in requests}), 1)
        self.assertEqual([f["previous_raw"] for _, f in requests], ["", "0", "1", "2", "3"])
        self.assertEqual([f["preview_final"] for _, f in requests], ["false"] * 4 + ["true"])
        self.assertTrue(all(f["streaming_cache_mode"] == "enhanced" for _, f in requests))
        self.assertEqual(rows[0]["label_quality"]["edits"], 0)
        self.assertNotIn("label_quality", rows[1])
        self.assertEqual(rows[-1]["label_quality"]["mixed_error_rate"], 0)
        self.assertEqual(list(bench.endpoints(128020, True))[-2:], [(96000, False), (128020, True)])

    def test_mode_echo_and_cache_invariants(self):
        for mode, mutation in [("off", {"streaming_cache_mode": "basic"}),
                               ("basic", {"incremental_mel_used": True}),
                               ("off", {"prompt_cached_positions": 8}),
                               ("enhanced", {"incremental_mel_fallback": True}),
                               ("basic", {"prefix_token_count": 7})]:
            with self.subTest(mode=mode, mutation=mutation):
                meta = metadata(mode, 1)
                meta.update(mutation)
                with self.assertRaises(ValueError):
                    bench.check_row(meta, mode, 1)

    def test_distinguishes_schedule_from_cache_output_changes(self):
        def rows(mode, shifted):
            out = []
            for i in range(3):
                text = "新" if i == 1 and shifted else "声"
                row = dict(step=i, text=text, samples=100*i+(40 if i == 1 and shifted else 0),
                           request_ms=1.0, **metadata(mode, i))
                if i == 2:
                    row["label_quality"] = bench.quality("声", text)
                out.append(row)
            return out

        audit = rows("off", True)
        runs = [(1, mode, rows(mode, mode == "enhanced")) for mode in bench.MODES]
        result = bench.summarize(runs, audit, 200, "声", ["public"], "cpu", "abc")
        self.assertTrue(result["passed"])
        enhanced = result["modes"]["enhanced"]
        self.assertEqual(enhanced["nominal_partial_differing_steps"], [1])
        self.assertTrue(enhanced["same_schedule_exact"])
        self.assertEqual(enhanced["median_counters"]["fast_mel_reused_frames"], 150)
        runs[2][2][2]["incremental_mel_verified"] = True
        result = bench.summarize(runs, audit, 200, "声", ["public"], "cpu", "abc")
        counters = result["modes"]["enhanced"]["median_counters"]
        self.assertEqual(counters["fast_mel_reused_frames"], 50)
        self.assertEqual(counters["shadow_checked_mel_reused_frames"], 100)
        runs[2][2][1]["token_ids"] = [999]
        result = bench.summarize(runs, audit, 200, "声", ["public"], "cpu", "abc")
        self.assertFalse(result["passed"])
        self.assertEqual(result["runs"][2]["same_schedule_mismatch_steps"], [1])
        runs[2][2][1]["token_ids"] = [1]
        for r in runs[2][2]:
            r["incremental_mel_used"] = False
            r["incremental_mel_fallback"] = True
        result = bench.summarize(runs, audit, 200, "声", ["public"], "cpu", "abc")
        self.assertFalse(result["passed"])
        self.assertIn("3/3 requests fell back", result["failures"][0])


if __name__ == "__main__":
    unittest.main()
