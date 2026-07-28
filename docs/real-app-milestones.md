# Real App Milestones

This roadmap tracks the work needed to turn `kerminal` from a Windows-first
prototype into a user-ready terminal app. The existing implementation already
proves the Go/Rust runtime path, live sessions, SSH launch, tabs, search,
packaging, and diagnostics. These milestones focus on hardening, user trust,
installation, and day-to-day usability.

## Delivery Rule

Each milestone should end with:

- code merged behind the normal build path
- tests or smoke checks that prove the milestone still works
- user-facing docs updated when behavior changes
- known gaps recorded explicitly instead of hidden in comments

## Milestone A: Product Definition

Goal: decide what the first real release is, and what it is not.

Tasks:

- [x] Choose the first public target: console-hosted app or GUI terminal.
- [x] Define the first supported platform as Windows only, unless cross-platform is required now.
- [x] Define the first release label, for example `alpha.1`.
- [x] Write the supported feature list for `alpha.1`.
- [x] Write the explicit non-goals for `alpha.1`.
- [x] Decide whether the app name is `kerminal` or `GoRustTerm` in user-facing surfaces.

Exit criteria:

- README, setup docs, and release notes use the same product name.
- The first release scope is clear enough that unsupported requests can be deferred.

Scope document: `docs/alpha-1-scope.md`

## Milestone B: User Data and Configuration

Goal: stop treating `build\debug` as the user's home.

Tasks:

- [x] Move config, saved sessions, app state, and reports into a user data directory such as `%APPDATA%\Kerminal`.
- [x] Keep developer/debug output under `build\debug`.
- [x] Add config versioning.
- [x] Add migration behavior for existing `build\debug\config.json` and `sessions.json` where practical.
- [x] Add import/export commands for saved sessions.
- [x] Ensure crash reports avoid recording terminal output by default.

Exit criteria:

- A packaged app can run from any folder without writing user state beside the executable.
- Existing development workflows still work.

Implementation notes:

- Default user data path: `%APPDATA%\Kerminal` on Windows.
- Test/CI override: `KERMINAL_USER_DATA_DIR`.
- Developer output remains under `build\debug` for rendered frames and runtime verification reports.
- Legacy `build\debug\config.json` and `build\debug\sessions.json` are copied into user data when the new files do not already exist.

## Milestone C: Terminal Reliability

Goal: make local and SSH terminal sessions dependable under real workloads.

Tasks:

- [x] Build a PTY integration test suite for common terminal programs.
- [x] Verify local shells: PowerShell, `cmd`, and any configured shell path.
- [x] Verify SSH sessions through the same terminal path.
- [x] Test resize storms, long scrollback, Unicode text, ANSI colors, and process exit states.
- [x] Fix lifecycle edge cases around startup, disconnect, reconnect, and shutdown.
- [x] Add regression cases for bugs found during manual testing.

Exit criteria:

- `vim`, `git`, `ssh`, full-screen TUIs, and long-running commands are usable without corrupting the terminal state.
- Failures produce actionable diagnostics instead of silent hangs or crashes.

Implementation notes:

- Added Windows+cgo reliability tests for command exit status, long output, ANSI styling, resize storms, and local shell input/output.
- ConPTY remains the preferred backend.
- When ConPTY creates a process that immediately dies without output, the Rust core falls back to a pipe-backed session so local shell and command sessions remain usable.
- The fallback is less capable than ConPTY for full-screen TUIs; deeper TUI compatibility remains part of future hardening.

## Milestone D: Session Management

Goal: make saved sessions practical for daily use.

Tasks:

- [x] Add edit and delete flows for saved sessions.
- [x] Support host, user, port, identity file, and extra SSH arguments.
- [x] Add session validation before launch.
- [x] Make PuTTY import visible and recoverable when entries are incomplete.
- [x] Add reconnect behavior that preserves enough context for the user to understand what happened.
- [x] Document session file location and import/export behavior.

Exit criteria:

- A user can create, save, edit, delete, import, and launch SSH sessions without editing JSON by hand.

Implementation notes:

- `--save-session` creates or edits sessions by name.
- `--delete-session` removes saved sessions, except the required `Local Shell`.
- `--list-sessions` shows saved sessions.
- `--validate-sessions` validates saved sessions and SSH launch arguments.
- PuTTY import reports skipped incomplete entries instead of silently ignoring them.

