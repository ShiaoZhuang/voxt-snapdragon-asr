"""Build the Snap-Voxt desktop and recording helper for Windows ARM64."""
import argparse
import json
import os
from pathlib import Path
import shutil
import subprocess
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]

def replace_once(path, old, new):
    value = path.read_text()
    if value.count(old) != 1:
        raise ValueError(f"pinned source changed at {path}")
    path.write_text(value.replace(old, new))

def build(repo, payload):
    payload.mkdir(exist_ok=True, parents=True)
    pin = json.loads((ROOT / "sources.lock.json").read_text())["voxt"]["public_commit"]
    (ROOT / ".local").mkdir(exist_ok=True)
    with TemporaryDirectory(dir=ROOT / ".local") as scratch:
        work = Path(scratch)
        archive = work / "source.tar"
        subprocess.run(["git", "-C", str(repo), "archive", "-o", str(archive), pin, "Voxt"], check=True)
        subprocess.run(["tar", "-xf", str(archive), "-C", str(work)], check=True)
        archive.unlink()
        env = {**os.environ, "GIT_CEILING_DIRECTORIES": str(work.parent), "CGO_ENABLED":"0"}
        for patch in ["patches/voxt-mlx-baseline.patch", "patches/voxt-windows-desktop.patch",
                      "tools/streaming-frontend/voxt-window-lookahead.patch", "tools/streaming-frontend/voxt-streaming-cache-settings.patch",
                      "tools/streaming-frontend/voxt-technical-preview.patch"]:
            subprocess.run(["git","-c","core.autocrlf=false","apply","--no-index","--include=Voxt/*","-"],
                           cwd=work, env=env, input=(ROOT / patch).read_bytes().replace(b"\r\n",b"\n"), check=True)
        src = work / "Voxt"
        shutil.copytree(ROOT / "product/desktop", src / "cmd/voxt-desktop")
        omni = src / "internal/omni"
        shutil.copytree(ROOT / "product/omni", omni, dirs_exist_ok=True)
        replace_once(omni / "final.go", """var loopback = &http.Client{Transport: &http.Transport{
	Proxy:               nil,
	MaxIdleConnsPerHost: 4,
	IdleConnTimeout:     30 * time.Second,
}}""", "var loopback = enterpriseClient()")
        replace_once(omni / "process.go", "cmd.Env = append(serverEnv(os.Environ()), cfg.Env...)\n\tstdin,",
                     'cmd.Env = append(append(serverEnv(os.Environ()), cfg.Env...), "VOXT_ENTERPRISE_IPC_TOKEN="+enterpriseToken)\n\tstdin,')
        replace_once(omni / "process.go", 'case ev.Event == "ready" && ev.Port > 0:',
                     'case ev.Event == "ready" && ev.Host == "127.0.0.1" && ev.Port > 0 && ev.Port <= 65535 && ev.PID == p.cmd.Process.Pid:')
        replace_once(src / "internal/deliver/deliver.go", "case self && !inTarget, r.Replace && !inTarget:", "case !inTarget:")
        replace_once(omni / "server.go", 'if err != nil && s.draft != "" {', 'if err != nil && s.draft != "" && !s.rt.cfg.Snapdragon {')
        replace_once(omni / "server.go", 's.rt.logf("warning", "%s has no draft folder (%s): starting without it", s.spec.ID, draft)',
                     'if s.rt.cfg.Snapdragon { return nil, errors.New("the local Q4 draft is missing") }\n\t\t\ts.rt.logf("warning", "%s has no draft folder (%s): starting without it", s.spec.ID, draft)')
        shutil.copy2(ROOT / "product/original_target_test.go", src / "internal/deliver/enterprise_test.go")
        subprocess.run(["go","test","-run","^TestEnterpriseOriginalTarget$","./internal/deliver"],cwd=src,env=env,check=True)
        subprocess.run(["go","test","-run","^(TestEnterpriseTransport|TestCumulativeRecordingCacheModes|TestLookaheadAfterQuietCut)$","./internal/omni"],cwd=src,env=env,check=True)
        subprocess.run(["go","test","-count=1","-v","-run","^TestEnterpriseDictation","./cmd/voxt-desktop"],cwd=src,env=env,check=True)
        go = subprocess.check_output(["go","env","GOVERSION"],cwd=src,env=env,text=True).strip()
        win = {**env,"GOOS":"windows","GOARCH":"arm64","GOTOOLCHAIN":go}
        for cwd, target, name, flags in [
            (src,"./cmd/voxt-desktop","Snap-Voxt.exe","-s -w -H=windowsgui"),
            (ROOT / "native/windows-helper",".","voxtnew-helper.exe","-s -w -X main.enterpriseNativeEditOnly=yes"),
        ]:
            subprocess.run(["go","build","-buildvcs=false","-trimpath","-ldflags",flags,"-o",str(payload / name), target],
                           cwd=cwd,env=win,check=True)
        shutil.copytree(src / "LICENSES",payload / "licenses/Voxt",dirs_exist_ok=True)
        for name in ["NOTICE","LICENSE"]:
            shutil.copy2(src/name,payload/"licenses/Voxt"/name)

if __name__=="__main__":
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("repo",type=Path); parser.add_argument("payload",type=Path)
    args=parser.parse_args()
    build(args.repo.resolve(),args.payload.resolve())
