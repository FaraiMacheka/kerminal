**Technical Specification: GoRustTerm**  
**Target Product Specification, Not Current Implementation**  

**Version:** 1.1  
**Date:** March 25, 2026  
**Author:** Mufarowashe aka The Crusader
**Target Platforms:** Windows, macOS, Linux (native binaries, single codebase)  
**Goal:** Build a **usable**, modern, high-performance terminal emulator that fully replaces **PuTTY** for both local shells and remote SSH sessions, while leveraging **Go** for rapid high-level development and **Rust** for performance-critical low-level components.
**Current repository status:** the checked-in code is an early Windows-first prototype. It proves Go-to-Rust session startup, resize/input/snapshot calls, JSON session persistence, and SSH command assembly. It does **not** yet implement the full cross-platform GUI terminal described below.


### 1. Overview
GoRustTerm is a hybrid terminal emulator that combines:
- **Go** as the primary application language (easy concurrency, excellent cross-platform tooling, simple config & CLI, SSH session management).
- **Rust** for the performance-sensitive core (VT/ANSI parsing, terminal grid/buffer management, PTY handling).

**Key new capability (v1.1):** Full PuTTY-style SSH support out of the box using the system `ssh` command (recommended) + optional native SSH implementation.  
It will be **production-usable** immediately: runs `vim`, `htop`, `git`, `tmux`, modern CLIs, **SSH sessions**, mouse support, scrollback, true-color, ligatures, and saved sessions.

### 2. Objectives & Success Criteria

| Category                  | Requirement                                              | Success Metric                              |
|---------------------------|----------------------------------------------------------|---------------------------------------------|
| **Usability**             | Full VT100–VT520 + modern extensions + SSH/PuTTY parity | Runs TUI apps + SSH hosts flawlessly        |
| **Remote Access**         | Built-in SSH client with saved sessions                  | PuTTY-like quick-connect + session manager  |
| **Performance**           | GPU-accelerated rendering, low latency                   | ≥60 FPS on 4K output, <5 ms input latency   |
| **Cross-platform**        | Identical behaviour on Win/macOS/Linux                   | Single `go build` workflow with cgo         |
| **Extensibility**         | TOML config, plugin hooks, session import                | User scripts + PuTTY session import         |
| **Resource usage**        | Lightweight (target <150 MB RAM idle)                    | Competitive with Alacritty / WezTerm        |

### 3. Technology Stack

| Layer                     | Language | Key Libraries / Tools                                      | Reason |
|---------------------------|----------|------------------------------------------------------------|--------|
| **Application Shell**     | Go       | `fyne.io/fyne/v2` (or Gio/Unison)                         | Mature cross-platform GUI + dialogs |
| **PTY & Process**         | Rust (core) + Go wrapper | `portable-pty` (Rust), `github.com/creack/pty`            | True cross-platform PTY |
| **Terminal Core**         | Rust     | `alacritty_terminal`, `vte`, `memterm`                    | Battle-tested VT parser + grid |
| **Rendering**             | Go + OpenGL / Rust wgpu | Go OpenGL (`go-gl/gl`) or Fyne canvas + Rust texture     | GPU text rendering |
| **SSH Support**           | Go       | System `ssh` (via `os/exec`) + `golang.org/x/crypto/ssh` (optional native) | PuTTY replacement |
| **Session Management**    | Go       | `github.com/spf13/viper`, built-in TOML/JSON store        | Saved sessions like PuTTY |
| **Interop**               | cgo      | Rust `cdylib` with C ABI (`#[no_mangle]`)                 | Zero-copy data exchange |
| **Config & CLI**          | Go       | `github.com/spf13/viper`, `urfave/cli/v2`                 | TOML + CLI flags |
| **Build**                 | Go + Cargo | `go generate`, Cargo build-script                          | Single `make` command |

### 4. High-Level Architecture

