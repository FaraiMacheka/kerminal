# Release Build and License — Design

Date: 2026-07-28
Status: approved

## Problem

Two blockers to distributing kerminal.

**The shipped artifact is a debug build.** `scripts\build.ps1` runs plain
`cargo build` with no `--release` anywhere in the repository, hardcodes
`rust-core\target\debug`, and copies `gorustterm_core.pdb` into the output.
`scripts\package.ps1` then copies that PDB into the ZIP. Users receive an
unoptimized DLL plus full debug symbols.

**There is no LICENSE file.** Without one, no recipient has legal permission to
use, redistribute, or fork the software, regardless of intent.

Two packaging defects sit in the same code path and are part of the same
"release output is wrong" problem:

- `PROJECT_CHECKLIST.md`, an internal planning document, ships to users.
- `Copy-Item website -Recurse` into an existing stage directory nests a
  duplicate `website\website\` on every rebuild, because the stage directory is
  never cleared between runs.

## Decisions

**License: MIT.** Short, permissive, universally understood, maximum adoption
with minimal friction. Rejected: Apache-2.0 (patent grant not needed at this
stage, and 200 lines against MIT's 20), proprietary (forecloses community
adoption), and GPL-3.0 (blocks commercial reuse).

Copyright holder is `Farai Macheka`, inferred from the repository's git
identity. This is trivially editable if it should name an entity instead.

**Build profile: a flag, defaulting to debug.** `build.ps1` gains `-Release`;
the default stays debug so the development loop, `test.ps1`, and
`smoke-test.ps1` are unchanged and stay fast. `package.ps1` always passes
`-Release`. Rejected: always building release, which would make every
incremental build and test run pay full optimization cost.

## Build changes

`scripts\build.ps1` takes `param([switch]$Release)`.

| | debug (default) | `-Release` |
|---|---|---|
| Rust | `cargo build` | `cargo build --release` |
| Rust target dir | `rust-core\target\debug` | `rust-core\target\release` |
| Go ldflags | `-X ...appVersion` | `-s -w -X ...appVersion` |
| Output dir | `build\debug` | `build\release` |
| PDB | copied | copied locally, never packaged |

`rust-core\Cargo.toml` gains a conservative release profile:

```toml
[profile.release]
lto = "thin"
strip = true
```

`panic = "abort"` is deliberately omitted. The core runs a reader thread behind
a C ABI, and unwind behavior should not change as a side effect of a packaging
change.

Nothing else depends on the release path: CI invokes `build.ps1` with no
arguments (a debug compile check) and `package.ps1`; `smoke-test.ps1` invokes
`build.ps1` with no arguments.

## Packaging changes

`scripts\package.ps1`:

- passes `-Release` and sources from `build\release`
- clears the stage directory before staging, which also fixes the
  `website\website\` nesting
- stops copying `gorustterm_core.pdb`
- stops copying `PROJECT_CHECKLIST.md`
- copies `LICENSE`
- corrects the manifest `files` list to match what actually ships

## Verification

The existing packaged-binary check already runs the staged executable and
inspects its runtime report. Two assertions are added to it:

- no `.pdb` file anywhere in the stage tree
- `LICENSE` present in the stage tree

This makes "do not ship debug symbols" enforced rather than remembered, so the
defect cannot silently return.

Additionally: compare debug and release artifact sizes to confirm optimization
took effect, and re-run the full test suite and smoke test to prove the default
debug path is unchanged.

## Out of scope

- Code signing, which remains plan-only in `docs\signing-plan.md`.
- The console-hosted versus GUI positioning question.
