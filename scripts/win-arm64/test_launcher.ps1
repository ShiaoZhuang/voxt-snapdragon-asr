# Run after test_pilot_ui.ps1 on an interactive Windows ARM64 CI runner.
[CmdletBinding()]
param(
    [string]$LauncherPath = (Join-Path $PSScriptRoot 'open_voxt_user_test.ps1')
)
$ErrorActionPreference = 'Stop'
$base = Join-Path $env:RUNNER_TEMP 'voxt-ui-test'
$archive = Join-Path $base 'desktop.zip'
if (!(Test-Path -LiteralPath $archive -PathType Leaf)) { throw "Missing ZIP from test_pilot_ui.ps1: $archive" }
$fixture = (New-Item -ItemType Directory -Path (Join-Path $base ('launcher-' + [guid]::NewGuid().ToString('N')))).FullName
$desktop = Join-Path $fixture 'desktop'
Expand-Archive -LiteralPath $archive -DestinationPath $desktop
$launcher = Join-Path $fixture 'open_voxt_user_test.ps1'
Copy-Item -LiteralPath $LauncherPath -Destination $launcher
$appExe = [IO.Path]::GetFullPath((Join-Path $desktop 'Voxt.exe'))
$helperExe = [IO.Path]::GetFullPath((Join-Path $desktop 'voxtnew-helper.exe'))
$files = [ordered]@{}
foreach ($relative in 'desktop/Voxt.exe','desktop/voxtnew-helper.exe','desktop/mygo-sqlite3.dll') {
    $files[$relative] = (Get-FileHash -LiteralPath (Join-Path $fixture $relative)).Hash
}
# This is the GUI/shortcut startup test. It never records audio or runs model inference.
foreach ($dir in 'models','backend','ops') { $null = New-Item -ItemType Directory -Path (Join-Path $fixture $dir) }
foreach ($relative in 'models/target.gguf','models/mmproj.gguf','models/draft-4.gguf','backend/OpenCL.dll',
                      'backend/qwen3_asr_server.exe','ops/libggml-htp-v73.so','ops/libggml-htp.cat') {
    $file = Join-Path $fixture $relative
    [IO.File]::WriteAllText($file, 'CI placeholder for unused inference input')
    $files[$relative] = (Get-FileHash -LiteralPath $file).Hash
}
@{
    Files=$files
    Environment=@{VOXT_SNAPDRAGON_MODELS=(Join-Path $fixture 'models');VOXTNEW_DRAFT_BITS='4'}
    RemoveEnvironment=@()
} | ConvertTo-Json -Depth 4 | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $fixture 'pilot.json')

function Get-FixtureProcesses([string]$Dir) {
    $expected = @(foreach ($name in 'Voxt.exe','voxtnew-helper.exe') { [IO.Path]::GetFullPath((Join-Path $Dir $name)) })
    @(Get-Process -Name 'Voxt','voxtnew-helper' -ErrorAction SilentlyContinue | Where-Object { $_.Path -in $expected })
}

# The preceding test terminates its own desktop; allow its helper to release Caps Lock.
for ($i = 0; $i -lt 50 -and @(Get-FixtureProcesses $base).Count; $i++) { Start-Sleep -Milliseconds 100 }
foreach ($p in @(Get-FixtureProcesses $base)) { $p.Kill(); $null = $p.WaitForExit(3000) }

function Invoke-InstalledLauncher([switch]$Reuse) {
    # Exercise production Win32 CreateProcess, the window probe, and EOF on the older outer verifier's pipes.
    $si = [Diagnostics.ProcessStartInfo]::new((Get-Process -Id $PID).Path)
    $si.Arguments = '-NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "' + $launcher + '"'
    if ($Reuse) { $si.Arguments += " -PreviewReuse" }
    $si.WorkingDirectory = $fixture
    $si.UseShellExecute = $false
    $si.RedirectStandardOutput = $true
    $si.RedirectStandardError = $true
    $child = [Diagnostics.Process]::Start($si)
    try {
        $out = $child.StandardOutput.ReadToEndAsync()
        $err = $child.StandardError.ReadToEndAsync()
        if (!$child.WaitForExit(50000)) { $child.Kill(); throw 'Installed launcher did not exit within 50s.' }
        if (!$out.Wait(3000) -or !$err.Wait(3000)) { throw 'Desktop or helper retained a launcher output pipe.' }
        $output = $out.GetAwaiter().GetResult()
        Write-Host $output
        if ($Reuse -and $output -notmatch 'reusing eligible encoder windows and Target KV') { throw 'No reuse launch marker.' }
        $errors = $err.GetAwaiter().GetResult()
        if ($errors) { Write-Host $errors }
        if ($child.ExitCode -ne 0) { throw "Production launcher exit code $($child.ExitCode)." }
        if ($output -notmatch 'Voxt main window visible and responding\. Caps Lock ready \(PID (\d+)\)') {
            throw 'Production launcher did not confirm both window responsiveness and Caps Lock.'
        }
        return [int]$Matches[1]
    } finally { $child.Dispose() }
}

try {
    $appId = Invoke-InstalledLauncher -Reuse
    $app = Get-Process -Id $appId -ErrorAction Stop
    if ($app.Path -ne $appExe -or !$app.MainWindowHandle -or $app.MainWindowTitle -cne 'Voxt' -or !$app.Responding) {
        throw "Wrong or unresponsive desktop: PID $appId, HWND $($app.MainWindowHandle), title '$($app.MainWindowTitle)', exe '$($app.Path)'."
    }
    $logs = Join-Path $fixture 'logs'
    $record = Join-Path $logs "process-$appId-$($app.StartTime.ToUniversalTime().Ticks).txt"
    $run = [IO.File]::ReadAllText($record).Trim()
    if ($run -notmatch '^[0-9a-f]{32}$') { throw 'Invalid launch record.' }
    $state = Get-Content -Raw -Encoding UTF8 -LiteralPath (Join-Path $logs "$run.hotkey.json") | ConvertFrom-Json
    if ($state.installed -ne $true -or $state.binding -cne 'Caps Lock') { throw 'The live helper did not register Caps Lock.' }
    $helpers = @(Get-Process -Name 'voxtnew-helper' -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $helperExe })
    if (!$helpers.Count) { throw 'The helper from the supplied desktop ZIP is not running.' }
    if ((Invoke-InstalledLauncher) -ne $appId) { throw 'Reopening the installed launcher selected a different process.' }
    Write-Host "PASS | production launcher | visible responsive HWND $($app.MainWindowHandle), PID $appId | Caps Lock | same PID on re-open | both launcher pipes closed"
} finally {
    $logs = Join-Path $fixture 'logs'
    if (Test-Path -LiteralPath $logs) {
        foreach ($file in (Get-ChildItem -LiteralPath $logs -File | Where-Object Name -match '\.(startup\.log|hotkey\.json)$')) {
            Write-Host $file.Name
            Get-Content -LiteralPath $file.FullName -Tail 30 | Out-Host
        }
    }
    foreach ($p in @(Get-FixtureProcesses $desktop)) { if (!$p.HasExited) { $p.Kill(); $null = $p.WaitForExit(3000) } }
}
