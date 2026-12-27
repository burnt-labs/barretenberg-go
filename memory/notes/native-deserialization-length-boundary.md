---
title: Native deserialization requires explicit serialized-length gates
type: gotcha
scope: "{barretenberg/bindings.go,barretenberg/vkey.go,barretenberg/proof.go,wrapper/barretenberg_wrapper.cpp,include/barretenberg_wrapper.h}"
confidence: 0.99
sources: [28]
updated: 2026-12-27
---
The wrapper's upstream `from_buffer` reads a fixed key size without an end bound, while `many_from_buffer` drops incomplete trailing elements; neither substitutes for length validation.
Go and the C ABI wrapper independently gate deserialization: keys must be exactly 3680 bytes, proofs must be nonempty whole 32-byte elements, and public-input byte length divided by 32 must equal the supplied count with no remainder.
Use division rather than multiplying an untrusted count by 32, as implemented in `bb_verify_proof`, to avoid overflow in the length comparison.
The wrapper's `static_assert` ties `BB_VKEY_SIZE` to `VerificationKey::calc_num_data_types() * 32`; an upstream format upgrade must keep that macro and Go's `VKeySizeBytes` synchronized.
Review new entry points for these gates before native deserialization, not merely for successful parsing of normal vectors.
Related native-boundary lifetime contract: [[native-error-thread-and-lifetime-contract]].