```
┌────────────────────────────────────────────────────────────────────┐
│                      Go Application Layer                          │
│  • Main loop                                                       │
│  • Fyne/Gio Window + Input + Connection Dialogs                    │
│  • Config loader + Session Manager (TOML/JSON)                     │
│  • SSH Quick Connect + Saved Sessions (PuTTY import support)       │
│  • cgo bindings                                                    │
└──────────────────────────────▲─────────────────────────────────────┘
                               │ (FFI / cgo)
┌──────────────────────────────▼─────────────────────────────────────┐
│                     Rust Core Library (cdylib)                     │
│  • portable-pty → spawn shell or ssh subprocess                    │
│  • alacritty_terminal → parser + grid + buffer                     │
│  • Render commands (export grid as texture or cells)               │
│  • Input → escape sequence translation                             │
└────────────────────────────────────────────────────────────────────┘
```

**SSH Data Flow (new):**
1. User opens “New SSH Session” → Go shows quick-connect dialog.
2. Go builds `ssh user@host -p 22 -i keyfile ...` command line.
3. Go spawns the SSH process inside the Rust PTY (exactly like a local shell).
4. All VT parsing, rendering, and input happens identically for local or remote.

### 5. Component Breakdown

**Rust Core (`rust-core/` crate)**  
- Unchanged from v1.0: exports C ABI functions for terminal lifecycle.
- PTY now accepts either local shell or pre-built SSH command from Go.

**Go Application (`cmd/gorustterm/`) – TARGET SSH FEATURES**
- **Connection Manager**: Dialog with fields (Host, User, Port, Identity file, Password (optional), Extra args).
- **Saved Sessions**: Target design is a user-level persisted store. The current prototype writes JSON to `build\debug\sessions.json`.
- **Quick Connect**: Keyboard shortcut + menu entry, exactly like PuTTY.
- **Session Tabs**: Optional (Phase 3) – multiple SSH + local tabs in one window.
- cgo header generated from Rust.

**Interoperability Details**  
- Rust compiled as `cdylib`.  
- Go uses system `ssh` by default (no extra dependencies).  
- Optional native SSH: `golang.org/x/crypto/ssh` for direct TCP connection (no external binary needed).

### 6. Remote Connection Support (Phase 2 – Usable)

- **Primary method**: System `ssh` (OpenSSH on Linux/macOS, OpenSSH-for-Windows on Windows) – full feature parity with PuTTY (keys, agents, jump hosts, config file, X11 forwarding, etc.).
- **Fallback native SSH**: Pure-Go implementation using `golang.org/x/crypto/ssh` for environments without OpenSSH installed.
- **Serial / Telnet** (bonus): `github.com/tarm/serial` + basic Telnet client.
- **Session features**:
  - Save / load / edit sessions.
  - Auto-reconnect on disconnect.
  - Host key verification UI.
  - PuTTY session importer (`.reg` → TOML).

### 7. Non-Functional Requirements
- **Startup time** < 300 ms (even with SSH dialog).
- **Memory** < 80 MB idle, scales with scrollback size.
- **Binary size** < 15 MB (stripped).
- **Licensing** MIT.
- **Accessibility** Full keyboard navigation + screen-reader support.

### 8. Cross-Platform Notes
- **Windows**: Uses built-in OpenSSH or native Go SSH.
- **macOS / Linux**: Uses system `ssh` (always present).
- cgo toolchain requirements unchanged.

### 9. Development Roadmap (MVP → v1.1)

| Phase | Duration | Deliverables |
|-------|----------|--------------|
| **0 – Setup** | 1 week | Rust cdylib + Go cgo skeleton |
| **1 – MVP** | 3 weeks | Basic PTY + ANSI + GPU grid (local only) |
| **2 – Usable + SSH** | 4 weeks | Full SSH quick-connect, saved sessions, PuTTY parity |
| **3 – Polish** | 4 weeks | Ligatures, images, themes, tabs/splits |
| **4 – Release** | 2 weeks | CI/CD, installers, documentation, PuTTY importer |

### 10. Risks & Mitigations
- SSH command-line differences across OS → Handled by Go abstraction layer.
- cgo complexity → Kept minimal; SSH logic stays in Go.
- GUI performance → Same fallback to pure Rust winit+wgpu if needed.

### 11. References & Starting Points
- Alacritty `alacritty_terminal` crate (Rust core).
- Aminal (Go terminal reference).
- WezTerm session handling (inspiration for saved sessions).
- `golang.org/x/crypto/ssh` examples.




