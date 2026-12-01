"""Build the full Voxt desktop application and its Windows recording helper."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]


def build(payload, debug):
    source = ROOT / "desktop"
    payload.mkdir(exist_ok=True, parents=True)
    env = {**os.environ, "CGO_ENABLED": "0", "GOFLAGS": "-buildvcs=false"}
    with TemporaryDirectory() as scratch:
        subprocess.run(["go", "tool", "mygo", "build", "-skip-installer",
                        "-platform", "windows/arm64", "-o", scratch, "."],
                       cwd=source, env=env, check=True)
        package = Path(scratch) / "windows-arm64"
        dll = package / "mygo-sqlite3.dll"
        manifest = json.loads((source / "third_party/mygo/plugins/sqlite/mygo-plugin.json").read_text())
        pin = manifest["libraries"][0]["files"]["windows-arm64"]["sha256"]
        if hashlib.sha256(dll.read_bytes()).hexdigest() != pin:
            raise ValueError("The Windows ARM64 SQLite library has an unexpected digest")
        for name in ("Snap-Voxt.exe", "mygo-sqlite3.dll", "icon.png", "NOTICE", "LICENSE"):
            shutil.copyfile(package / name, payload / name)
        shutil.copytree(package / "LICENSES", payload / "licenses", dirs_exist_ok=True)
    toolchain = subprocess.check_output(["go", "env", "GOVERSION"], cwd=source, env=env, text=True).strip()
    win = {**env, "GOTOOLCHAIN": toolchain, "GOOS": "windows", "GOARCH": "arm64"}
    if debug:
        subprocess.run(["go", "build", "-gcflags=all=-N -l", "-o", str(payload / "Snap-Voxt.exe"), "."],
                       cwd=source, env=win, check=True)
    flags = ["-gcflags=all=-N -l"] if debug else ["-trimpath", "-ldflags", "-s -w"]
    subprocess.run(["go", "build", *flags, "-o", str(payload / "voxtnew-helper.exe"), "."],
                   cwd=ROOT / "native/windows-helper", env=win, check=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("payload", type=Path)
    parser.add_argument("--debug", action="store_true")
    args = parser.parse_args()
    build(args.payload.resolve(), args.debug)
