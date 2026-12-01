"""Build a ready-to-run Windows ARM64 portable folder or release ZIP."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from zipfile import ZIP_DEFLATED, ZipFile

ROOT = Path(__file__).resolve().parents[1]
VERSION = "1.5.1"
NAME = f"Snap-Voxt-{VERSION}-windows-arm64"
DEPENDENCIES = json.loads((ROOT / "product/runtime-files.json").read_text())


def get_upstream(cache):
    pin = json.loads((ROOT / "sources.lock.json").read_text())["voxt"]
    repo = cache / "voxt-upstream.git"
    if not repo.exists():
        subprocess.run(["git", "init", "--bare", str(repo)], check=True)
    if subprocess.run(["git", "-C", str(repo), "cat-file", "-e", pin["public_commit"] + "^{commit}"],
                      stderr=subprocess.DEVNULL).returncode:
        subprocess.run(["git", "-C", str(repo), "fetch", "--depth=1", "--no-tags",
                        pin["repo"], pin["public_commit"]], check=True)
    return repo


def copy_pinned(source, app):
    for rel, digest in DEPENDENCIES.items():
        data = (source / rel).read_bytes() if isinstance(source, Path) else source.read("app/" + rel)
        if hashlib.sha256(data).hexdigest() != digest:
            raise ValueError(f"Unexpected runtime file: {rel}")
        dest = app / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_bytes(data)


def release_zip(out, dest):
    files = ["Snap-Voxt.exe", "README.txt", "app/Snap-Voxt.exe", "app/voxtnew-helper.exe",
             *("app/" + rel for rel in DEPENDENCIES)]
    files.extend(p.relative_to(out).as_posix() for p in (out / "app/licenses/Voxt").rglob("*") if p.is_file())
    with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as tmp:
        temp = Path(tmp.name)
    try:
        with ZipFile(temp, "w", ZIP_DEFLATED, compresslevel=6) as z:
            for rel in sorted(files):
                z.write(out / rel, arcname=rel)
        os.replace(temp, dest)
    finally:
        temp.unlink(missing_ok=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--upstream", type=Path, help="existing sglang-omni Git checkout with the locked commit")
    p.add_argument("--runtime", type=Path, help="pinned app/ directory or portable release ZIP")
    p.add_argument("--backend-dir", type=Path, help="use your own qwen3_asr_server.exe and OpenCL.dll")
    p.add_argument("--out", type=Path, default=ROOT / "dist/Snap-Voxt")
    p.add_argument("--zip", action="store_true", help="also write the portable release ZIP")
    args = p.parse_args()
    cache, out = ROOT / ".local", args.out.resolve()
    cache.mkdir(exist_ok=True)
    app = out / "app"
    app.mkdir(exist_ok=True, parents=True)
    runtime = args.runtime or cache / (NAME + ".zip")
    if not args.runtime and not runtime.exists():
        url = f"https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/v{VERSION}/{NAME}.zip"
        part = runtime.with_suffix(".partial")
        cmd = ["curl.exe", "--ssl-revoke-best-effort"] if os.name == "nt" else ["curl"]
        subprocess.run(cmd + ["--fail", "--location", "--connect-timeout", "20", "--max-time", "300",
                              "--output", str(part), url], check=True)
        part.replace(runtime)
    if runtime.is_dir():
        copy_pinned(runtime, app)
    else:
        with ZipFile(runtime) as archive:
            copy_pinned(archive, app)
    if args.backend_dir:
        for name in ("qwen3_asr_server.exe", "OpenCL.dll"):
            shutil.copyfile(args.backend_dir / name, app / "backend" / name)
    repo = args.upstream or get_upstream(cache)
    subprocess.run([sys.executable, str(ROOT / "product/build-desktop.py"), str(repo), str(app)], check=True)
    launcher = ROOT / "product/portable"
    subprocess.run(["go", "test", "-count=1", "./..."], cwd=launcher, check=True)
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w",
                    "-o", str(out / "Snap-Voxt.exe"), "."], cwd=launcher,
                   env={**os.environ, "GOOS": "windows", "GOARCH": "arm64", "CGO_ENABLED": "0"}, check=True)
    shutil.copyfile(ROOT / "product/README.txt", out / "README.txt")
    if args.zip:
        dest = out.parent / (NAME + ".zip")
        release_zip(out, dest)
        print(dest)
    print(out / "Snap-Voxt.exe")


if __name__ == "__main__":
    main()
