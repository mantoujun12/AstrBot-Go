# Builds (optional) and packages a portable Windows zip containing the main
# executable and a portable.txt marker. The marker tells the launcher to root
# its data directory at <exe_dir>/data/, so the zip really travels with its
# data. The WebView2 runtime is a system component, so no other files are
# needed.
#
# Usage:
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts/portable.ps1
#     [-Target <rust-triple>] [-SkipBuild] [-Version <string>]
#
# No third-party dependencies; built-in commands only.

param(
    [string]$Target,
    [switch]$SkipBuild,
    [string]$Version
)

$ErrorActionPreference = "Stop"

$repoRoot = Split-Path -Parent $PSScriptRoot

if (-not $Target) {
    # Auto-detect the host architecture.
    if ([System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -eq [System.Runtime.InteropServices.Architecture]::Arm64) {
        $Target = "aarch64-pc-windows-msvc"
    } else {
        $Target = "x86_64-pc-windows-msvc"
    }
}

switch ($Target) {
    "x86_64-pc-windows-msvc" { $arch = "x64"; $goarch = "amd64"; $peMachine = 0x8664 }
    "aarch64-pc-windows-msvc" { $arch = "arm64"; $goarch = "arm64"; $peMachine = 0xAA64 }
    default { throw "Unsupported target '$Target'. Expected x86_64-pc-windows-msvc or aarch64-pc-windows-msvc." }
}

# Wails writes every architecture to the same bin/ directory, so the
# executable is checked by its PE machine type below before packaging.
$binDir = Join-Path $repoRoot "bin"
$exePath = Join-Path $binDir "astrbot-go.exe"

if (-not $SkipBuild) {
    Push-Location $repoRoot
    try {
        # wails3 builds the frontend, regenerates bindings, and compiles the
        # production binary with the embedded frontend assets.
        wails3 task windows:build "ARCH=$goarch"
        if ($LASTEXITCODE -ne 0) {
            throw "wails3 task windows:build failed with exit code $LASTEXITCODE."
        }
    } finally {
        Pop-Location
    }
}

if (-not (Test-Path $exePath)) {
    throw "Executable not found: $exePath. Build the app first (omit -SkipBuild) or check the target."
}

$stream = [System.IO.File]::OpenRead($exePath)
try {
    $reader = New-Object System.IO.BinaryReader($stream)
    $stream.Seek(0x3C, [System.IO.SeekOrigin]::Begin) | Out-Null
    $peOffset = $reader.ReadInt32()
    $stream.Seek($peOffset + 4, [System.IO.SeekOrigin]::Begin) | Out-Null
    $machine = $reader.ReadUInt16()
} finally {
    $stream.Dispose()
}
if ($machine -ne $peMachine) {
    throw ("Executable {0} has PE machine 0x{1:X4}, expected {2} (0x{3:X4}). Rebuild without -SkipBuild." -f $exePath, $machine, $arch, $peMachine)
}

if (-not $Version) {
    $pkg = Get-Content (Join-Path $repoRoot "package.json") -Raw | ConvertFrom-Json
    $Version = $pkg.version
    if (-not $Version) {
        throw "Could not read 'version' from package.json. Pass -Version explicitly."
    }
}

$portableDir = Join-Path $binDir "portable"
$zipPath = Join-Path $portableDir "AstrBot-Go_${Version}_${arch}_portable.zip"

if (Test-Path $zipPath) { Remove-Item $zipPath -Force }
New-Item -ItemType Directory -Force -Path $portableDir | Out-Null

# Stage the payload so the zip contains the executable plus the portable.txt
# marker at its root; the marker switches the launcher into portable mode.
$stagingDir = Join-Path $portableDir "staging"
if (Test-Path $stagingDir) { Remove-Item $stagingDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $stagingDir | Out-Null
Copy-Item $exePath (Join-Path $stagingDir "astrbot-go.exe")
New-Item -ItemType File -Force -Path (Join-Path $stagingDir "portable.txt") | Out-Null

# Use the bundled bsdtar instead of Compress-Archive: older Compress-Archive
# versions write backslash entry separators, producing invalid zips.
tar -a -c -f $zipPath -C $stagingDir astrbot-go.exe portable.txt
if ($LASTEXITCODE -ne 0) {
    throw "tar failed with exit code $LASTEXITCODE."
}
Remove-Item $stagingDir -Recurse -Force

# Verify entry names use forward slashes.
$entries = tar -tf $zipPath
Write-Host "Zip entries:"
$entries | ForEach-Object { Write-Host "  $_" }
if ($entries -notcontains "astrbot-go.exe" -or $entries -notcontains "portable.txt") {
    throw "Zip content verification failed; expected entries 'astrbot-go.exe' and 'portable.txt'."
}

Write-Host "Portable zip created: $zipPath"
