$ErrorActionPreference = "Stop"

$RepoRoot = Split-Path -Parent $PSScriptRoot
$BuildScript = Join-Path $PSScriptRoot "build.ps1"
$OutputDir = Join-Path $RepoRoot "build\debug"
$UserDataDir = Join-Path $OutputDir "user-data"
$ExePath = Join-Path $OutputDir "gorustterm.exe"
$SessionPath = Join-Path $UserDataDir "sessions.json"
$FramePath = Join-Path $OutputDir "last-frame.ansi"
$RuntimeReportPath = Join-Path $OutputDir "runtime-check.json"

& $BuildScript

if (-not (Test-Path $ExePath)) {
    throw "Expected built executable at $ExePath"
}

$runOutput = $null
$runSucceeded = $false
$previousUserDataDir = $env:KERMINAL_USER_DATA_DIR
for ($attempt = 1; $attempt -le 5; $attempt++) {
    try {
        $env:KERMINAL_USER_DATA_DIR = $UserDataDir
        $runOutput = & $ExePath 2>&1 | Out-String
        if ($LASTEXITCODE -eq 0) {
            $runSucceeded = $true
            break
        }
    }
    finally {
        if ($null -ne $previousUserDataDir) {
            $env:KERMINAL_USER_DATA_DIR = $previousUserDataDir
        } else {
            Remove-Item Env:KERMINAL_USER_DATA_DIR -ErrorAction SilentlyContinue
        }
    }
    Start-Sleep -Milliseconds (250 * $attempt)
}
if (-not $runSucceeded) {
    throw "gorustterm.exe exited with code $LASTEXITCODE`n$runOutput"
}

if ($runOutput -notmatch 'GoRustTerm scaffold initialized') {
    throw "startup output missing expected scaffold banner`n$runOutput"
}

if ($runOutput -notmatch 'sessions=1') {
    throw "startup output missing expected persisted session count`n$runOutput"
}

if (-not (Test-Path $SessionPath)) {
    throw "expected session store at $SessionPath"
}

if (Test-Path $FramePath) {
    throw "privacy default should not write diagnostic frame at $FramePath"
}

if (-not (Test-Path $RuntimeReportPath)) {
    throw "expected runtime report at $RuntimeReportPath"
}

$raw = Get-Content $SessionPath -Raw
$sessions = $raw | ConvertFrom-Json
if ($null -eq $sessions) {
    throw "session store did not deserialize"
}

if ($sessions -isnot [System.Array]) {
    $sessions = @($sessions)
}

$localSessions = @($sessions | Where-Object { $_.Name -eq 'Local Shell' })
if ($localSessions.Count -ne 1) {
    throw "expected exactly one Local Shell session, found $($localSessions.Count)"
}

$runtimeReport = Get-Content $RuntimeReportPath -Raw | ConvertFrom-Json
$expectedVersion = (Get-Content (Join-Path $RepoRoot "VERSION") -Raw).Trim()
if ($runtimeReport.version -ne $expectedVersion) {
    throw "unexpected runtime report version: $($runtimeReport.version)"
}
if ($runtimeReport.rust_core_version -lt 1) {
    throw "unexpected rust core version in runtime report: $($runtimeReport.rust_core_version)"
}

Write-Host "Smoke test passed"
Write-Host $runOutput.Trim()
Write-Host "Validated session store: $SessionPath"
Write-Host "Validated diagnostic frame is disabled by default: $FramePath"
Write-Host "Validated runtime report: $RuntimeReportPath"
