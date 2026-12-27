---
title: Native error details require one OS-thread-bound copy-before-clear transaction
type: gotcha
scope: "{barretenberg/bindings.go,wrapper/barretenberg_wrapper.cpp,include/barretenberg_wrapper.h}"
confidence: 0.99
sources: [28]
updated: 2026-12-27
---
The wrapper stores error text in `thread_local std::string g_last_error`; `bb_get_last_error()` returns its borrowed `c_str()`, not an owned copy.
The failing native call, retrieval, Go string copy, and clearing must run on the same OS thread, with the copy preceding the clear.
Pin the goroutine with `runtime.LockOSThread` before the error-producing call and unlock only after consuming the error; `runtime.Pinner` protects Go memory, not thread affinity.
`newVKeyHandle`, `numPublicInputs`, and `verifyProof` now hold that OS-thread lock through `getLastError`; the getter copies with `C.GoString` before `bb_clear_last_error`.
PR #28 implements the transaction. Preserve it when adding native failure paths: locking only inside the getter is too late, and copying after clearing reads invalidated error contents.
