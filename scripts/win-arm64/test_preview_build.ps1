# Compare the installed native build against the sources of this pilot.
[CmdletBinding()]
param([Parameter(Mandatory)][string]$BuildDirectory)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '../..')).Path
$product = Join-Path $BuildDirectory 'hexagon'
$manifest = Join-Path $product 'verify_native_manifest.json'
if (!(Test-Path -LiteralPath $manifest -PathType Leaf)) { return $false }
try {
    $native = Get-Content -Raw -LiteralPath $manifest | ConvertFrom-Json
    if ($native.commit -notmatch '^[0-9a-f]{40}$' -or $native.build -notmatch '(?:^| )-DGGML_HEXAGON=ON(?: |$)') { return $false }
    $locked = Get-Content -Raw -LiteralPath (Join-Path $root 'sources.lock.json') | ConvertFrom-Json
    if ($native.llama_cpp -ne $locked.llama_cpp.commit) { return $false }
    & git -C $root cat-file -e "$($native.commit)^{commit}" 2>$null
    if ($LASTEXITCODE -ne 0) { return $false }
    & git -C $root diff --quiet $native.commit HEAD -- native ':(exclude)native/windows-helper' patches/llama-voxt.patch scripts/win-arm64/build_native.ps1 sources.lock.json
    if ($LASTEXITCODE -ne 0) { return $false }
    foreach ($name in 'qwen3_asr_server.exe','OpenCL.dll') {
        $path = Join-Path $product "bin/$name"
        if ((Get-FileHash -LiteralPath $path).Hash -ne $native.files.$name) { return $false }
    }
    return $true
} catch { return $false }