## Milestone E: Installer and Release Pipeline

Goal: make the app easy to install, verify, and update.

Tasks:

- [x] Decide initial distribution format: signed ZIP, installer, or both.
- [x] Add Windows version metadata to the executable.
- [x] Add code signing plan, even if the first internal alpha is unsigned.
- [x] Produce release artifacts from CI.
- [x] Verify the packaged artifact, not just the debug build.
- [x] Add release notes and known issues to every release.
- [x] Add uninstall behavior if using an installer.

Exit criteria:

- A non-developer can download, install or unzip, launch, and remove the app.
- Release artifacts are reproducible from the repository.

Implementation notes:

- Initial distribution format: unsigned Windows amd64 ZIP.
- No installer is used for `alpha.1`, so uninstall is removing the extracted folder and optional `%APPDATA%\Kerminal` user data.
- `VERSION` is the source of the package version.
- `scripts\build.ps1` generates Windows executable version metadata with `windres`.
- `scripts\package.ps1` verifies the staged binary and emits `kerminal-windows-amd64.zip` plus `kerminal-windows-amd64.zip.sha256`.
- Release notes live in `RELEASE_NOTES.md`; the signing plan lives in `docs\signing-plan.md`.

## Milestone F: Security and Privacy

Goal: avoid leaking sensitive terminal and SSH data.

Tasks:

- [x] Review logs, runtime reports, and crash reports for hostnames, usernames, commands, and terminal output.
- [x] Add redaction where diagnostics need context.
- [x] Keep private key paths and SSH arguments out of reports unless the user opts in.
- [x] Document how clipboard, selection, and paste behave.
- [x] Add a clear bug-report bundle command or instructions that explain what is included.

Exit criteria:

- Users can share diagnostics without accidentally sharing terminal contents or credentials.

Implementation notes:

- Crash reports redact SSH targets, usernames, emails, key paths, import/export paths, and extra SSH arguments.
- Successful startup no longer writes `last-frame.ansi` by default because it can contain terminal output.
- Set `KERMINAL_WRITE_DIAGNOSTIC_FRAMES=1` to opt into local diagnostic frame capture.
- `--bug-report-bundle --path <zip>` creates a privacy-safe ZIP with runtime metadata and redacted reports, excluding config, sessions, terminal frames, clipboard contents, and private keys.

## Milestone G: Real User Documentation

Goal: document the app for users, not only contributors.

Tasks:

- [x] Add install instructions for packaged releases.
- [x] Add first-run instructions.
- [x] Add local shell and SSH quick-start examples.
- [x] Add saved session documentation.
- [x] Add troubleshooting for Windows OpenSSH, missing DLLs, blocked executables, and runtime startup failures.
- [x] Add screenshots or terminal captures for the release page once the UI is stable.

Exit criteria:

- A new user can install, launch, connect to SSH, and find troubleshooting help without reading implementation docs.

Implementation notes:

- Main user manual: `docs/user-manual.md`.
- Static website/release page: `website/index.html`.
- The packaged ZIP includes `user-manual.md` and the static `website/` directory.
- Website download links target the local package artifact for repo/package previews.

## Milestone H: GUI Decision Point

Goal: decide whether the real product needs a GUI now or after a hardened console release.

Tasks:

- [ ] Compare the current console-hosted app against the target GUI terminal spec.
- [ ] Choose a GUI toolkit and rendering approach if GUI is in scope.
- [ ] Freeze the Go/Rust boundary for cell snapshots, cursor state, styles, and dirty regions.
- [ ] Prototype one GUI window with a local shell before adding more UI.
- [ ] Re-scope installer, accessibility, and testing work after the GUI choice.

Exit criteria:

- The project has one official product direction for the next release cycle.

## Suggested Execution Order

1. Milestone A: Product Definition
2. Milestone B: User Data and Configuration
3. Milestone C: Terminal Reliability
4. Milestone D: Session Management
5. Milestone E: Installer and Release Pipeline
6. Milestone F: Security and Privacy
7. Milestone G: Real User Documentation
8. Milestone H: GUI Decision Point

Milestone H can move earlier if the first real release must be a GUI app. If the
goal is to ship a credible alpha sooner, keep the first release console-hosted
and harden it before starting the GUI work.
