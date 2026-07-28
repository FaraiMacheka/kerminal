# Kerminal Alpha 1 Scope

This document defines the first user-facing release target for `kerminal`.

## Product Decision

The first real release is a Windows-only, console-hosted alpha named
`kerminal alpha.1`.

`GoRustTerm` remains a technical/project-history name in older planning docs,
but user-facing release surfaces should use `kerminal`.

## Supported Platform

- Windows on amd64
- cgo-enabled build using the repository's scripted build path
- system OpenSSH available on `PATH` for SSH sessions

Cross-platform builds are still a target for later work, but they are not part
of `alpha.1`.

## Supported Features

`alpha.1` should support:

- local shell live sessions
- OpenSSH-backed SSH sessions launched through the terminal runtime
- saved SSH sessions
- PuTTY registry import on Windows
- tabbed live sessions
- scrollback search
- basic theme and console font configuration
- Shift-drag selection and right-click paste
- startup/runtime diagnostic report generation
- ZIP packaging for Windows amd64

## Explicit Non-Goals

`alpha.1` does not promise:

- a GUI terminal window
- cross-platform releases
- native SSH transport without system OpenSSH
- serial or Telnet support
- full PuTTY feature parity
- automatic updates
- signed installer support
- full screen-reader support
- GPU rendering
- split panes

## Release Quality Bar

Before shipping `alpha.1`:

- the packaged ZIP must be produced by `scripts\package.ps1`
- the packaged executable must pass its startup verification
- config and session data should no longer be treated as release-only files under `build\debug`
- user-facing docs must explain install, launch, SSH usage, and troubleshooting
- diagnostics must avoid exposing sensitive terminal output by default

## Current Risk

The largest `alpha.1` gap is not feature count. It is release hardening: user
data location, terminal reliability, session management ergonomics, and safe
diagnostics still need focused work.
