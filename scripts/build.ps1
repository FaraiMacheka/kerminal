# Builds the Rust core and cgo-linked Go binary.
#
# Debug is the default so the development loop and scripts\test.ps1 stay fast.
# Release builds are optimized and stripped, and are what scripts\package.ps1
# ships; run this manually with -Release only when you want to inspect the
# shipped artifact locally.
param(
    [switch]$Release
)

$ErrorActionPreference = "Stop"

$Profile = if ($Release) { "release" } else { "debug" }

$RepoRoot = Split-Path -Parent $PSScriptRoot
$RustManifest = Join-Path $RepoRoot "rust-core\Cargo.toml"
$RustTargetDir = Join-Path $RepoRoot "rust-core\target\$Profile"
$RustDefFile = Join-Path $RepoRoot "rust-core\gorustterm_core.def"
$RustImportLib = Join-Path $RustTargetDir "libgorustterm_core.dll.a"
$OutputDir = Join-Path $RepoRoot "build\$Profile"
$GoCacheDir = Join-Path $RepoRoot ".gocache"
$ToolchainBin = Join-Path $RepoRoot "tools\llvm-mingw\bin"
$VersionPath = Join-Path $RepoRoot "VERSION"
$VersionInfoRc = Join-Path $RepoRoot "cmd\gorustterm\versioninfo_windows.rc"
$VersionInfoSyso = Join-Path $RepoRoot "cmd\gorustterm\versioninfo_windows.syso"

if (-not (Test-Path $ToolchainBin)) {
    throw "Expected C toolchain at $ToolchainBin"
}
if (-not (Test-Path $VersionPath)) {
    throw "Expected version file at $VersionPath"
}

$AppVersion = (Get-Content $VersionPath -Raw).Trim()
$VersionParts = [regex]::Match($AppVersion, '^(\d+)\.(\d+)\.(\d+)(?:-.+)?$')
if (-not $VersionParts.Success) {
    throw "VERSION must start with major.minor.patch, got $AppVersion"
}
$FileVersion = "$($VersionParts.Groups[1].Value),$($VersionParts.Groups[2].Value),$($VersionParts.Groups[3].Value),1"
$DisplayFileVersion = "$($VersionParts.Groups[1].Value).$($VersionParts.Groups[2].Value).$($VersionParts.Groups[3].Value).1"

$previousPath = $env:PATH
$previousCC = $env:CC
$previousCXX = $env:CXX
$previousCGOEnabled = $env:CGO_ENABLED
$previousGoCache = $env:GOCACHE

try {
    $env:PATH = "$ToolchainBin;$env:PATH"
    $env:CC = "gcc.exe"
    $env:CXX = "g++.exe"
    $env:CGO_ENABLED = "1"
    $env:GOCACHE = $GoCacheDir

    New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
    New-Item -ItemType Directory -Force -Path $GoCacheDir | Out-Null

    if ($Release) {
        cargo build --manifest-path $RustManifest --release
    } else {
        cargo build --manifest-path $RustManifest
    }
    if ($LASTEXITCODE -ne 0) {
        throw "cargo build failed for the $Profile profile"
    }

    $versionInfo = @"
1 VERSIONINFO
FILEVERSION $FileVersion
PRODUCTVERSION $FileVersion
FILEOS 0x40004
FILETYPE 0x1
{
  BLOCK "StringFileInfo"
  {
    BLOCK "040904b0"
    {
      VALUE "CompanyName", "kerminal"
      VALUE "FileDescription", "kerminal terminal"
      VALUE "FileVersion", "$DisplayFileVersion"
      VALUE "InternalName", "kerminal"
      VALUE "OriginalFilename", "kerminal.exe"
      VALUE "ProductName", "kerminal"
      VALUE "ProductVersion", "$AppVersion"
    }
  }
  BLOCK "VarFileInfo"
  {
    VALUE "Translation", 0x409, 1200
  }
}
"@
    Set-Content -Path $VersionInfoRc -Value $versionInfo -Encoding ASCII
    & (Join-Path $ToolchainBin "windres.exe") $VersionInfoRc -O coff -o $VersionInfoSyso
    if ($LASTEXITCODE -ne 0) {
        throw "windres failed generating Windows version resource"
    }

    & (Join-Path $ToolchainBin "dlltool.exe") -d $RustDefFile -D "gorustterm_core.dll" -l $RustImportLib
    if ($LASTEXITCODE -ne 0) {
        throw "dlltool failed generating GNU import library"
    }

    # Release strips the symbol table and DWARF data from the Go binary.
    $LdFlags = "-X gorustterm/internal/app.appVersion=$AppVersion"
    if ($Release) {
        $LdFlags = "-s -w $LdFlags"
    }
    go build -buildvcs=false -ldflags $LdFlags -o (Join-Path $OutputDir "gorustterm.exe") .\cmd\gorustterm
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed for the $Profile profile"
    }

    Copy-Item (Join-Path $RustTargetDir "gorustterm_core.dll") (Join-Path $OutputDir "gorustterm_core.dll") -Force
    Copy-Item $RustImportLib (Join-Path $OutputDir "libgorustterm_core.dll.a") -Force
    # The PDB stays a local build artifact for symbolizing crash reports.
    # scripts\package.ps1 must never copy it into a release archive.
    if (Test-Path (Join-Path $RustTargetDir "gorustterm_core.pdb")) {
        Copy-Item (Join-Path $RustTargetDir "gorustterm_core.pdb") (Join-Path $OutputDir "gorustterm_core.pdb") -Force
    }

    Write-Host "Built GoRustTerm ($Profile) to $OutputDir"
    Write-Host "Using C toolchain from $ToolchainBin"
}
finally {
    Remove-Item $VersionInfoRc -ErrorAction SilentlyContinue
    Remove-Item $VersionInfoSyso -ErrorAction SilentlyContinue

    $env:PATH = $previousPath

    if ($null -ne $previousCC) {
        $env:CC = $previousCC
    } else {
        Remove-Item Env:CC -ErrorAction SilentlyContinue
    }

    if ($null -ne $previousCXX) {
        $env:CXX = $previousCXX
    } else {
        Remove-Item Env:CXX -ErrorAction SilentlyContinue
    }

    if ($null -ne $previousCGOEnabled) {
        $env:CGO_ENABLED = $previousCGOEnabled
    } else {
        Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
    }

    if ($null -ne $previousGoCache) {
        $env:GOCACHE = $previousGoCache
    } else {
        Remove-Item Env:GOCACHE -ErrorAction SilentlyContinue
    }
}
