$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$BuildScript = Join-Path $PSScriptRoot "build.ps1"
$StageDir = Join-Path $RepoRoot "build\package\kerminal"
$ArchiveDir = Join-Path $RepoRoot "build\package"
$ArchivePath = Join-Path $ArchiveDir "kerminal-windows-amd64.zip"

& $BuildScript

New-Item -ItemType Directory -Force -Path $StageDir | Out-Null
Copy-Item (Join-Path $RepoRoot "build\debug\gorustterm.exe") (Join-Path $StageDir "kerminal.exe") -Force
Copy-Item (Join-Path $RepoRoot "build\debug\gorustterm_core.dll") (Join-Path $StageDir "gorustterm_core.dll") -Force
if (Test-Path (Join-Path $RepoRoot "build\debug\gorustterm_core.pdb")) {
    Copy-Item (Join-Path $RepoRoot "build\debug\gorustterm_core.pdb") (Join-Path $StageDir "gorustterm_core.pdb") -Force
}
Copy-Item (Join-Path $RepoRoot "README.md") (Join-Path $StageDir "README.md") -Force
Copy-Item (Join-Path $RepoRoot "PROJECT_CHECKLIST.md") (Join-Path $StageDir "PROJECT_CHECKLIST.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\setup-and-usage.md") (Join-Path $StageDir "setup-and-usage.md") -Force
Copy-Item (Join-Path $RepoRoot "docs\troubleshooting.md") (Join-Path $StageDir "troubleshooting.md") -Force

# Verify the packaged binary (not the debug build) actually starts and emits a
# well-formed runtime report. This runs the staged kerminal.exe against the DLL
# beside it, then inspects the runtime-check.json it writes.
$StagedExe = Join-Path $StageDir "kerminal.exe"
$StagedReport = Join-Path $StageDir "build\debug\runtime-check.json"
if (Test-Path $StagedReport) {
    Remove-Item $StagedReport -Force
}

Push-Location $StageDir
try {
    $packagedOutput = & $StagedExe 2>&1 | Out-String
    $packagedExit = $LASTEXITCODE
}
finally {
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
Write-Host "Verified packaged binary: rust_core_version=$($packagedReport.rust_core_version), runtime_available=$($packagedReport.runtime_available)"
Write-Host "Packaged verification note: $($packagedReport.verification)"

# Remove the runtime artifacts the verification run wrote so they don't ship in the archive.
$StagedBuildDir = Join-Path $StageDir "build"
if (Test-Path $StagedBuildDir) {
    Remove-Item $StagedBuildDir -Recurse -Force
}

if (Test-Path $ArchivePath) {
    Remove-Item $ArchivePath -Force
}
Compress-Archive -Path (Join-Path $StageDir "*") -DestinationPath $ArchivePath
Write-Host "Created package: $ArchivePath"
