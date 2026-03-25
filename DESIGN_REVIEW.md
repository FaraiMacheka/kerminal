# GoRustTerm Design Review

## High-Risk Areas

### 1. GUI toolkit and rendering strategy are underspecified

The spec lists `fyne`, `Gio`, or `Unison`, then separately mentions OpenGL and Rust `wgpu`. That is too loose for an FFI-heavy desktop app. The renderer choice drives text shaping, event handling, frame pacing, packaging complexity, and how much state crosses the FFI boundary.

Recommendation:

- Pick one GUI stack now.
- Prefer a model where Go owns the window and Rust exports terminal state, not textures.
- Defer GPU-specific interop until a CPU snapshot path works.

### 2. "Single go build workflow with cgo" is optimistic

Cross-platform native builds with Rust, cgo, and desktop packaging are more complex than a single command implies, especially on Windows.

Recommendation:

- Treat local developer builds and CI release builds as separate workflows.
- Document platform toolchain requirements explicitly.
- Use a scripted build entrypoint instead of assuming `go build` alone is sufficient.

### 3. System `ssh` parity claims are overstated

OpenSSH is a strong primary backend, but claiming PuTTY parity "out of the box" is too broad. Some workflows differ across platforms, and Windows OpenSSH availability and config behavior are not uniform in practice.

Recommendation:

- Narrow the MVP claim to key auth, agent forwarding if available, jump hosts via extra args, and config-file compatibility where the system `ssh` supports it.
- Treat serial, Telnet, X11 forwarding, and full parity language as post-MVP.

### 4. Rust renderer output as "texture or cells" is an architectural fork

If Rust exports textures, the app becomes a graphics interop project. If Rust exports cells, the app becomes a terminal state rendering project. Those are materially different designs.

Recommendation:

- Standardize on exporting cells, style attributes, cursor state, and dirty regions.
- Revisit texture sharing only if profiling proves it is necessary.

### 5. Native SSH fallback increases scope sharply

`golang.org/x/crypto/ssh` can provide transport, but matching PTY semantics, host key UX, agent integration, proxying, and config compatibility is not a small fallback.

Recommendation:

- Do not commit to native SSH in the MVP scaffold.
- Hide it behind an explicit future milestone.

## Medium-Risk Areas

### 6. Performance targets need measurement definitions

`>=60 FPS` and `<5 ms input latency` are good aspirations, but the measurement conditions are missing.

Recommendation:

- Define representative workloads, terminal sizes, and target hardware.
- Measure local shell and SSH cases separately.

### 7. Accessibility may conflict with custom rendering paths

Full screen-reader support is difficult when terminal content is rendered manually instead of using native text controls.

Recommendation:

- Frame accessibility as a phased target.
- Start with keyboard navigation and correct focus behavior.

### 8. Binary and memory targets may be inconsistent with toolkit choice

A GUI toolkit plus Go runtime plus Rust core can still be lightweight, but the current `<15 MB` stripped binary target may not survive real packaging.

Recommendation:

- Mark binary-size targets as stretch goals until the toolkit is fixed.

## Spec Adjustments I Recommend

- Replace "single `go build` workflow" with "single scripted build entrypoint."
- Replace "full PuTTY parity" with a narrower MVP compatibility statement.
- Freeze the initial renderer contract to cell snapshots plus dirty ranges.
- Make native SSH explicitly optional after the OpenSSH-backed release.
- Move serial and Telnet out of the core roadmap unless they are business requirements.
