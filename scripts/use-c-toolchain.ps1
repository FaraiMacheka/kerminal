$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$ToolchainBin = Join-Path $RepoRoot "tools\llvm-mingw\bin"

if (-not (Test-Path $ToolchainBin)) {
    throw "Expected C toolchain at $ToolchainBin"
}

$env:PATH = "$ToolchainBin;$env:PATH"
$env:CC = "gcc.exe"
$env:CXX = "g++.exe"

Write-Host "Exposed C toolchain from $ToolchainBin"
Write-Host "CC=$env:CC"
Write-Host "CXX=$env:CXX"
