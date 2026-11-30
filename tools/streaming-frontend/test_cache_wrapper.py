"""Exercise the public PowerShell wrapper in a disposable installed-pilot layout."""
import json
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class WrapperTest(unittest.TestCase):
    def test_standalone_snapshot_and_failed_measurements_remain_visible(self):
        root = Path(__file__).resolve().parents[2]
        pwsh = shutil.which("pwsh") or shutil.which("powershell") or root / ".local/verification-tools/pwsh/pwsh"
        if not Path(pwsh).is_file() or not shutil.which("python"):
            self.skipTest("PowerShell and python are required")
        with tempfile.TemporaryDirectory() as temp:
            repo = Path(temp)
            scripts = repo / "scripts/win-arm64"
            scripts.mkdir(parents=True)
            wrapper = scripts / "measure_streaming_cache.ps1"
            shutil.copyfile(root / "scripts/win-arm64" / wrapper.name, wrapper)
            (scripts / "desktop_pilot.json").write_text(json.dumps({"tag": "test-pilot"}))
            pilot = repo / ".local/voxt-user-test/test-pilot"
            pilot.mkdir(parents=True)
            (pilot / "open_voxt_user_test.ps1").write_text("param([switch]$VerifyOnly)\nif (!$VerifyOnly) { throw 'expected VerifyOnly' }")
            study = repo / "tools/streaming-frontend/bench_cache_modes.py"
            study.parent.mkdir(parents=True)
            study.write_text("""import json, sys
from pathlib import Path
opts=dict(zip(sys.argv[1::2],sys.argv[2::2]))
logs=Path(opts['--logs'])
assert Path(opts['--server']).parent.parent.name=='test-pilot'
assert Path(opts['--ops']).parent.name=='test-pilot'
assert Path(opts['--assets']).name=='voxt-snapdragon-veri-1'
(logs/'summary.txt').write_text('basic 123 ms; differing steps [2]\\n')
(logs/'summary.json').write_text(json.dumps(dict(schema_version=1, passed=True)))
sys.exit(int(opts['--repeats'])==6)
""")
            command = [str(pwsh), "-NoProfile", "-File", str(wrapper)]
            for repeats, expected in ((3, 0), (6, 1)):
                result = subprocess.run(command + ["-Repeats", str(repeats)], capture_output=True, text=True)
                self.assertEqual(result.returncode == 0, expected == 0, result)
            reports = list((repo / ".local/win-arm64-handoff/runs").glob("*/workflow_summary.txt"))
            self.assertEqual(len(reports), 2)
            self.assertEqual(sum((p.parent / "streaming-cache/summary.json").exists() for p in reports), 1)
            reports = [p.read_text(encoding="utf-8-sig") for p in reports]
            self.assertTrue(all("123 ms" in report and "differing steps [2]" in report for report in reports))
            self.assertEqual(sum("INCOMPLETE" in report for report in reports), 1)


if __name__ == "__main__":
    unittest.main()
