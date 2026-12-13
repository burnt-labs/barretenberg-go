---
title: Linux archive merging preserves upstream linker metadata
type: gotcha
scope: "{scripts/build-wrapper.sh,barretenberg/link_linux_*.go}"
confidence: 0.96
sources: [25]
updated: 2026-12-13
---
The Linux archive build copies Aztec's archive wholesale and appends the wrapper; recompiling the wrapper alone cannot sanitize metadata in upstream members.
`scripts/build-wrapper.sh` copies `BB_EXTERNAL_A` to `OUTPUT_CANDIDATE`, runs `ar rcs`, then only best-effort `strip --strip-debug` before publishing it.
The checked-out script has no explicit removal of `.linker-options` or `.deplibs`; PR #25 proposes that sanitation for Go's embedded-linker-options checks.
Review sanitation at the whole-archive/member level, not just wrapper compiler flags, and do not treat successful debug stripping or `ar t` as proof that linker-option sections are absent.
All four Linux `link_*.go` variants explicitly link `-lc++ -lm -lpthread`; those dependencies are declared independently of embedded autolink metadata.
