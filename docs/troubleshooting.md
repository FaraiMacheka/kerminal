# Troubleshooting Runtime Bootstrap Failures

The terminal runtime lives in the Rust core and creates each session through the
Windows ConPTY API. When a session cannot be created, the app does not crash — it
degrades to a diagnostic-only startup and records *why* in
`build\debug\runtime-check.json`. This guide explains how to read that report and
what the common failures mean.

## Where to look first

Open `build\debug\runtime-check.json` after a run. Two fields matter most:

- `runtime_available`: `false` means startup could not create a live session.
- `verification`: a human-readable note. On a bootstrap failure it ends with a
  detail from the Rust core, for example:

  ```
  rust core returned nil session handle: CreateProcessW failed (os error 87)
  ```

The same line is printed to stdout on the default (non-`--live`) run. The
`<stage> failed (os error <N>)` suffix is produced by the core's
`gort_last_error_message` export (see `docs/ffi-contract.md`).

## How session creation works

The core tries to start a shell through ConPTY, retrying with short backoff delays
and falling back across candidate shells (`cmd.exe`, Windows PowerShell, and
`pwsh.exe` when present). It only reports a failure after every retry and candidate
has failed; the recorded detail is the **last** stage that failed.

The instrumented stages, in order, are:

| Stage | Win32 call | Meaning |
|-------|-----------|---------|
| `CreatePipe(stdin)` / `CreatePipe(stdout)` | `CreatePipe` | Could not allocate the ConPTY I/O pipes. |
| `CreatePseudoConsole` | `CreatePseudoConsole` | Could not create the pseudo console. The code is an `HRESULT`, not a plain error number. |
| `InitializeProcThreadAttributeList` / `UpdateProcThreadAttribute` | process-attribute setup | Could not attach the pseudo console to the child process. |
| `CreateProcessW` | `CreateProcessW` | The shell process itself could not be launched. |

## Common error codes

`os error <N>` is a Windows system error code (or, for `CreatePseudoConsole`, an
`HRESULT`).

- **87 — `ERROR_INVALID_PARAMETER` at `CreateProcessW`.** The most common failure in
  non-interactive contexts (CI runners, services, some remote/automation shells).
  ConPTY child creation needs a console-capable session; headless environments often
  cannot provide one. This is expected when running the default startup path under
  automation, and is why the smoke test treats a degraded startup as a pass rather
  than a hard failure. It is a problem only if you hit it in an interactive desktop
  session.
- **2 — `ERROR_FILE_NOT_FOUND` / 3 — `ERROR_PATH_NOT_FOUND` at `CreateProcessW`.** The
  shell executable could not be found. Confirm `cmd.exe` / PowerShell exist under
  `%SystemRoot%\System32` and that `COMSPEC` (if set) points at a real executable.
- **5 — `ERROR_ACCESS_DENIED`.** A policy, antivirus, or permission rule blocked the
  child process or pseudo console. Try an elevated or unrestricted session.
- **`CreatePseudoConsole` failing with an `HRESULT`** (large value such as
  `-2147024809` / `0x80070057`, or a "not supported" code): the host Windows build
  may predate ConPTY (Windows 10 1809 / Server 2019 is the minimum) or ConPTY is
  otherwise unavailable. Update Windows.

## What to try

1. Run from an **interactive desktop terminal session**, not a service, scheduled
   task, SSH-without-PTY, or CI step. The error 87 case usually disappears here.
2. Confirm you are on **Windows 10 1809 / Server 2019 or newer** so ConPTY exists.
3. Verify the shells exist: `%SystemRoot%\System32\cmd.exe` and
   `...\WindowsPowerShell\v1.0\powershell.exe`.
4. Check for antivirus / Group Policy restrictions on creating child processes.
5. Re-run and re-read `runtime-check.json` — the detail will tell you whether the
   stage moved (for example from `CreateProcessW` to `CreatePseudoConsole`).

## Reporting an issue

Include the full `verification` string from `runtime-check.json`, the
`rust_core_version`, your Windows version, and whether you launched from an
interactive session or an automated one.
