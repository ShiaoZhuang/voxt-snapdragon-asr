# Installed alongside the frozen application and backend. No fetch or compile.
[CmdletBinding()]
param([switch]$VerifyOnly, [switch]$PreviewReuse)
$ErrorActionPreference = 'Stop'
$config = Get-Content -Raw -Encoding UTF8 -LiteralPath (Join-Path $PSScriptRoot 'pilot.json') | ConvertFrom-Json
$exe = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot 'desktop/Voxt.exe'))
foreach ($name in 'desktop/Voxt.exe','desktop/voxtnew-helper.exe','desktop/mygo-sqlite3.dll',
    'backend/qwen3_asr_server.exe','backend/OpenCL.dll','models/target.gguf','models/mmproj.gguf','models/draft-4.gguf',
    'ops/libggml-htp-v73.so','ops/libggml-htp.cat') {
    if (!$config.Files.$name) { throw "Incomplete pilot manifest: $name" }
}
foreach ($pair in $config.Files.PSObject.Properties) {
    $file = Join-Path $PSScriptRoot $pair.Name
    if ((Get-FileHash -LiteralPath $file).Hash -ne $pair.Value) { throw "User-test file hash mismatch: $file" }
}
if (!(Test-Path -LiteralPath $config.Environment.VOXT_SNAPDRAGON_MODELS -PathType Container)) { throw 'The verified model directory is missing.' }
if ($VerifyOnly) { return }
$logDir = (New-Item -ItemType Directory -Force -Path (Join-Path $PSScriptRoot 'logs')).FullName
function Get-PilotRun([Diagnostics.Process]$App, [string]$Directory) {
    $record = Join-Path $Directory "process-$($App.Id)-$($App.StartTime.ToUniversalTime().Ticks).txt"
    if (Test-Path -LiteralPath $record -PathType Leaf) {
        $id = [IO.File]::ReadAllText($record).Trim()
        if ($id -match '^[0-9a-f]{32}$') { return $id }
    }
}

function Get-StartupStage([string]$Path) {
    if (!$Path) { return 'No startup stage was recorded.' }
    if (!(Test-Path -LiteralPath $Path -PathType Leaf)) { return "No startup log yet: $Path" }
    $lastStage = 'No startup stage marker'
    foreach ($line in (Get-Content -Encoding UTF8 -LiteralPath $Path -ErrorAction SilentlyContinue)) {
        if ($line -match '\bstartup stage=([\w.-]+)') { $lastStage = "Last startup stage: $($Matches[1])" }
        elseif ($line -match 'Voxt desktop started, pid' -and $lastStage -eq 'No startup stage marker') { $lastStage = 'Desktop process started' }
    }
    return "$lastStage. Log: $Path"
}

function Get-QuitInstructions([int]$AppId) {
    return "Finish any active recording, then choose Quit Voxt in its notification-area tray menu. If the tray is missing or unresponsive and recording has ended, use Task Manager > Details > Voxt.exe (PID $AppId) > End task. Then rerun this launcher."
}

$session = (Get-Process -Id $PID).SessionId
$running = @(Get-Process -Name Voxt -ErrorAction SilentlyContinue | Where-Object { $_.SessionId -eq $session })
$existing = $null
foreach ($candidate in $running) {
    $path = $candidate.Path
    if (!$path) { continue }
    if ([IO.Path]::GetFullPath($path) -eq $exe) {
        $existing = $candidate
    } elseif ($path -match '[/\\]\.local[/\\]voxt-user-test[/\\]voxt-snapdragon-user-test-[^/\\]+[/\\]desktop[/\\]Voxt\.exe$') {
        $oldLogs = Join-Path (Split-Path -Parent (Split-Path -Parent $path)) 'logs'
        $oldRun = Get-PilotRun $candidate $oldLogs
        $oldStartup = if ($oldRun) { Join-Path $oldLogs "$oldRun.startup.log" }
        throw "Another Voxt pilot is running (PID $($candidate.Id), $path). $(Get-StartupStage $oldStartup) $(Get-QuitInstructions $candidate.Id)"
    }
}

