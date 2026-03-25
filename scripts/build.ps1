$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$RustManifest = Join-Path $RepoRoot "rust-core\Cargo.toml"
$RustTargetDir = Join-Path $RepoRoot "rust-core\target\debug"
$RustDefFile = Join-Path $RepoRoot "rust-core\gorustterm_core.def"
$RustImportLib = Join-Path $RustTargetDir "libgorustterm_core.dll.a"
$OutputDir = Join-Path $RepoRoot "build\debug"
$GoCacheDir = Join-Path $RepoRoot ".gocache"
$ToolchainBin = Join-Path $RepoRoot "tools\llvm-mingw\bin"

if (-not (Test-Path $ToolchainBin)) {
    throw "Expected C toolchain at $ToolchainBin"
}

$env:PATH = "$ToolchainBin;$env:PATH"
$env:CC = "gcc.exe"
$env:CXX = "g++.exe"
$env:CGO_ENABLED = "1"

New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null
New-Item -ItemType Directory -Force -Path $GoCacheDir | Out-Null

cargo build --manifest-path $RustManifest

& (Join-Path $ToolchainBin "dlltool.exe") -d $RustDefFile -D "gorustterm_core.dll" -l $RustImportLib
if ($LASTEXITCODE -ne 0) {
    throw "dlltool failed generating GNU import library"
}

$env:GOCACHE = $GoCacheDir
go build -buildvcs=false -o (Join-Path $OutputDir "gorustterm.exe") .\cmd\gorustterm

Copy-Item (Join-Path $RustTargetDir "gorustterm_core.dll") (Join-Path $OutputDir "gorustterm_core.dll") -Force
Copy-Item $RustImportLib (Join-Path $OutputDir "libgorustterm_core.dll.a") -Force
if (Test-Path (Join-Path $RustTargetDir "gorustterm_core.pdb")) {
    Copy-Item (Join-Path $RustTargetDir "gorustterm_core.pdb") (Join-Path $OutputDir "gorustterm_core.pdb") -Force
}

Write-Host "Built GoRustTerm to $OutputDir"
Write-Host "Using C toolchain from $ToolchainBin"
