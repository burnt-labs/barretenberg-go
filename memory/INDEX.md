# Team memory index

_Generated; do not edit by hand. Read full notes with memory_read._

## gotcha
- **Linux archives require whole-archive linker-metadata sanitation** (`linux-archive-inherited-linker-metadata`) ["{scripts/build-wrapper.sh,scripts/check-archive/**,barretenberg/link_linux_*.go}"] — The build copies Aztec's archive wholesale and appends the w
- **Native deserialization requires explicit serialized-length gates** (`native-deserialization-length-boundary`) ["{barretenberg/bindings.go,barretenberg/vkey.go,barretenberg/proof.go,wrapper/barretenberg_wrapper.cpp,include/barretenberg_wrapper.h}"] — The wrapper's upstream `from_buffer` reads a fixed key size 
- **Native error details require one OS-thread-bound copy-before-clear transaction** (`native-error-thread-and-lifetime-contract`) ["{barretenberg/bindings.go,wrapper/barretenberg_wrapper.cpp,include/barretenberg_wrapper.h}"] — The wrapper stores error text in `thread_local std::string g

## module
- **The tracked lib README preserves the consumer installation directory** (`release-archive-module-directory-contract`) ["{lib/**,.gitignore,.github/workflows/consumer-link.yml,.github/workflows/release.yml}"] — `lib/README.md` deliberately keeps `lib/` present in the Go
