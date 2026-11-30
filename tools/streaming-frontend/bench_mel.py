"""Benchmark the pinned CPU Qwen3-ASR frontend and emit timing/feature metadata.

Usage: python3 tools/streaming-frontend/bench_mel.py --build build/voxt-<sha> \
       --wav INPUT.wav --output report.json [--threads 5] [--trials 7]
Requires the source tree and shared libraries of scripts/build_voxt_backend.sh.
"""
import argparse
import json
from pathlib import Path
import shlex
import subprocess
import tempfile
import wave

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for key in ('build', 'wav', 'output'):
        parser.add_argument('--' + key, type=Path, required=True)
    parser.add_argument('--threads', type=int, default=5)
    parser.add_argument('--trials', type=int, default=7)
    parser.add_argument('--matrix', type=Path, help='optional private raw float32 mel output')
    parser.add_argument('--end-samples', type=int, nargs='+', help='custom increasing prefix lengths in samples')
    args = parser.parse_args()
    with wave.open(str(args.wav)) as wav:
        if (wav.getframerate(), wav.getnchannels(), wav.getsampwidth(), wav.getcomptype()) != (16000, 1, 2, 'NONE'):
            raise ValueError('expected mono, 16-kHz, signed 16-bit PCM WAV')
        pcm = wav.readframes(wav.getnframes())
    build = args.build.resolve()
    row = next(r for r in json.loads((build/'compile_commands.json').read_text()) if r['file'].endswith('/mtmd-audio.cpp'))
    source = Path(row['file']).parents[2]
    libs = build/'bin'
    compiler = shlex.split(row['command'])[0]
    with tempfile.TemporaryDirectory() as tmp:
        exe = Path(tmp)/'bench_mel'
        subprocess.run([compiler, '-std=c++17', '-O3', '-DNDEBUG',
                        '-I'+str(source/'tools/mtmd'), '-I'+str(source/'ggml/include'), '-I'+str(source/'include'),
                        '-I'+str(source/'vendor'), str(Path(__file__).with_suffix('.cpp')),
                        '-L'+str(libs), '-Wl,-rpath,'+str(libs), '-lmtmd', '-lggml',
                        '-lggml-base', '-lggml-cpu', '-o', str(exe)], check=True)
        command = [exe, str(args.threads), str(args.trials), args.matrix or '']
        command.extend(map(str, args.end_samples or []))
        data = subprocess.check_output(command, input=pcm)
    report = json.loads(data)
    report['source_revision'] = (source/'.source-revision').read_text().strip()
    args.output.write_text(json.dumps(report, indent=2)+'\n')

if __name__ == '__main__':
    main()
