# Building the native libraries

The C ABI crate pins the [udlex engine](https://github.com/gulldan/udlex) to one
[crates.io release](https://crates.io/crates/udlex-rs). Build from the repository
root with the pinned Rust toolchain and a linker for the target. On macOS set
`MACOSX_DEPLOYMENT_TARGET=11.0`.

| Rust target | Destination under `lib/` |
| --- | --- |
| `aarch64-apple-darwin` | `darwin-arm64` |
| `x86_64-apple-darwin` | `darwin-amd64` |
| `aarch64-unknown-linux-gnu` | `linux-arm64` |
| `x86_64-unknown-linux-gnu` | `linux-amd64` |
| `x86_64-unknown-linux-musl` | `linux-musl-amd64` |

Set `target` to the Rust target and `platform` to its destination. Remap build
paths before compiling.

```sh
rustup target add "$target"
export CARGO_ENCODED_RUSTFLAGS
CARGO_ENCODED_RUSTFLAGS=$(printf '%s\037%s\037%s' \
  "--remap-path-prefix=$(pwd -P)=/udlex-go" \
  "--remap-path-prefix=${CARGO_HOME:-$HOME/.cargo}=/cargo" \
  "--remap-path-prefix=$(rustc --print sysroot)=/rust")
cargo build --locked --release --manifest-path native/Cargo.toml --target "$target"
cp "native/target/$target/release/libudlex_capi.a" "lib/$platform/"
```

Strip debug sections with the target's `strip` tool: `strip -S` on macOS,
`strip --strip-debug --remove-section=.llvmbc --remove-section=.llvmcmd` on
Linux. Go 1.27.4 and later refuse to link archives that keep the LLVM bitcode
sections. Regenerate the hashes from the repository root after rebuilding the
archives.

```sh
shasum -a 256 -- lib/*/libudlex_capi.a > lib/SHA256SUMS
```

CI checks the hashes and links each archive in the Go tests.

## Release

1. Set one version in `native/Cargo.toml` (the package and the `udlex-rs` pin) and
   in the `go get` line of every README. CI fails if they differ.
2. Run `cargo update --manifest-path native/Cargo.toml udlex-rs`. If other crates
   changed, update `licenses/CRATES.txt`. After a toolchain change, copy
   `share/doc/rust/COPYRIGHT-library.html` from `rustc --print sysroot` to
   `licenses/rust-library-copyright.html`.
3. Rebuild all five archives and the hashes, then sign one `vX.Y.Z` tag.
