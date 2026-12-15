---
title: Linux archives require whole-archive linker-metadata sanitation
type: gotcha
scope: "{scripts/build-wrapper.sh,scripts/check-archive/**,barretenberg/link_linux_*.go}"
confidence: 0.99
sources: [25]
updated: 2026-12-15
---
The build copies Aztec's archive wholesale and appends the wrapper, so wrapper compiler flags alone cannot sanitize upstream members.
`scripts/build-wrapper.sh` uses `-fno-autolink` for the wrapper, then mandatory `${OBJCOPY:-objcopy}` removal of `.linker-options` and `.deplibs` from the merged Linux archive before publishing it.
Go 1.26.11+ rejects ELF embedded-linker-option sections even when empty; best-effort debug stripping and `ar t` are not sufficient checks.
`scripts/check-archive` inspects every ELF/Mach-O member for disallowed linker metadata and LTO; release CI runs it before uploading archives.
Explicit `link_linux_*.go` LDFLAGS supply the runtime libraries independently of autolink metadata.
Review build changes for sanitation of the entire merged archive, not just newly compiled objects. See [[release-archive-module-directory-contract]].
