$ErrorActionPreference='Stop'
$r=Get-Content -Raw "$PSScriptRoot/desktop_pilot.json" | ConvertFrom-Json
$url="https://github.com/ShiaoZhuang/voxt-snapdragon-asr/releases/download/$($r.tag)/$($r.asset)"
$base=New-Item -ItemType Directory -Path (Join-Path $env:RUNNER_TEMP 'voxt-ui-test')
$zip=Join-Path $base 'desktop.zip'
$testAsset = Join-Path $PSScriptRoot 'ci_asset.json'
if (Test-Path $testAsset) {
    $r=Get-Content -Raw $testAsset | ConvertFrom-Json
    curl.exe -fLsS --max-time 90 -H "Authorization: Bearer $env:GH_TOKEN" -H "Accept: application/octet-stream" -o $zip $r.url
    if ($LASTEXITCODE) {throw 'Candidate download failed'}
} else {
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $zip
}
if ((Get-FileHash $zip).Hash -ne $r.sha256) {throw 'ZIP digest mismatch'}
Expand-Archive -LiteralPath $zip -DestinationPath $base
$env:VOXT_WINDOWS_STARTUP_LOG=Join-Path $base 'startup.log'
$env:VOXT_WINDOWS_HOTKEY_STATUS=Join-Path $base 'keys.json'
$env:VOXTNEW_HELPER=Join-Path $base 'voxtnew-helper.exe'
$env:VOXT_SNAPDRAGON_MODELS=Join-Path $base 'models'
$env:VOXTNEW_OMNI_RUNTIME=Join-Path $base 'qwen3_asr_server.exe'
New-Item -ItemType Directory -Path $env:VOXT_SNAPDRAGON_MODELS | Out-Null
$app=Start-Process (Join-Path $base 'Voxt.exe') -PassThru -WorkingDirectory $base
try {
    for ($i=0;$i -lt 40;$i++) {
        $app.Refresh()
        if ($app.HasExited) {throw "App exited $($app.ExitCode)"}
        if ($app.MainWindowHandle -and (Test-Path $env:VOXT_WINDOWS_HOTKEY_STATUS)) {
            $s=Get-Content $env:VOXT_WINDOWS_HOTKEY_STATUS -Raw | ConvertFrom-Json
            if ($s.installed -and $s.binding -eq 'Caps Lock') {
                Write-Host "PASS: PID $($app.Id), window $($app.MainWindowHandle), title '$($app.MainWindowTitle)', Caps Lock registered"
                return
            }
        }
        Start-Sleep -Seconds 1
    }
    throw "Incomplete startup: window $($app.MainWindowHandle), title '$($app.MainWindowTitle)'"
} finally {
    foreach ($p in $env:VOXT_WINDOWS_STARTUP_LOG,$env:VOXT_WINDOWS_HOTKEY_STATUS) {if (Test-Path $p) {Get-Content $p}}
    if (!$app.HasExited) {$app.Kill()}
}
