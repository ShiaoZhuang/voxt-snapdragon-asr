# Replay the public fixture on the installed pilot. update_and_verify.ps1 supplies the immutable snapshot paths.
[CmdletBinding()]
param(
    [string]$InstallDirectory,
    [string]$BuildDirectory,
    [string]$LogDirectory,
    [string]$Server,
    [string]$OpsDirectory,
    [ValidateSet(3, 6)][int]$Repeats = 3
)
$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '../..')).Path
if ($BuildDirectory) {
    $repo = Split-Path -Parent (Split-Path -Parent ([IO.Path]::GetFullPath($BuildDirectory)))
} else {
    $repo = $source
    # update_and_verify.ps1 can run a checkout under the installed repository's .local directory.
    if ((Split-Path -Leaf $source) -eq 'source' -and (Split-Path -Leaf (Split-Path -Parent $source)) -eq 'win-arm64-handoff') {
        $repo = (Resolve-Path -LiteralPath (Join-Path $source '../../..')).Path
    }
}
if (!$InstallDirectory) { $InstallDirectory = Join-Path $repo 'dist/voxt-snapdragon-veri-1' }
if (!$LogDirectory) {
    $run = (Get-Date -Format 'yyyyMMdd-HHmmss-fff') + '-' + $PID
    $LogDirectory = Join-Path $repo ".local/win-arm64-handoff/runs/$run"
}
$log = Join-Path $LogDirectory 'streaming-cache'
$study = Join-Path $source 'tools/streaming-frontend/bench_cache_modes.py'
$summary = Join-Path $log 'summary.json'
$report = Join-Path $log 'summary.txt'
$workflow = Join-Path $LogDirectory 'workflow_summary.txt'
New-Item -ItemType Directory -Force -Path $log | Out-Null
foreach ($file in @($summary, $report)) {
    if (Test-Path -LiteralPath $file) { Remove-Item -LiteralPath $file }
}
try {
    if (!$Server -or !$OpsDirectory) {
        $release = Get-Content -LiteralPath (Join-Path $PSScriptRoot 'desktop_pilot.json') -Raw -Encoding UTF8 | ConvertFrom-Json
        $pilot = Join-Path $repo ".local/voxt-user-test/$($release.tag)"
        $launcher = Join-Path $pilot 'open_voxt_user_test.ps1'
        if (!(Test-Path -LiteralPath $launcher -PathType Leaf)) {
            throw "Pilot $($release.tag) is not installed. Run scripts/win-arm64/update_and_verify.ps1 first."
        }
        & $launcher -VerifyOnly
        if (!$Server) { $Server = Join-Path $pilot 'backend/qwen3_asr_server.exe' }
        if (!$OpsDirectory) { $OpsDirectory = Join-Path $pilot 'ops' }
    }
    $python = (Get-Command python -CommandType Application | Select-Object -First 1).Source
    & $python $study --server $Server --assets $InstallDirectory --ops $OpsDirectory --logs $log --backend hexagon --repeats $Repeats | Out-Host
    if ($LASTEXITCODE -ne 0) { throw "Streaming-cache replay exited with code $LASTEXITCODE. See $log" }
    $result = Get-Content -LiteralPath $summary -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($result.schema_version -ne 1 -or $result.passed -ne $true) { throw "Streaming-cache replay did not pass. See $summary" }
    @(Get-Content -LiteralPath $report -Encoding UTF8; "Per-step measurements: $log") |
        Set-Content -LiteralPath $workflow -Encoding UTF8
} catch {
    $message = "Streaming-cache replay INCOMPLETE | $($_.Exception.Message)"
    if (Test-Path -LiteralPath $summary) {
        try {
            $failedResult = Get-Content -LiteralPath $summary -Raw -Encoding UTF8 | ConvertFrom-Json
            if ($failedResult.passed -eq $true) {
                Move-Item -LiteralPath $summary -Destination (Join-Path $log 'summary.incomplete.json') -Force
            }
        } catch { Write-Warning "Could not read the incomplete summary: $($_.Exception.Message)" }
    }
    @(
        if (Test-Path -LiteralPath $report) { Get-Content -LiteralPath $report -Encoding UTF8 }
        $message
        "Per-step measurements: $log"
    ) | Set-Content -LiteralPath $workflow -Encoding UTF8
    Write-Host "[voxt] $message"
    throw
}
