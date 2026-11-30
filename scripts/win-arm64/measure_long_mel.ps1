[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$InstallDirectory,
    [Parameter(Mandatory)][string]$BuildDirectory,
    [Parameter(Mandatory)][string]$LogDirectory
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent (Split-Path -Parent $BuildDirectory)
$pilot = Join-Path $repo '.local/voxt-user-test/voxt-snapdragon-user-test-1-4'
$result = (New-Item -ItemType Directory -Force -Path (Join-Path $LogDirectory 'long-mel')).FullName
$report = Join-Path $LogDirectory 'workflow_summary.txt'
$notes = [Collections.Generic.List[string]]::new()
function Report([string]$message) {
    $notes.Add($message)
    Write-Host "[voxt] $message"
}
$temp = $null
$saved = @{}
try {
    & (Join-Path $pilot 'open_voxt_user_test.ps1') -VerifyOnly
    $cfg = Get-Content -Raw -Encoding UTF8 -LiteralPath (Join-Path $pilot 'pilot.json') | ConvertFrom-Json
    $temp = (New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ('voxt-long-mel-' + [guid]::NewGuid().ToString('N')))).FullName
    Expand-Archive -LiteralPath (Join-Path $PSScriptRoot '../../tools/streaming-frontend/long-mel/benchmark-win-arm64.zip') -DestinationPath $temp
    $settings = @{}
    foreach ($p in $cfg.Environment.PSObject.Properties) { $settings[$p.Name] = [string]$p.Value }
    foreach ($name in $cfg.RemoveEnvironment) { $settings[$name] = $null }
    $settings['VOXT_LOCAL_MODEL_DIR'] = $cfg.Environment.VOXT_SNAPDRAGON_MODELS
    $settings['VOXT_PROBE_SERVER'] = $cfg.Environment.VOXTNEW_OMNI_RUNTIME
    $settings['VOXT_LONG_EVAL'] = Join-Path $InstallDirectory 'eval'
    $settings['VOXT_LONG_RESULTS'] = $result
    $settings['PATH'] = (Join-Path $pilot 'backend') + [IO.Path]::PathSeparator + $env:PATH
    foreach ($name in $settings.Keys) {
        $saved[$name] = [Environment]::GetEnvironmentVariable($name,'Process')
        [Environment]::SetEnvironmentVariable($name,$settings[$name],'Process')
    }
    Report 'Enhanced long replay | same 24.78 s recording, 2 s previews, 40-sample lookahead | dual vs full-only, AB/BA'
    $log = Join-Path $result 'bench.log'
    $timing = 'STOP = simulated Finish; FINAL = desktop ASR event'
    $forward = {
        if ($_ -match '\[voxt\] (.+)$') { Report $Matches[1] }
        $_
    }
    try {
        & (Join-Path $temp 'long-mel.exe') '-test.run=^TestEnhancedLongMel$' '-test.v' '-test.timeout=10m' |
            ForEach-Object $forward | Out-File -Encoding UTF8 -LiteralPath $log
        $benchExit = $LASTEXITCODE
    } catch [System.Management.Automation.ApplicationFailedException] {
        # A launch failure produced no observations. Never mix two clients'
        # timings, or conceal failures after a native run has already begun.
        if (Test-Path -LiteralPath (Join-Path $result 'runs.jsonl')) { throw }
        Report "Desktop probe could not start: $($_.Exception.Message)"
        $timing = 'STOP = simulated end of recording; FINAL = final HTTP response received'
        Report "Using the installed Pilot backend with Python replay. $timing."
        $python = Join-Path $repo '.local/qnn-probe-venv/Scripts/python.exe'
        if (!(Test-Path -LiteralPath $python -PathType Leaf)) {
            $python = (Get-Command python -CommandType Application | Select-Object -First 1).Source
        }
        $study = Join-Path $PSScriptRoot '../../tools/streaming-frontend/bench_long_mel_http.py'
        & $python -B -u $study --server $settings['VOXT_PROBE_SERVER'] --assets $pilot --ops $settings['GGML_HEXAGON_LIBHTP_DIR'] --eval $settings['VOXT_LONG_EVAL'] --logs $result |
            ForEach-Object $forward | Out-File -Encoding UTF8 -LiteralPath $log
        $benchExit = $LASTEXITCODE
    }
    if ($benchExit -ne 0) {
        Get-Content -Tail 6 -Encoding UTF8 -LiteralPath $log | ForEach-Object { Write-Host "[voxt] $_" }
        if (!(Test-Path -LiteralPath (Join-Path $result 'runs.jsonl'))) { throw "Long replay failed (exit $benchExit). See $result" }
    }
    $rows = @(Get-Content -Encoding UTF8 -LiteralPath (Join-Path $result 'runs.jsonl') | ForEach-Object { $_ | ConvertFrom-Json })
    if ($rows.Count -ne 4) { throw "Incomplete long replay: $($rows.Count)/4" }
    foreach ($arm in 'dual','full-only') {
        $group = @($rows | Where-Object { $_.Arm -eq $arm })
        if ($group.Count -ne 2) { throw "Missing paired runs for $arm" }
        # With two observations the midpoint is the median.
        $work = ($group | Measure-Object -Property RequestMS -Average).Average
        $tail = ($group | Measure-Object -Property StopToFinalMS -Average).Average
        Report ("{0}: median cumulative {1:F1} ms | median STOP -> FINAL {2:F1} ms" -f $arm,$work,$tail)
    }
    $sameText = @($rows | Where-Object { ![string]::Equals($_.FinalText,$rows[0].FinalText,[StringComparison]::Ordinal) }).Count -eq 0
    Report "Final text identical across all four runs: $sameText | $timing. Text and endpoints: $result"
    if ($benchExit -ne 0 -or !$sameText) { throw "Long replay failed acceptance (exit $benchExit). See $result" }
} catch {
    Report "Long replay INCOMPLETE: $($_.Exception.Message)"
    throw
} finally {
    $notes | Set-Content -Encoding UTF8 -LiteralPath $report
    foreach ($name in $saved.Keys) { [Environment]::SetEnvironmentVariable($name,$saved[$name],'Process') }
    if ($temp) { Remove-Item -LiteralPath $temp -Force -Recurse }
}