# The original verifier drains both workflow pipes to EOF. GUI descendants must never
# inherit either pipe. The GUI opens its own startup log and stays in this user's session.
if (!('VoxtPilotProcess' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.ComponentModel;
using System.Runtime.InteropServices;
using System.Text;

public static class VoxtPilotProcess {
    [StructLayout(LayoutKind.Sequential)]
    private struct StartupInfo {
        public int size;
        public IntPtr reserved, desktop, title;
        public int x, y, width, height, xChars, yChars, fill, flags;
        public short show, reservedSize;
        public IntPtr reservedPtr, input, output, error;
    }
    [StructLayout(LayoutKind.Sequential)]
    private struct ProcInfo {
        public IntPtr process, thread;
        public int processId, threadId;
    }
    [DllImport("kernel32.dll", CharSet=CharSet.Unicode, SetLastError=true, ExactSpelling=true)]
    private static extern bool CreateProcessW(string application, StringBuilder commandLine,
        IntPtr processAttributes, IntPtr threadAttributes, bool inheritHandles,
        uint flags, IntPtr environment, string directory, ref StartupInfo startup, out ProcInfo info);
    [DllImport("kernel32.dll", ExactSpelling=true)]
    private static extern bool CloseHandle(IntPtr handle);

    [DllImport("user32.dll", CharSet=CharSet.Unicode, ExactSpelling=true)]
    private static extern IntPtr FindWindowExW(IntPtr parent, IntPtr after, string cls, string title);
    [DllImport("user32.dll")]
    private static extern uint GetWindowThreadProcessId(IntPtr hwnd, out int pid);
    [DllImport("user32.dll")]
    private static extern bool IsWindowVisible(IntPtr hwnd);
    [DllImport("user32.dll")]
    private static extern bool IsWindowEnabled(IntPtr hwnd);
    [DllImport("user32.dll")]
    private static extern bool IsIconic(IntPtr hwnd);
    [DllImport("user32.dll", ExactSpelling=true)]
    private static extern int GetWindowLongW(IntPtr hwnd, int index);
    [DllImport("user32.dll")]
    private static extern IntPtr MonitorFromWindow(IntPtr hwnd, uint flags);
    [StructLayout(LayoutKind.Sequential)]
    private struct Rect { public int left, top, right, bottom; }
    [DllImport("user32.dll")]
    private static extern bool GetClientRect(IntPtr hwnd, out Rect rect);
    [DllImport("dwmapi.dll")]
    private static extern int DwmGetWindowAttribute(IntPtr hwnd, uint attribute, out int value, int size);
    [DllImport("user32.dll", ExactSpelling=true)]
    private static extern IntPtr SendMessageTimeoutW(IntPtr hwnd, uint message, IntPtr wp, IntPtr lp,
        uint flags, uint milliseconds, out IntPtr result);

    public static string MainWindowState(int pid) {
        const int GWL_EXSTYLE = -20, WS_EX_NOACTIVATE = 0x08000000, WS_EX_TOOLWINDOW = 0x80;
        const uint DWMWA_CLOAKED = 14, WM_NULL = 0, SMTO_ABORTIFHUNG = 2, SMTO_ERRORONEXIT = 32;
        var hwnd = IntPtr.Zero;
        while ((hwnd = FindWindowExW(IntPtr.Zero, hwnd, "MyGoWindow", "Voxt")) != IntPtr.Zero) {
            int owner, cloaked;
            GetWindowThreadProcessId(hwnd, out owner);
            if (owner != pid) continue;
            if (!IsWindowVisible(hwnd)) return "hidden";
            if (IsIconic(hwnd)) return "minimized";
            if (DwmGetWindowAttribute(hwnd, DWMWA_CLOAKED, out cloaked, sizeof(int)) != 0) return "visibility unknown";
            if (cloaked != 0) return "cloaked";
            Rect rect;
            if (!GetClientRect(hwnd, out rect) || rect.right <= rect.left || rect.bottom <= rect.top) return "empty";
            if (MonitorFromWindow(hwnd, 0) == IntPtr.Zero) return "off screen";
            if (!IsWindowEnabled(hwnd) || (GetWindowLongW(hwnd, GWL_EXSTYLE) & (WS_EX_NOACTIVATE | WS_EX_TOOLWINDOW)) != 0) {
                return "not activatable";
            }
            IntPtr response;
            if (SendMessageTimeoutW(hwnd, WM_NULL, IntPtr.Zero, IntPtr.Zero, SMTO_ABORTIFHUNG | SMTO_ERRORONEXIT,
                    250, out response) == IntPtr.Zero) return "not responding";
            return "ready";
        }
        return "not found";
    }

    public static int Start(string exe, string directory) {
        var startup = new StartupInfo();
        startup.size = Marshal.SizeOf(typeof(StartupInfo));
        ProcInfo child;
        const uint DETACHED_PROCESS = 0x8;
        var commandLine = new StringBuilder("\"" + exe + "\"");
        if (!CreateProcessW(exe, commandLine, IntPtr.Zero, IntPtr.Zero, false, DETACHED_PROCESS,
                IntPtr.Zero, directory, ref startup, out child)) {
            throw new Win32Exception(Marshal.GetLastWin32Error());
        }
        CloseHandle(child.thread);
        CloseHandle(child.process);
        return child.processId;
    }
}
'@
}

if ($existing) {
    if ($PreviewReuse) {
        throw "To start a new session with encoder and Target KV reuse, first close the running pilot. $(Get-QuitInstructions $existing.Id)"
    }
    $app = $existing
    $run = Get-PilotRun $app $logDir
    if (!$run) {
        throw "Voxt is already running (PID $($app.Id)) without a launch record. $(Get-QuitInstructions $app.Id)"
    }
    Write-Host "[voxt] Voxt is already running (PID $($app.Id))."
} else {
    foreach ($key in $config.RemoveEnvironment) { [Environment]::SetEnvironmentVariable($key, $null, 'Process') }
    foreach ($pair in $config.Environment.PSObject.Properties) {
        [Environment]::SetEnvironmentVariable($pair.Name, [string]$pair.Value, 'Process')
    }
    if ($PreviewReuse) {
        $env:VOXT_EXPERIMENTAL_ENCODER_CACHE = '1'
        $env:VOXT_EXPERIMENTAL_TARGET_KV = '1'
        Write-Host '[voxt] Live preview: reusing eligible encoder windows and Target KV for this launch.'
    }
    $env:VOXTNEW_OMNI_RUNTIME = Join-Path $PSScriptRoot 'backend/qwen3_asr_server.exe'
    $env:VOXTNEW_HELPER = Join-Path $PSScriptRoot 'desktop/voxtnew-helper.exe'
    $run = [guid]::NewGuid().ToString('N')
    $env:VOXT_WINDOWS_HOTKEY_STATUS = Join-Path $logDir "$run.hotkey.json"
    $env:VOXT_WINDOWS_STARTUP_LOG = Join-Path $logDir "$run.startup.log"

    $appId = [VoxtPilotProcess]::Start($exe, (Split-Path -Parent $exe))
    $app = Get-Process -Id $appId -ErrorAction SilentlyContinue
    if (!$app -or $app.HasExited) { throw "Voxt exited at startup. $(Get-StartupStage $env:VOXT_WINDOWS_STARTUP_LOG)" }
    $record = Join-Path $logDir "process-$appId-$($app.StartTime.ToUniversalTime().Ticks).txt"
    [IO.File]::WriteAllText($record, $run)
    Write-Host "[voxt] Voxt launched (PID $appId). Startup log: $env:VOXT_WINDOWS_STARTUP_LOG"
}

$statusFile = Join-Path $logDir "$run.hotkey.json"
$startupLog = Join-Path $logDir "$run.startup.log"
$deadline = [Diagnostics.Stopwatch]::StartNew()
$window = 'not found'
$hotkey = 'no confirmation'
while ($deadline.Elapsed.TotalSeconds -lt 30) {
    if ($app.HasExited) { throw "Voxt exited (code $($app.ExitCode)). $(Get-StartupStage $startupLog)" }
    $window = [VoxtPilotProcess]::MainWindowState($app.Id)
    $hotkey = 'no confirmation'
    if (Test-Path -LiteralPath $statusFile -PathType Leaf) {
        try { $state = Get-Content -Raw -Encoding UTF8 -LiteralPath $statusFile | ConvertFrom-Json }
        catch { $state = $null }
        if ($state -and $state.installed -is [bool]) {
            if (!$state.installed) {
                throw "Voxt PID $($app.Id), main window $window. Caps Lock registration failed: $($state.error). Check Voxt Settings. $(Get-StartupStage $startupLog)"
            }
            if ($state.binding -cne 'Caps Lock') {
                throw "Voxt PID $($app.Id), main window $window. Transcribe is bound to $($state.binding). Select Caps Lock in Voxt Settings, then rerun this launcher. $(Get-StartupStage $startupLog)"
            }
            $hotkey = 'Caps Lock registered'
            if ($window -eq 'ready') {
                Write-Host "[voxt] Voxt main window visible and responding. Caps Lock ready (PID $($app.Id)). Helper status: $statusFile"
                return
            }
        }
    }
    Start-Sleep -Milliseconds 250
}
$action = if ($window -in 'hidden','minimized','cloaked','off screen') {
    'Choose Open Voxt in its tray menu, then rerun this launcher.'
} elseif ($window -eq 'ready') {
    'Complete the welcome screen if shown. Check the transcribe shortcut in Voxt Settings, then rerun this launcher.'
} else {
    Get-QuitInstructions $app.Id
}
throw "Voxt PID $($app.Id) after 30 seconds: main window $window, hotkey $hotkey. $(Get-StartupStage $startupLog) $action"
