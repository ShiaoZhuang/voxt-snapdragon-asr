[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$BuildDirectory,
    [Parameter(Mandatory)][string]$LogDirectory
)
$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent (Split-Path -Parent $BuildDirectory)
$pilot = Join-Path $repo '.local/voxt-user-test/voxt-snapdragon-user-test-1-4'
$result = (New-Item -ItemType Directory -Force -Path (Join-Path $LogDirectory 'short-preview')).FullName
$report = Join-Path $LogDirectory 'workflow_summary.txt'
$notes = [Collections.Generic.List[string]]::new()
function Report([string]$Message) {
    $notes.Add($Message)
    Write-Host "[voxt] $Message"
}
function Median($Values) {
    $v = @($Values | Sort-Object)
    $mid = [int][math]::Floor($v.Count / 2)
    if ($v.Count % 2) { return $v[$mid] }
    return ($v[$mid - 1] + $v[$mid]) / 2
}

$temp = $null
$saved = @{}
try {
    # Use the previous full run to distinguish savings on the final call from extra preview work.
    $previous = Get-ChildItem -Directory -LiteralPath (Split-Path -Parent $LogDirectory) | Sort-Object Name -Descending |
        ForEach-Object {
            $file = Join-Path $_.FullName 'streaming-cache/steps.jsonl'
            if (Test-Path -LiteralPath $file -PathType Leaf) {
                $summaryFile = Join-Path $_.FullName 'streaming-cache/summary.json'
                if ((Test-Path -LiteralPath $summaryFile) -and (Get-Content -Raw -Encoding UTF8 -LiteralPath $summaryFile | ConvertFrom-Json).passed) { $file }
            }
        } | Select-Object -First 1
    if ($previous) {
        $steps = @(Get-Content -Encoding UTF8 -LiteralPath $previous | ForEach-Object { $_ | ConvertFrom-Json })
        Report "Previous streaming profile (read only): $previous"
        foreach ($g in ($steps | Where-Object { $_.mode -in 'basic','enhanced' } | Group-Object run)) {
            $final = @($g.Group | Where-Object { $_.final })
            if ($final.Count -ne 1) { continue }
            $ms = ($g.Group | Where-Object { !$_.final } | Measure-Object -Property request_ms -Sum).Sum
            $mel = ($g.Group | Measure-Object -Property incremental_mel_us -Sum).Sum / 1000
            $f = $final[0]
            Report ('{0}: previews {1:N0} ms | last HTTP {2:N0} ms | last cached positions {3} | last encoder {4:N0} ms, other prefill {5:N0} ms, generation {6:N0} ms | incremental Mel stage (all steps) {7:N0} ms' -f $g.Name,$ms,$f.request_ms,$f.prompt_cached_positions,($f.audio_encoder_us/1000),$f.prefill_other_ms,$f.slot_generation_ms,$mel)
        }
    }
    & (Join-Path $pilot 'open_voxt_user_test.ps1') -VerifyOnly
    $cfg = Get-Content -Raw -Encoding UTF8 -LiteralPath (Join-Path $pilot 'pilot.json') | ConvertFrom-Json
    $temp = (New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ('voxt-short-' + [guid]::NewGuid().ToString('N')))).FullName
    Expand-Archive -LiteralPath (Join-Path $PSScriptRoot '../../tools/streaming-frontend/short-preview/benchmark-win-arm64.zip') -DestinationPath $temp
    $envs = @{}
    foreach ($item in $cfg.Environment.PSObject.Properties) { $envs[$item.Name] = [string]$item.Value }
    foreach ($name in $cfg.RemoveEnvironment) { $envs[$name] = $null }
    $envs['VOXT_SHORT_DIR'] = $temp
    $envs['VOXT_SHORT_RESULTS'] = $result
    $envs['VOXT_LOCAL_MODEL_DIR'] = $cfg.Environment.VOXT_SNAPDRAGON_MODELS
    $envs['VOXT_PROBE_SERVER'] = $cfg.Environment.VOXTNEW_OMNI_RUNTIME
    $envs['PATH'] = (Join-Path $pilot 'backend') + [IO.Path]::PathSeparator + $env:PATH
    foreach ($name in $envs.Keys) {
        $saved[$name] = [Environment]::GetEnvironmentVariable($name,'Process')
        [Environment]::SetEnvironmentVariable($name,$envs[$name],'Process')
    }

    Report 'Starting short-utterance replay: Basic/Enhanced x first preview 2.0/0.8 s, 6 phrases, 2 paired rounds.'
    $log = Join-Path $result 'bench.log'
    & (Join-Path $temp 'short-bench.exe') '-test.run=^TestShortPreviewQualityAndLatency$' '-test.v' '-test.timeout=8m' | Out-File -Encoding utf8 -LiteralPath $log
    if ($LASTEXITCODE -ne 0) {
        Get-Content -Encoding UTF8 -Tail 8 -LiteralPath $log | ForEach-Object { Write-Host "[voxt] $_" }
        throw "Short replay failed (exit $LASTEXITCODE). See $log"
    }
    $rows = @(Get-Content -Encoding UTF8 -LiteralPath (Join-Path $result 'timings.jsonl') | ForEach-Object { $_ | ConvertFrom-Json })
    if ($rows.Count -ne 48) { throw "Incomplete short-utterance replay: $($rows.Count)/48 observations" }
    $table = foreach ($cache in 'basic','enhanced') {
        foreach ($early in 0,1) {
            $group = @($rows | Where-Object { $_.cache -eq $cache -and $_.early -eq $early })
            if ($group.Count -ne 12) { throw "Missing observations for $cache / early=$early" }
            $tail = @($group.tail_ms | Sort-Object)
            $exact = @($group | Where-Object { $_.matches_oneshot }).Count
            $row = [pscustomobject]@{
                Cache=$cache; FirstBoundarySec=@(2.0,0.8)[$early]; N=$group.Count
                StopToFinalP50ms=(Median $tail); StopToFinalP95ms=$tail[[int][math]::Ceiling(0.95*$tail.Count)-1]
                FirstTextP50ms=(Median $group.first_ms); ExactVsWhole=$exact
            }
            Report ('{0} / first {1}s: STOP -> FINAL p50 {2} ms, p95 {3} ms | first text p50 {4} ms | exact vs whole {5}/{6}' -f $cache,$row.FirstBoundarySec,$row.StopToFinalP50ms,$row.StopToFinalP95ms,$row.FirstTextP50ms,$exact,$group.Count)
            $row
        }
    }
    $table | Export-Csv -NoTypeInformation -Encoding UTF8 -LiteralPath (Join-Path $result 'summary.csv')
    Report "Stop is simulated recording Finish; final is the desktop ASR event. Raw observations: $result"
} catch {
    Report "Short replay INCOMPLETE: $($_.Exception.Message)"
    throw
} finally {
    $notes | Set-Content -Encoding UTF8 -LiteralPath $report
    foreach ($name in $saved.Keys) { [Environment]::SetEnvironmentVariable($name,$saved[$name],'Process') }
    if ($temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
