---
title: The tracked lib README preserves the consumer installation directory
type: module
scope: "{lib/**,.gitignore,.github/workflows/consumer-link.yml,.github/workflows/release.yml}"
confidence: 0.98
sources: [26]
updated: 2026-12-15
---
`lib/README.md` deliberately keeps `lib/` present in the Go module zip while platform archives remain untracked and gitignored.
Consumers install checksum-verified release assets `libbarretenberg_<platform>.a` at `lib/<platform>/libbarretenberg.a`, or build locally.
Preserve a tracked file under `lib/`: its presence is part of the consumer module-directory installation contract, not merely documentation.
Platform subdirectories are not tracked; CI's consumer-link placement step explicitly creates each with `mkdir -p` before copying artifacts.
Review archive placement changes against this layout rather than assuming checkout or module download supplies binaries or platform directories.
Release builds supply the sanitized artifacts described in [[linux-archive-inherited-linker-metadata]].
