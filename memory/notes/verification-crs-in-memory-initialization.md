---
title: Verification initializes a minimal in-memory BN254 CRS once
type: module
scope: "wrapper/barretenberg_wrapper.cpp"
confidence: 1.0
sources: [22]
updated: 2026-12-01
---
`bb_verify_proof` initializes the BN254 CRS with `std::call_once` using a function-local static `std::once_flag`.
Its initializer passes the G1 generator (`bb::g1::affine_one`) and upstream's hardcoded G2 element (`get_bn254_g2_crs_element()`) to `init_bn254_mem_crs_factory`.
This verification path uses in-memory constants, rather than a network CRS factory or a disk seed cache; callers need no separate CRS initialization.
Evidence: `wrapper/barretenberg_wrapper.cpp:198–206`. The CRS section of `AGENTS.md` describes a different network-based implementation and is stale despite the rules-file move in PR #22.
When reviewing verification startup or deployment requirements, follow the actual initializer rather than inferring CDN access, circuit-sized downloads, or `BB_CRS_PATH` requirements from that documentation.
