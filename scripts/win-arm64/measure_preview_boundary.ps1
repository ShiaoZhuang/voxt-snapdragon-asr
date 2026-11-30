# Run the two timing schedules against the locally installed Pilot 1.3 HTP backend.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$InstallDirectory,
    [Parameter(Mandatory)][string]$BuildDirectory,
    [Parameter(Mandatory)][string]$LogDirectory
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent (Split-Path -Parent $BuildDirectory)
$pilot = Join-Path $repo '.local/voxt-user-test/voxt-snapdragon-user-test-1-3'
$launcher = Join-Path $pilot 'open_voxt_user_test.ps1'
if (!(Test-Path -LiteralPath $launcher)) { throw 'Install the verified Pilot 1.3 using the standard desktop route first.' }
& $launcher -VerifyOnly
$log = Join-Path $LogDirectory 'preview-boundary'
$study = Join-Path $PSScriptRoot '../../tools/streaming-frontend/bench_boundary.py'
$python = (Get-Command python -CommandType Application | Select-Object -First 1).Source
$argsForStudy = @('--server', (Join-Path $pilot 'backend/qwen3_asr_server.exe'), '--assets', $InstallDirectory,
                  '--ops', (Join-Path $pilot 'ops'), '--logs', $log, '--backend', 'hexagon')
if ($env:VOXT_PREVIEW_TEST_WAV) { $argsForStudy += @('--wav', $env:VOXT_PREVIEW_TEST_WAV) }
& $python $study @argsForStudy | Out-Host
if ($LASTEXITCODE -ne 0) { throw "Preview boundary study failed. See $log" }
$r = Get-Content -LiteralPath (Join-Path $log 'summary.json') -Raw -Encoding UTF8 | ConvertFrom-Json
@(
    "Preview boundary | HTP0 audio, Target and Q4 draft | samples: $($r.samples)"
    "Fixed vs 40-sample lookahead | cumulative request time saved: $([math]::Round($r.saved_pct, 1))% | all preview text and IDs equal: $($r.all_steps_equal)"
    "Measurements: $log"
) | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $LogDirectory 'workflow_summary.txt')
