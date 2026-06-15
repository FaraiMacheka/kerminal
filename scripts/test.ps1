$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$RustManifest = Join-Path $RepoRoot "rust-core\Cargo.toml"
$RustTargetDir = Join-Path $RepoRoot "rust-core\target\debug"
$ToolchainBin = Join-Path $RepoRoot "tools\llvm-mingw\bin"
$GoCacheDir = Join-Path $RepoRoot ".gocache"
$GoModCacheDir = Join-Path $GoCacheDir "mod"

if (-not (Test-Path $ToolchainBin)) {
    throw "Expected C toolchain at $ToolchainBin"
}

$previousPath = $env:PATH
$previousCC = $env:CC
$previousCXX = $env:CXX
$previousCGOEnabled = $env:CGO_ENABLED
$previousGoCache = $env:GOCACHE
$previousGoModCache = $env:GOMODCACHE
$previousGoTelemetry = $env:GOTELEMETRY

try {
    $env:PATH = "$ToolchainBin;$RustTargetDir;$env:PATH"
    $env:CC = "gcc.exe"
    $env:CXX = "g++.exe"
    $env:CGO_ENABLED = "1"
    $env:GOCACHE = $GoCacheDir
    $env:GOMODCACHE = $GoModCacheDir
    $env:GOTELEMETRY = "off"

    New-Item -ItemType Directory -Force -Path $GoCacheDir | Out-Null
    New-Item -ItemType Directory -Force -Path $GoModCacheDir | Out-Null

    cargo build --manifest-path $RustManifest
    go test ./...
}
finally {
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

    if ($null -ne $previousGoModCache) {
        $env:GOMODCACHE = $previousGoModCache
    } else {
        Remove-Item Env:GOMODCACHE -ErrorAction SilentlyContinue
    }

    if ($null -ne $previousGoTelemetry) {
        $env:GOTELEMETRY = $previousGoTelemetry
    } else {
        Remove-Item Env:GOTELEMETRY -ErrorAction SilentlyContinue
    }
}
