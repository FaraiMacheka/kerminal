# Provisions the workspace-local LLVM-MinGW C toolchain that the build, test,
# smoke-test, and package scripts expect at tools\llvm-mingw\bin.
#
# tools\ is gitignored, so a fresh checkout (CI, or a new clone) has no
# toolchain and every script fails its preflight check. This downloads and
# extracts a pinned release.
#
# Idempotent: if a usable toolchain is already present it does nothing, so
# developers who set one up by hand are unaffected. Pass -Force to replace it.

param(
    [switch]$Force
)

$ErrorActionPreference = "Stop"

# Pinned for reproducible builds. Bump deliberately, not automatically.
$ToolchainVersion = "20260616"
$ToolchainArchive = "llvm-mingw-$ToolchainVersion-ucrt-x86_64"
$ToolchainUrl = "https://github.com/mstorsjo/llvm-mingw/releases/download/$ToolchainVersion/$ToolchainArchive.zip"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$ToolsDir = Join-Path $RepoRoot "tools"
$ToolchainDir = Join-Path $ToolsDir "llvm-mingw"
$ToolchainBin = Join-Path $ToolchainDir "bin"

$RequiredTools = @("gcc.exe", "g++.exe", "dlltool.exe", "windres.exe")

function Test-Toolchain {
    param([string]$BinDir)
    if (-not (Test-Path $BinDir)) {
        return $false
    }
    foreach ($tool in $RequiredTools) {
        if (-not (Test-Path (Join-Path $BinDir $tool))) {
            return $false
        }
    }
    return $true
}

if ((Test-Toolchain $ToolchainBin) -and (-not $Force)) {
    Write-Host "C toolchain already present at $ToolchainBin"
    exit 0
}

if ($Force -and (Test-Path $ToolchainDir)) {
    Remove-Item $ToolchainDir -Recurse -Force
}

New-Item -ItemType Directory -Force -Path $ToolsDir | Out-Null
$TempZip = Join-Path ([System.IO.Path]::GetTempPath()) "$ToolchainArchive.zip"
$TempExtract = Join-Path ([System.IO.Path]::GetTempPath()) "llvm-mingw-extract-$ToolchainVersion"

try {
    Write-Host "Downloading $ToolchainUrl"
    $previousProgress = $ProgressPreference
    # Progress rendering makes Invoke-WebRequest dramatically slower on CI.
    $ProgressPreference = "SilentlyContinue"
    try {
        Invoke-WebRequest -Uri $ToolchainUrl -OutFile $TempZip -UseBasicParsing
    }
    finally {
        $ProgressPreference = $previousProgress
    }

    if (Test-Path $TempExtract) {
        Remove-Item $TempExtract -Recurse -Force
    }
    Write-Host "Extracting toolchain"
    Expand-Archive -Path $TempZip -DestinationPath $TempExtract -Force

    # The archive contains a single versioned top-level directory; normalize it
    # to tools\llvm-mingw so the other scripts have a stable path.
    $Extracted = Join-Path $TempExtract $ToolchainArchive
    if (-not (Test-Path $Extracted)) {
        $candidate = Get-ChildItem -Path $TempExtract -Directory | Select-Object -First 1
        if ($null -eq $candidate) {
            throw "extracted archive contained no directory at $TempExtract"
        }
        $Extracted = $candidate.FullName
    }

    if (Test-Path $ToolchainDir) {
        Remove-Item $ToolchainDir -Recurse -Force
    }
    Move-Item -Path $Extracted -Destination $ToolchainDir

    if (-not (Test-Toolchain $ToolchainBin)) {
        throw "toolchain installed to $ToolchainDir but is missing one of: $($RequiredTools -join ', ')"
    }

    Write-Host "Installed llvm-mingw $ToolchainVersion to $ToolchainDir"
}
finally {
    Remove-Item $TempZip -ErrorAction SilentlyContinue
    Remove-Item $TempExtract -Recurse -Force -ErrorAction SilentlyContinue
}
