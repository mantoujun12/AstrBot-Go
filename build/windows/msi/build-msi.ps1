# Builds one per-machine MSI for AstrBot Go with the WiX Toolset 3.14 candle/light
# pair (the version Tauri 2.11 pins). Identity comes from build/windows/info.json,
# build/config.yml and package.json; the UpgradeCode lives in main.wxs.
#
# Usage:
#   powershell -NoProfile -ExecutionPolicy Bypass -File build/windows/msi/build-msi.ps1 `
#     -Arch amd64 -BinPath bin/astrbot-go.exe -OutDir bin [-WixDir <dir containing candle.exe>]
#
# Without -WixDir the pinned toolset is downloaded once into the fixed,
# gitignored build/windows/msi/.wix314 directory.

param(
    [Parameter(Mandatory)][ValidateSet("amd64", "arm64")][string]$Arch,
    [Parameter(Mandatory)][string]$BinPath,
    [Parameter(Mandatory)][string]$OutDir,
    [string]$WixDir
)

$ErrorActionPreference = "Stop"

$wixUrl = "https://github.com/wixtoolset/wix3/releases/download/wix3141rtm/wix314-binaries.zip"
$wixSha256 = "6ac824e1642d6f7277d0ed7ea09411a508f6116ba6fae0aa5f2c7daa2ff43d31"
# Keep the pinned toolset in one fixed, gitignored cache directory so repeated
# builds reuse the verified download instead of depending on TEMP.
$wixCacheDir = Join-Path $PSScriptRoot ".wix314"

function Test-WixToolset {
    param([Parameter(Mandatory)][string]$Path)
    foreach ($name in @("candle.exe", "light.exe", "WixUIExtension.dll")) {
        if (-not (Test-Path -LiteralPath (Join-Path $Path $name) -PathType Leaf)) {
            return $false
        }
    }
    return $true
}

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..\..")).Path
$info = Get-Content -Raw (Join-Path $PSScriptRoot "..\info.json") | ConvertFrom-Json
$strings = $info.info.'0409'
$version = $info.fixed.file_version
if ($version -notmatch '^\d+\.\d+\.\d+$') {
    throw "MSI ProductVersion must be numeric x.y.z, got '$version'."
}
$bundleId = [regex]::Match((Get-Content -Raw (Join-Path $repoRoot "build\config.yml")), 'productIdentifier:\s*"([^"]+)"').Groups[1].Value
if (-not $bundleId) { throw "productIdentifier not found in build/config.yml." }
$homepage = (Get-Content -Raw (Join-Path $repoRoot "package.json") | ConvertFrom-Json).homepage

if (-not $WixDir) {
    $WixDir = Join-Path $wixCacheDir "binaries"
    $cachePath = [System.IO.Path]::GetFullPath($wixCacheDir).ToLowerInvariant()
    $pathHasher = [System.Security.Cryptography.SHA256]::Create()
    try {
        $cacheHash = [System.BitConverter]::ToString($pathHasher.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($cachePath))).Replace("-", "")
    }
    finally {
        $pathHasher.Dispose()
    }
    $cacheMutex = [System.Threading.Mutex]::new($false, "Global\AstrBotGo-WiX314-$cacheHash")
    $cacheLocked = $false
    try {
        try {
            $cacheLocked = $cacheMutex.WaitOne([System.TimeSpan]::FromMinutes(10))
        }
        catch [System.Threading.AbandonedMutexException] {
            $cacheLocked = $true
        }
        if (-not $cacheLocked) {
            throw "Timed out waiting for the WiX cache."
        }
        if (-not (Test-WixToolset $WixDir)) {
            New-Item -ItemType Directory -Force -Path $wixCacheDir | Out-Null
            $zip = Join-Path $wixCacheDir "wix314-binaries.zip"
            Invoke-WebRequest -Uri $wixUrl -OutFile $zip
            $stream = [System.IO.File]::OpenRead($zip)
            $sha256 = [System.Security.Cryptography.SHA256]::Create()
            try {
                $actual = [System.BitConverter]::ToString($sha256.ComputeHash($stream)).Replace("-", "")
            }
            finally {
                $sha256.Dispose()
                $stream.Dispose()
            }
            if ($actual -ne $wixSha256) {
                Remove-Item $zip -Force -ErrorAction SilentlyContinue
                throw "WiX archive SHA256 mismatch: got $actual."
            }
            $stagedWixDir = Join-Path $wixCacheDir ("staging-" + [System.Guid]::NewGuid().ToString("N"))
            try {
                Add-Type -AssemblyName System.IO.Compression.FileSystem
                [System.IO.Compression.ZipFile]::ExtractToDirectory($zip, $stagedWixDir)
                if (-not (Test-WixToolset $stagedWixDir)) {
                    throw "WiX archive is missing required tools."
                }
                if (Test-Path $WixDir) {
                    Remove-Item $WixDir -Recurse -Force
                }
                Move-Item -LiteralPath $stagedWixDir -Destination $WixDir
            }
            finally {
                Remove-Item $stagedWixDir -Recurse -Force -ErrorAction SilentlyContinue
            }
        }
    }
    finally {
        if ($cacheLocked) {
            $cacheMutex.ReleaseMutex()
        }
        $cacheMutex.Dispose()
    }
}
if (-not (Test-WixToolset $WixDir)) { throw "WiX toolset is incomplete: $WixDir" }
$candle = Join-Path $WixDir "candle.exe"
$light = Join-Path $WixDir "light.exe"

