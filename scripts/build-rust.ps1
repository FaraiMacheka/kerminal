$ErrorActionPreference = "Stop"
cargo build --manifest-path "$PSScriptRoot\..\rust-core\Cargo.toml"
