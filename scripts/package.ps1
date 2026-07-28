$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$BuildScript = Join-Path $PSScriptRoot "build.ps1"
$StageDir = Join-Path $RepoRoot "build\package\kerminal"
$ArchiveDir = Join-Path $RepoRoot "build\package"
$ArchivePath = Join-Path $ArchiveDir "kerminal-windows-amd64.zip"
$ChecksumPath = "$ArchivePath.sha256"
$ManifestPath = Join-Path $StageDir "package-manifest.json"
$Version = (Get-Content (Join-Path $RepoRoot "VERSION") -Raw).Trim()
$BuildOutput = Join-Path $RepoRoot "build\release"

# Releases always ship an optimized, stripped build.
& $BuildScript -Release

# Stage from scratch. Reusing a populated stage directory both accumulates
# stale files and makes Copy-Item -Recurse nest directories inside themselves.
if (Test-Path $StageDir) {
    Remove-Item $StageDir -Recurse -Force
}
New-Item -ItemType Directory -Force -Path $StageDir | Out-Null

Copy-Item (Join-Path $BuildOutput "gorustterm.exe") (Join-Path $StageDir "kerminal.exe") -Force
Copy-Item (Join-Path $BuildOutput "gorustterm_core.dll") (Join-Path $StageDir "gorustterm_core.dll") -Force
# Debug symbols (.pdb) are deliberately not shipped; they stay in $BuildOutput
# for local crash-report symbolization. The staged-tree check below enforces it.
Copy-Item (Join-Path $RepoRoot "LICENSE") (Join-Path $StageDir "LICENSE") -Force
Copy-Item (Join-Path $RepoRoot "README.md") (Join-Path $StageDir "README.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\setup-and-usage.md") (Join-Path $StageDir "setup-and-usage.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\user-manual.md") (Join-Path $StageDir "user-manual.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\troubleshooting.md") (Join-Path $StageDir "troubleshooting.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\signing-plan.md") (Join-Path $StageDir "signing-plan.md") -Force
Copy-Item (Join-Path $RepoRoot "RELEASE_NOTES.md") (Join-Path $StageDir "RELEASE_NOTES.md") -Force
Copy-Item (Join-Path $RepoRoot "VERSION") (Join-Path $StageDir "VERSION") -Force
Copy-Item (Join-Path $RepoRoot "website") (Join-Path $StageDir "website") -Recurse -Force
New-Item -ItemType Directory -Force -Path (Join-Path $StageDir "docs") | Out-Null
Copy-Item (Join-Path $RepoRoot "docs\user-manual.md") (Join-Path $StageDir "docs\user-manual.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\troubleshooting.md") (Join-Path $StageDir "docs\troubleshooting.md") -Force

# Verify the packaged binary (not the debug build) actually starts and emits a
# well-formed runtime report. This runs the staged kerminal.exe against the DLL
# beside it, then inspects the runtime-check.json it writes.
$StagedExe = Join-Path $StageDir "kerminal.exe"
$StagedReport = Join-Path $StageDir "build\debug\runtime-check.json"
$StagedUserData = Join-Path $StageDir "user-data"
if (Test-Path $StagedReport) {
    Remove-Item $StagedReport -Force
}

Push-Location $StageDir
$previousUserDataDir = $env:KERMINAL_USER_DATA_DIR
try {
    $env:KERMINAL_USER_DATA_DIR = $StagedUserData
    $packagedOutput = & $StagedExe 2>&1 | Out-String
    $packagedExit = $LASTEXITCODE
}
finally {
    if ($null -ne $previousUserDataDir) {
        $env:KERMINAL_USER_DATA_DIR = $previousUserDataDir
    } else {
        Remove-Item Env:KERMINAL_USER_DATA_DIR -ErrorAction SilentlyContinue
    }
    Pop-Location
}

if ($packagedExit -ne 0) {
    throw "packaged kerminal.exe exited with code $packagedExit`n$packagedOutput"
}
if (-not (Test-Path $StagedReport)) {
    throw "packaged kerminal.exe did not write a runtime report at $StagedReport`n$packagedOutput"
}

$packagedReport = Get-Content $StagedReport -Raw | ConvertFrom-Json
if ($packagedReport.rust_core_version -lt 1) {
    throw "packaged runtime report has unexpected rust core version: $($packagedReport.rust_core_version)"
}
if ($null -eq $packagedReport.PSObject.Properties['runtime_available']) {
    throw "packaged runtime report is missing the runtime_available field"
}
if ([string]::IsNullOrWhiteSpace($packagedReport.verification)) {
    throw "packaged runtime report is missing a verification note"
}
if ($packagedReport.version -ne $Version) {
    throw "packaged runtime report version $($packagedReport.version) did not match VERSION $Version"
}
Write-Host "Verified packaged binary: rust_core_version=$($packagedReport.rust_core_version), runtime_available=$($packagedReport.runtime_available)"
Write-Host "Packaged verification note: $($packagedReport.verification)"

# Remove the runtime artifacts the verification run wrote so they don't ship in the archive.
$StagedBuildDir = Join-Path $StageDir "build"
if (Test-Path $StagedBuildDir) {
    Remove-Item $StagedBuildDir -Recurse -Force
}
if (Test-Path $StagedUserData) {
    Remove-Item $StagedUserData -Recurse -Force
}

# Enforce release hygiene rather than relying on the copy list staying correct.
$StagedPdbs = @(Get-ChildItem -Path $StageDir -Recurse -Filter *.pdb -ErrorAction SilentlyContinue)
if ($StagedPdbs.Count -gt 0) {
    throw "release archive must not contain debug symbols, found: $($StagedPdbs.Name -join ', ')"
}
if (-not (Test-Path (Join-Path $StageDir "LICENSE"))) {
    throw "release archive is missing LICENSE"
}
Write-Host "Verified release hygiene: no debug symbols staged, LICENSE present"

$gitCommit = "unknown"
try {
    $gitCommit = (git rev-parse HEAD).Trim()
}
catch {
    $gitCommit = "unknown"
}

$manifest = [ordered]@{
    name = "kerminal"
    version = $Version
    platform = "windows-amd64"
    distribution = "unsigned-zip"
    build_profile = "release"
    git_commit = $gitCommit
    built_at = (Get-Date).ToUniversalTime().ToString("o")
    entrypoint = "kerminal.exe"
    files = @(
        "kerminal.exe",
        "gorustterm_core.dll",
        "LICENSE",
        "README.md",
        "user-manual.md",
        "setup-and-usage.md",
        "troubleshooting.md",
        "signing-plan.md",
        "RELEASE_NOTES.md",
        "VERSION",
        "docs/user-manual.md",
        "docs/troubleshooting.md",
        "website/index.html",
        "website/styles.css"
    )
    verification = [ordered]@{
        rust_core_version = $packagedReport.rust_core_version
        runtime_available = $packagedReport.runtime_available
        note = $packagedReport.verification
    }
}
$manifest | ConvertTo-Json -Depth 5 | Set-Content -Path $ManifestPath -Encoding UTF8

if (Test-Path $ArchivePath) {
    Remove-Item $ArchivePath -Force
}
if (Test-Path $ChecksumPath) {
    Remove-Item $ChecksumPath -Force
}
Compress-Archive -Path (Join-Path $StageDir "*") -DestinationPath $ArchivePath
$hash = (Get-FileHash $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
Set-Content -Path $ChecksumPath -Value "$hash  kerminal-windows-amd64.zip" -Encoding ASCII
Write-Host "Created package: $ArchivePath"
Write-Host "Created checksum: $ChecksumPath"
