"""Relink an isolated macOS probe from this Pilot revision's existing CMake objects."""
import json
from pathlib import Path
import shlex
import shutil
import subprocess

tools = Path(__file__).resolve().parent
root = tools.parents[1]
base = root / "build/voxt-e97aa47bf370"
probe = root / ".local/incremental-server-probe"
build = probe / "build"
source = probe / "source"
commands = json.loads((base / "compile_commands.json").read_text())
units = {"mtmd.cpp": "mtmd", "server-context.cpp": "server"}
probe.mkdir(parents=True, exist_ok=True)
if not build.exists():
    subprocess.run(["cp", "-cR", str(base), str(build)], check=True)
rows = []
for unit, group in units.items():
    row = next(row for row in commands if Path(row["file"]).name == unit)
    original = Path(row["file"])
    staged = source / "tools" / group / unit
    staged.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(original, staged)
    rows.append((row, original, staged))
subprocess.run(["patch", "--batch", "-p1", "-i", tools / "server_probe.patch"], cwd=source, check=True)

def redirected(command):
    return [arg.replace(str(base), str(build)) for arg in shlex.split(command)]

for row, original, staged in rows:
    args = redirected(row["command"])
    args[args.index(str(original))] = str(staged)
    args[1:1] = ["-I", str(tools), "-iquote", str(original.parent)]
    subprocess.run(args, cwd=build / Path(row["directory"]).relative_to(base), check=True)
for group, target in [("mtmd", "mtmd"), ("server", "server-context"), ("server", "llama-server-impl"),
                      ("server", "qwen3_asr_server")]:
    directory = build / "tools" / group
    if target == "server-context":
        (directory / "libserver-context.a").unlink(missing_ok=True)
    for line in (directory / "CMakeFiles" / (target + ".dir") / "link.txt").read_text().splitlines():
        if line.strip():
            subprocess.run(redirected(line), cwd=directory, check=True)
print(build / "bin/qwen3_asr_server")
