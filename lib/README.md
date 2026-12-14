# lib/

Static archives live here at `lib/<platform>/libbarretenberg.a`, one per
platform (`linux_amd64`, `linux_amd64_musl`, `linux_arm64`,
`linux_arm64_musl`, `darwin_amd64`, `darwin_arm64`). They are not committed.

- Build one with `make build` (current platform) or `make build-<platform>`.
- Or download `libbarretenberg_<platform>.a` from the
  [GitHub Release](https://github.com/burnt-labs/barretenberg-go/releases)
  for the version you use, verify it against checksums you commit yourself,
  and place it at `lib/<platform>/libbarretenberg.a`.

This file keeps `lib/` in the Go module zip, so a consumer can install an
archive into the module directory (for example xion's
`scripts/download-barretenberg.sh`).
