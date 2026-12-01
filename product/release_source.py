"""Write editable application sources and the exact patched native engine into a release."""
import json
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]
PIN = json.loads((ROOT / "sources.lock.json").read_text())["llama_cpp"]
# These are the inputs to the native CMake build with the optional web client disabled.
ENGINE = ["CMakeLists.txt", "LICENSE", "AUTHORS", "README.md", "app", "cmake", "common", "ggml", "include",
          "licenses", "scripts", "src", "tools", "vendor", "ui/apps/chat/CMakeLists.txt",
          "ui/apps/chat/sources.cmake", "ui/apps/chat/ui.cpp.in", "ui/apps/chat/ui.h.in"]
PROJECT = ["desktop", "native", "product", "patches/llama-voxt.patch", "sources.lock.json", "README.md",
           "scripts/win-arm64/build_native.ps1", "scripts/win-arm64/llvm-mingw.cmake", "scripts/win-arm64/find_hexagon_sdk.ps1",
           "scripts/win-arm64/install_hexagon_sdk.ps1", "scripts/win-arm64/download_hexagon_sdk_web.ps1",
           "scripts/win-arm64/windows_tool_download.ps1"]


def source_paths():
    manifest = ROOT / "source-files.json"
    if manifest.is_file():
        return json.loads(manifest.read_text(encoding="utf-8"))
    raw = subprocess.check_output(["git", "ls-files", "-z", "--", *PROJECT], cwd=ROOT)
    return sorted(os.fsdecode(p) for p in raw.split(b"\0") if p)


def write_source(archive, engine_repo):
    paths = source_paths()
    for rel in paths:
        if Path(rel).is_absolute() or ".." in Path(rel).parts:
            raise ValueError(f"Unexpected source path: {rel}")
        archive.write(ROOT / rel, "src/" + rel)
    if (ROOT / "source-files.json").is_file():
        archive.writestr("src/source-files.json", json.dumps(paths, ensure_ascii=False))
        return
    repo = engine_repo or ROOT / ".local/llama-release.git"
    if not repo.exists():
        subprocess.run(["git", "init", "--bare", str(repo)], check=True)
    if subprocess.run(["git", "-C", str(repo), "cat-file", "-e", PIN["commit"] + "^{commit}"],
                      stderr=subprocess.DEVNULL).returncode:
        subprocess.run(["git", "-C", str(repo), "fetch", "--depth=1", "--no-tags", PIN["repo"], PIN["commit"]], check=True)
    with TemporaryDirectory() as scratch:
        work = Path(scratch)
        tar = work / "llama.tar"
        subprocess.run(["git", "-C", str(repo), "archive", "-o", str(tar), PIN["commit"], *ENGINE], check=True)
        subprocess.run(["tar", "-xf", str(tar), "-C", str(work)], check=True)
        tar.unlink()
        patch = (ROOT / "patches/llama-voxt.patch").read_bytes().replace(b"\r\n", b"\n")
        subprocess.run(["git", "apply", "--no-index", "--whitespace=nowarn", "-"], cwd=work, input=patch,
                       env={**os.environ, "GIT_CEILING_DIRECTORIES": str(work.parent)}, check=True)
        for file in sorted(work.rglob("*")):
            if file.is_file():
                rel = "llama.cpp/" + file.relative_to(work).as_posix()
                paths.append(rel)
                archive.write(file, "src/" + rel)
    archive.writestr("src/source-files.json", json.dumps(paths, ensure_ascii=False))
