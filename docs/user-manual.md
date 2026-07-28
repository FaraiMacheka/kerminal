# kerminal User Manual

This manual is for `kerminal 0.2.0-alpha.1`, a Windows-only alpha terminal for
local shells and OpenSSH-backed SSH sessions.

## What You Need

- Windows amd64
- OpenSSH on `PATH` for SSH sessions
- The `kerminal-windows-amd64.zip` release package

`kerminal alpha.1` is distributed as an unsigned portable ZIP. There is no
installer yet.

## Install

1. Download `kerminal-windows-amd64.zip`.
2. Right-click the ZIP, choose **Properties**, tick **Unblock**, then **OK**.
3. Extract it to a folder, for example `C:\Tools\kerminal`.
4. Run `kerminal.exe`.
5. Optional: add the extracted folder to your user `PATH`.

To uninstall, delete the extracted app folder. To remove saved sessions, config,
and reports too, delete `%APPDATA%\Kerminal`.

### Windows warns that it protected your PC

Expected. kerminal is not code signed, so Windows SmartScreen warns about it.

If you skipped the **Unblock** step above, or Windows still warns when you run
`kerminal.exe`, choose **More info** and then **Run anyway**.

Unblocking the ZIP *before* extracting is the better route, because Windows
otherwise marks every extracted file individually and you may be prompted more
than once.

Only do this for a copy you downloaded from the official releases page. Verify
the download against the published `kerminal-windows-amd64.zip.sha256` if you
want to confirm it arrived intact:

```powershell
Get-FileHash .\kerminal-windows-amd64.zip -Algorithm SHA256
```

Compare the printed hash with the contents of the `.sha256` file.

## First Run

Run:

```powershell
.\kerminal.exe
```

The first run creates user state in:

```text
%APPDATA%\Kerminal
```

The app writes a runtime verification report to:

```text
build\debug\runtime-check.json
```

The report contains structural startup data such as app version, Rust core
version, verification mode, theme/font metadata, session count, and snapshot
dimensions.

## Live Terminal

Run the launcher:

```powershell
.\kerminal.exe --live
```

Launch a local shell directly:

```powershell
.\kerminal.exe --live --local
```

Launch SSH directly:

```powershell
.\kerminal.exe --live --ssh example.com --user alice
```

Launch and save an SSH session:

```powershell
.\kerminal.exe --live --ssh example.com --user alice --port 22 --save --name "Prod SSH"
```

Launch a saved session:

```powershell
.\kerminal.exe --live --connect "Prod SSH"
```

## Live Shortcuts

- `Ctrl+T`: open a new tab using the active session definition
- `Ctrl+W`: close the active tab
- `Ctrl+Tab`: switch to the next tab
- `Ctrl+Shift+Tab`: switch to the previous tab
- `Ctrl+F`: search scrollback
- `F3`: next search match
- `Shift+F3`: previous search match
- `Shift+PgUp` / `Shift+PgDn`: page through scrollback
- `Shift+Drag`: select text and copy it to the clipboard
- right click: paste clipboard contents into the active session
- `Ctrl+C`: exit live mode
- disconnected SSH tab: `R` reconnects, `Q` closes the tab

## Manage Sessions

List saved sessions:

```powershell
.\kerminal.exe --list-sessions
```

Create or edit an SSH session:

```powershell
.\kerminal.exe --save-session --name "Prod SSH" --host example.com --user alice --port 22 --identity C:\keys\id_ed25519
```

Add extra OpenSSH arguments:

```powershell
.\kerminal.exe --save-session --name "Jump Host" --host internal.example.com --user alice --extra-args "-J bastion.example.com"
```

Delete a saved session:

```powershell
.\kerminal.exe --delete-session --name "Prod SSH"
```

Validate saved sessions:

```powershell
.\kerminal.exe --validate-sessions
```

`Local Shell` is required by the launcher and cannot be deleted.

## Import and Export Sessions

Export:

```powershell
.\kerminal.exe --export-sessions --path .\sessions-export.json
```

Import:

```powershell
.\kerminal.exe --import-sessions --path .\sessions-export.json
```

Import PuTTY sessions from the Windows registry:

```powershell
.\kerminal.exe --live --import-putty
```

Incomplete PuTTY entries are skipped with a visible message.

## Configuration

Config lives at:

```text
%APPDATA%\Kerminal\config.json
```

Supported keys:

- `version`
- `theme`: `ocean`, `amber`, or `forest`
- `scrollback`
- `font.face`
- `font.width`
- `font.height`
- `font.weight`
- `mouse.right_click_paste`
- `mouse.shift_select`
- `ssh.default_port`

## Privacy

Crash reports live under:

```text
%APPDATA%\Kerminal\reports
```

Reports redact SSH targets, usernames passed through sensitive flags, email
addresses, Windows paths, key paths, import/export paths, and extra SSH
arguments where possible.

Successful startup does not write `last-frame.ansi` by default because it can
contain terminal output. To opt into local frame capture:

```powershell
$env:KERMINAL_WRITE_DIAGNOSTIC_FRAMES = "1"
```

Create a privacy-safe bug-report bundle:

```powershell
.\kerminal.exe --bug-report-bundle --path .\kerminal-bug-report.zip
```

The bundle includes a manifest, `runtime-check.json` when present, and redacted
crash/error reports. It excludes terminal frames, config, sessions, clipboard
contents, and private keys.

## Troubleshooting

If live startup fails, open:

```text
build\debug\runtime-check.json
```

Check:

- `runtime_available`
- `verification`
- `used_command_probe`

Common issues:

- OpenSSH is missing from `PATH`.
- Windows blocks an unsigned executable from a downloaded ZIP.
- ConPTY startup fails and the runtime falls back to pipe mode.
- A saved SSH session has a missing host, invalid port, or bad identity path.

See `troubleshooting.md` for deeper runtime bootstrap details.

## Known Alpha Limits

- No GUI terminal window yet.
- Not code signed, so Windows SmartScreen warns on download and first run. See
  [Install](#install) for how to get past it.
- No signed installer yet.
- Pipe fallback is less capable than ConPTY for full-screen terminal apps.
- Cross-platform releases are not part of `alpha.1`.
- Some complex ANSI behavior may still need polish.
