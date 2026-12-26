# AGENTS.md — barretenberg-go

Go bindings for Aztec Barretenberg's UltraHonk proof verification system.

## Project structure

```
barretenberg/          Go package (import "github.com/burnt-labs/barretenberg-go/barretenberg")
  bindings.go          CGo bridge to C wrapper (low-level)
  verifier.go          High-level Verifier API
  vkey.go              VerificationKey type
  proof.go             Proof and PublicInputs types
  errors.go            Sentinel errors
  link_*.go            Platform-specific CGo linker flags
  doc.go               Package documentation
  *_test.go            Tests
  testdata/statics/    Binary test vectors (vk, proof, public_inputs)
wrapper/               C++ wrapper shim (barretenberg_wrapper.cpp)
include/               C header (barretenberg_wrapper.h)
lib/<platform>/        Static archives (gitignored; built locally or downloaded from GitHub Releases)
scripts/               Build script (build-wrapper.sh)
checksums.json         Aztec release version, SHA256 checksums
```

## Build and test

```bash
make build          # Build libbarretenberg.a for current platform
make test           # Run Go tests (requires lib/<platform>/libbarretenberg.a)
make bench          # Run benchmarks
make build-all      # Cross-compile all supported platform variants
make build-linux_amd64_musl   # musl archive with the pinned Zig toolchain
```

The build script (`scripts/build-wrapper.sh`) downloads Aztec's pre-built `libbb-external.a`, compiles the C++ wrapper shim, and merges them into `libbarretenberg.a`. Version and checksums come from `checksums.json`.

## Key conventions

- **Static archives** — `lib/<platform>/libbarretenberg.a` is not committed (gitignored; no Git LFS). Build it with `make build`, or download it from a release. `lib/README.md` is tracked so `lib/` exists in the Go module zip for consumers that install an archive into the module directory. The GitHub Release assets (`libbarretenberg_<platform>.a`) are the distribution channel: consumers download them and verify them against checksums they commit themselves (xion: `scripts/download-barretenberg.sh` and `scripts/barretenberg-checksums.txt`). CI does not commit archives back to `main`; `main` changes only through pull requests.
- **Linux musl (amd64 and arm64)** — `make build-linux_amd64_musl` / `make build-linux_arm64_musl` provision the SHA-256-pinned Zig 0.14.1 toolchain from `scripts/install-zig.sh`. Consumers select these archives with the `muslc` Go build tag and link with the same Zig toolchain; the result is fully static with the C++ runtime Zig bundles, so consumers install no libc++. The archives carry `wrapper/musl_compat.c` because Aztec's archive is compiled against glibc headers.
- **Consumer link test** — `scripts/verify-static-link.sh` links the barretenberg test binary the way xion's release does and fails on an ELF interpreter, dynamic dependencies, a "statically linked applications requires" linker warning, a default stack request under 8 MiB (musl sizes threads from it), or skipped tests. `.github/workflows/consumer-link.yml` runs it inside `goreleaser-cross` on every PR and before every release.
- **No embedded linker options** — Since go1.26.11, cmd/go refuses to link an archive on a `#cgo LDFLAGS -L` path whose ELF members carry `.linker-options` (`SHT_LLVM_LINKER_OPTIONS`) or `.deplibs` (`SHT_LLVM_DEPENDENT_LIBRARIES`) sections, or LTO data ("disallowed ELF embedded linker options section"). Aztec's pre-built objects each carry an empty `.linker-options` section, so `build-wrapper.sh` compiles the wrapper with `-fno-autolink` and removes both sections from every member with `objcopy` (`$OBJCOPY`; use `llvm-objcopy` when cross-building on a host whose binutils lack the target). `scripts/check-archive` (`make check-archive`) mirrors cmd/go's rules for ELF and Mach-O members; CI runs it on every archive and builds and tests with go1.26.12.
- **CGo paths** — `${SRCDIR}` in link files resolves to `barretenberg/`, so paths to `lib/` and `include/` use `../` prefix.
- **Platform-specific C++ stdlib** — All platforms link `libc++`. This is set in both the link_*.go files and build-wrapper.sh.
- **Debug symbol stripping** — Build script strips debug symbols to reduce archive size (~544MB → ~48MB on darwin).
- **Checksums** — All downloads are SHA256-verified against checksums.json. Update this file when bumping the Aztec version.

## CI

