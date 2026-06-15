# Project Checklist

## Milestone 0: Repository and Tooling

1. [x] Initialize Go module and desktop app entrypoint.
2. [x] Initialize Rust `cdylib` crate.
3. [x] Define a minimal Rust C ABI and public header.
4. [x] Add a Go bridge for the Rust core.
5. [x] Expose a workspace-local GNU toolchain for Windows cgo.
6. [x] Add a scripted build entrypoint.
7. [x] Build and run the linked Go + Rust binary successfully.

## Milestone 1: Local Terminal MVP

8. [x] Create Rust-backed terminal session handles.
9. [x] Spawn a real local shell process.
10. [x] Support launching an explicit command through the same Rust session path.
11. [x] Support session resize through the ABI.
12. [x] Support shell input writes through the ABI.
13. [x] Support a minimal snapshot API for dimensions, process state, output preview, and a simple cell buffer.
14. [x] Add a Windows ConPTY backend attempt with automatic fallback.
15. [x] Replace pipe-backed shell I/O entirely with PTY / ConPTY.
16. [x] Parse VT / ANSI output into full terminal state.
17. [x] Export styled terminal cells instead of plain text cells.
18. [x] Implement a renderer in the Go application.
19. [x] Handle keyboard input, resize events, and scrollback in a live session.

## Milestone 2: SSH Usable Release

20. [x] Define an SSH session model on the Go side.
21. [x] Add SSH command construction for system `ssh`.
22. [x] Persist saved sessions to disk.
23. [x] Add quick-connect and saved-session UI.
24. [x] Launch system `ssh` through the Rust PTY path.
25. [x] Handle disconnect and reconnect flows.

## Milestone 3: Compatibility and Polish

26. [x] Add tabs or splits.
27. [x] Add mouse reporting.
28. [x] Add config-driven themes and fonts.
29. [x] Improve clipboard and selection behavior.
30. [x] Add search in scrollback.

## Milestone 4: Packaging and Import

31. [x] Add installable release packaging.
32. [x] Add CI build and release workflows.
33. [x] Add PuTTY session import.
34. [x] Write user-facing setup and usage docs.

## Milestone 5: Runtime Reliability and Observability

35. [x] Persist a structured startup verification report to `build\debug\runtime-check.json`.
36. [x] Improve Rust ConPTY session bootstrap reliability for non-interactive startup verification.
37. [x] Surface Rust-side session bootstrap failure details through the Go boundary.
38. [x] Add a packaged-binary verification step that inspects `runtime-check.json` after startup.
39. [x] Add a user-facing troubleshooting guide for runtime bootstrap failures.

## Current Verification

40. [x] Rust crate builds locally.
41. [x] Go binary builds locally with cgo enabled.
42. [x] Windows runtime loads the Rust DLL through cgo.
43. [x] App startup verifies Rust core version lookup.
44. [x] App startup emits `build\debug\runtime-check.json` describing runtime availability and verification mode.
45. [x] App startup verifies session creation when available and emits a diagnostic fallback when the runtime is unavailable in a non-interactive startup path.
46. [x] App startup verifies live shell input/output round-trip when the runtime can create a session.
47. [x] App startup verifies resize and snapshot round-trip when the runtime can create a session.
48. [x] App startup verifies simple grid extraction from shell output when the runtime can create a session.
49. [x] App startup verifies custom command launch through the Rust session path when the runtime can create a session.
50. [x] App startup verifies session persistence to `build\debug\sessions.json`.
51. [x] Packaging produces `build\package\kerminal-windows-amd64.zip`.
52. [x] GitHub Actions definitions cover CI and tagged release packaging.
