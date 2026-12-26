---
title: Native error details require one OS-thread-bound copy-before-clear transaction
type: gotcha
scope: "{barretenberg/bindings.go,wrapper/barretenberg_wrapper.cpp,include/barretenberg_wrapper.h}"
confidence: 0.99
sources: [28]
updated: 2026-12-26
---
The wrapper stores error text in `thread_local std::string g_last_error`; `bb_get_last_error()` returns its borrowed `c_str()`, not an owned copy.
The failing native call, retrieval, Go string copy, and clearing must run on the same OS thread, with the copy preceding the clear.
Pin the goroutine with `runtime.LockOSThread` before the error-producing call and unlock only after consuming the error; `runtime.Pinner` protects Go memory, not thread affinity.
The checked-out `bindings.go` still violates this contract: native calls are unpinned, and `getLastError` clears the string before `C.GoString` reads it.
PR #28 proposes fixing this; do not assume its described fix is already present. Review every native failure path against the complete transaction, not just the getter.