`.github/workflows/release.yml` builds every platform variant on push to main (when source files change), on a pushed `v*` tag, or on workflow_dispatch, and runs the consumer link test. Every job runs on Ubicloud: the org has no standard GitHub-hosted capacity, so a `macos-*` label never starts. The macOS archives are cross-built inside `goreleaser-cross` with its osxcross clang and macOS SDK, `AR=llvm-ar` and `STRIP=llvm-strip` (`.github/workflows/darwin-archives.yml`); the consumer link test links (but cannot run) the macOS test binaries there. The `assets` job collects the `libbarretenberg_<platform>.a` archives and `checksums.txt`. Only a pushed release tag publishes. The workflow never creates a tag, because a tag GitHub writes (`gh release create --target`, semantic-release) is lightweight and unsigned. To release, pick the next semver by hand and push a signed annotated tag on a commit of `main`: `git tag -s -m vX.Y.Z vX.Y.Z <sha> && git tag -v vX.Y.Z && git push origin vX.Y.Z`. The `release-tag` job (`scripts/check-release-tag.sh`) refuses a lightweight tag, a tag GitHub does not verify, a tag on another commit, or a commit not on `main`. The `publish` job (the one job with a write token) then creates the GitHub Release for that tag with `gh release create --verify-tag` and those assets. Nothing is written to `main`. A push to `main` or a `workflow_dispatch` is a build and test run that stops before `publish`.

Version bumps follow the conventional commit prefixes since the last tag: `feat:` = minor, `fix:` = patch, `feat!:` or `BREAKING CHANGE:` = major.

## Testing

Tests use binary test vectors in `barretenberg/testdata/statics/`. These should be generated with Noir + bb CLI matching the pinned Aztec version. See `barretenberg/testdata/README.md` for regeneration instructions.

Run tests: `go test -v -count=1 ./barretenberg/`

Upstream's `from_buffer` does not know where its input ends, so every length is checked before bytes reach it, in Go and again in the wrapper: a key is exactly `VKeySizeBytes`, a proof and the public inputs are whole 32-byte elements. `barretenberg/input_checks_test.go` covers this and holds the fuzz targets (`FuzzParseVerificationKey`, `FuzzParseProof`, `FuzzVerifyWithBytes`), which CI runs for 60 s each on every PR and release build. Run one with `go test ./barretenberg/ -run '^$' -fuzz '^FuzzVerifyWithBytes$' -fuzztime 60s`.

## Upstream dependency

This wraps Aztec's barretenberg library from [aztec-packages](https://github.com/AztecProtocol/aztec-packages). The pinned version is in `checksums.json` under `aztec_tag`. To upgrade:

1. Update `aztec_tag` in checksums.json
2. Update SHA256 checksums for all upstream platform tarballs
3. Rebuild: `make build-all`. If the key format changed, a `static_assert` in the wrapper fails: update `BB_VKEY_SIZE` and `VKeySizeBytes`
4. Run tests
5. Merge to main, then push a signed annotated release tag (see CI) so the release workflow publishes the new archives

## CRS (Common Reference String)

Proof verification requires BN254 SRS (Structured Reference String) data. The C++ wrapper calls `bb::srs::init_net_crs_factory()` inside `bb_verify_proof`, which sets up a factory that fetches SRS points from the Aztec CDN (`crs.aztec-cdn.foundation`) via HTTP range requests on demand.

- **Storage path** — Controlled by `BB_CRS_PATH` env var, falls back to `~/.bb-crs`. Only a 64-byte seed file (`bn254_g1.dat`) is written to disk; actual SRS points are fetched into memory.
- **Download size** — Depends on circuit size. Larger circuits need more SRS points. The download happens on the first verification after process start (~0.4s for the test circuit).
- **No pre-init needed** — The factory is initialized per-call inside `bb_verify_proof`. There is no separate `InitCRS` step required.
- **Validator considerations** — For validators, the network fetch adds latency only on the first verification after process start. Subsequent verifications reuse in-memory SRS data. Set `BB_CRS_PATH` to a persistent directory to cache the seed file across restarts.

## Consumer

Primary consumer is [xion](https://github.com/burnt-labs/xion) (`x/zk/` module) which imports this package for on-chain UltraHonk proof verification.

## Learned rules

<!-- tribunal:learned-rules:start -->
- Put shared agent instructions in `AGENTS.md`; keep `CLAUDE.md` as the single line `@AGENTS.md` rather than duplicating those instructions, and retain `.github/copilot-instructions.md` as a separate instruction file.

- Tribunal's data for this repository (review guidance, memory notes and feedback records) is kept at https://github.com/burnt-labs/barretenberg-go/tree/tribunal/data; what is kept and who can read it: https://github.com/burnt-labs/tribunal/blob/main/docs/data-policy.md. It is private: ask a Tribunal maintainer for read access.
<!-- tribunal:learned-rules:end -->
