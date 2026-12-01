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

from release_source import write_source

ROOT = Path(__file__).resolve().parents[1]
VERSION = "1.5.3"
NAME = f"Snap-Voxt-{VERSION}-windows-arm64"
DEPENDENCIES = json.loads((ROOT / "product/runtime-files.json").read_text())


def copy_pinned(source, app, backend_dir):
    for rel, digest in DEPENDENCIES.items():
        if backend_dir and rel in ("backend/qwen3_asr_server.exe", "backend/OpenCL.dll"):
            dest = app / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            custom = backend_dir / dest.name
            if custom.resolve() != dest.resolve():
                shutil.copyfile(custom, dest)
            continue
        data = (source / rel).read_bytes() if isinstance(source, Path) else source.read("app/" + rel)
        if hashlib.sha256(data).hexdigest() != digest:
            raise ValueError(f"Unexpected runtime file: {rel}")
        dest = app / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        if not isinstance(source, Path) or (source / rel).resolve() != dest.resolve():
            dest.write_bytes(data)


def release_zip(out, dest, engine_repo):
    files = ["Snap-Voxt.exe", "README.txt", "app/Snap-Voxt.exe", "app/voxtnew-helper.exe",
             *("app/" + rel for rel in DEPENDENCIES)]
    files.extend(["app/mygo-sqlite3.dll", "app/icon.png", "app/LICENSE", "app/NOTICE"])
    licenses = ROOT / "desktop/LICENSES"
    files.extend("app/licenses/" + p.relative_to(licenses).as_posix() for p in licenses.rglob("*") if p.is_file())
    with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as tmp:
        temp = Path(tmp.name)
    try:
        with ZipFile(temp, "w", ZIP_DEFLATED, compresslevel=6) as z:
            for rel in sorted(files):
                z.write(out / rel, arcname=rel)
            write_source(z, engine_repo)
        os.replace(temp, dest)
    finally:
        temp.unlink(missing_ok=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--debug", action="store_true", help="keep Go debug symbols and disable inlining/optimizations")
    p.add_argument("--engine-repo", type=Path, help="reuse a local llama.cpp git repository when building a release ZIP")
    p.add_argument("--runtime", type=Path, help="pinned app/ directory or portable release ZIP")
    p.add_argument("--backend-dir", type=Path, help="use your own qwen3_asr_server.exe and OpenCL.dll")
    p.add_argument("--out", type=Path, default=ROOT / "dist/Snap-Voxt")
    p.add_argument("--zip", action="store_true", help="also write the portable release ZIP")
    args = p.parse_args()
    cache, out = ROOT / ".local", args.out.resolve()
    cache.mkdir(exist_ok=True)
    app = out / "app"
    app.mkdir(exist_ok=True, parents=True)
    shipped = ROOT.parent / "app"
    runtime = args.runtime or (shipped if (ROOT / "source-files.json").is_file() else cache / "Snap-Voxt-1.5.2-runtime.zip")
    if not args.runtime and not runtime.exists() and not (ROOT / "source-files.json").is_file():
        url = "https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/v1.5.2/Snap-Voxt-1.5.2-windows-arm64.zip"
        part = runtime.with_suffix(".partial")
        cmd = ["curl.exe", "--ssl-revoke-best-effort"] if os.name == "nt" else ["curl"]
        subprocess.run(cmd + ["--fail", "--location", "--connect-timeout", "20", "--max-time", "300",
                              "--output", str(part), url], check=True)
        part.replace(runtime)
    if runtime.is_dir():
        copy_pinned(runtime, app, args.backend_dir)
    else:
        with ZipFile(runtime) as archive:
            copy_pinned(archive, app, args.backend_dir)
    debug = ["--debug"] if args.debug else []
    subprocess.run([sys.executable, str(ROOT / "product/build-desktop.py"), str(app), *debug], check=True)
    launcher = ROOT / "product/portable"
    subprocess.run(["go", "test", "-count=1", "./..."], cwd=launcher, check=True)
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-ldflags", "-s -w",
                    "-o", str(out / "Snap-Voxt.exe"), "."], cwd=launcher,
                   env={**os.environ, "GOOS": "windows", "GOARCH": "arm64", "CGO_ENABLED": "0"}, check=True)
    shutil.copyfile(ROOT / "product/README.txt", out / "README.txt")
    if args.zip:
        dest = out.parent / (NAME + ".zip")
        release_zip(out, dest, args.engine_repo)
        print(dest)
    print(out / "Snap-Voxt.exe")


if __name__ == "__main__":
    main()