$binFull = (Resolve-Path $BinPath).Path
$iconFull = (Resolve-Path (Join-Path $PSScriptRoot "..\icon.ico")).Path
$outFull = (New-Item -ItemType Directory -Force -Path $OutDir).FullName
$msi = Join-Path $outFull "astrbot-go-$Arch.msi"

$work = Join-Path $env:TEMP "astrbot-msi-$Arch"
Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $work | Out-Null

# WixUI_InstallDir requires a license RTF. Convert the repository LICENSE text
# to ASCII RTF, escaping non-ASCII characters as \uN? sequences.
$licenseText = Get-Content -Raw -Encoding UTF8 (Join-Path $repoRoot "LICENSE")
$rtf = New-Object System.Text.StringBuilder
foreach ($ch in $licenseText.ToCharArray()) {
    switch ($ch) {
        '\' { [void]$rtf.Append('\\') }
        '{' { [void]$rtf.Append('\{') }
        '}' { [void]$rtf.Append('\}') }
        "`r" { }
        "`n" { [void]$rtf.Append('\par ') }
        default {
            if ([int]$ch -gt 127) { [void]$rtf.Append("\u$([int]$ch)?") }
            else { [void]$rtf.Append($ch) }
        }
    }
}
$licenseRtf = Join-Path $work "License.rtf"
Set-Content -Path $licenseRtf -Value ('{\rtf1\ansi\deff0{\fonttbl{\f0 Segoe UI;}}\f0\fs18 ' + $rtf.ToString() + '}') -Encoding ASCII

$wixArch = if ($Arch -eq "amd64") { "x64" } else { "arm64" }
$obj = Join-Path $work "main.wixobj"
$defines = @(
    "-dProductName=$($strings.ProductName)",
    "-dManufacturer=$($strings.CompanyName)",
    "-dVersion=$version",
    "-dBundleId=$bundleId",
    "-dHomepage=$homepage",
    "-dBinaryName=$(Split-Path -Leaf $binFull)",
    "-dBinPath=$binFull",
    "-dIconPath=$iconFull",
    "-dLicenseRtf=$licenseRtf"
)

& $candle -nologo -arch $wixArch -ext WixUIExtension @defines -out $obj (Join-Path $PSScriptRoot "main.wxs")
if ($LASTEXITCODE -ne 0) { throw "candle failed with exit code $LASTEXITCODE." }

& $light -nologo -ext WixUIExtension -cultures:en-US -pdbout (Join-Path $work "main.wixpdb") -out $msi $obj
if ($LASTEXITCODE -ne 0) { throw "light failed with exit code $LASTEXITCODE." }

Remove-Item $work -Recurse -Force
Write-Host "MSI created: $msi"
