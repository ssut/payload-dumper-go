# Changelog

## [Unreleased]

### Added

- Operation-level parallel scheduling across all partitions (`payload/scheduler.go`, `payload/dependencies.go`): a single large partition can now occupy every worker instead of being limited to one goroutine. Overlapping destination extents are ordered with a dependency DAG using transitive reduction, preserving `update_engine` manifest-order semantics.
- Opt-in pure Go decompression variant (`CGO_ENABLED=0 go build -tags purego`) using `github.com/go-compressions/xz` and `github.com/klauspost/compress/zstd`. Intended for local developer builds only; CI and release artifacts remain on cgo.
- Benchmark-only `-discard` flag and discard output implementation behind the `pdgbench` build tag (`go build -tags pdgbench`). Default builds contain no discard flag, option, or implementation.

### Changed

- `Extract` now schedules `init`, install operations and `finalize` for all partitions on one shared bounded worker pool instead of one goroutine per partition.
- `runReplace` buffers compressed input with a 256 KiB `bufio.Reader` and reuses a pooled 1 MiB copy buffer for decompression and draining.
- `go.mod`: Go 1.27.1; `golang.org/x/sys` v0.50.0; updated README with 2026 performance results.

### Performance

Measured on a 32-thread AMD Ryzen (Windows, Go 1.27, `GOAMD64=v3`) with a
`-tags pdgbench` build and `-q -discard -c 32` on a large OTA payload
(decompression throughput only, excluding FEC and final sha256 verification):

| Build | Workers | Wall time |
| --- | --- | --- |
| cgo (default) | 4 | 45.36s |
| cgo (default) | 8 | 22.65s |
| cgo (default) | 16 | 12.55s |
| cgo (default) | 32 | 8.08s |
| cgo `GOAMD64=v4` (local build only) | 32 | 8.66s |
| pure Go (developer build only) | 32 | 15.70s |
| pure Go `GOAMD64=v4` (local build only) | 32 | 15.78s |

Scaling from 4 to 32 workers is near-linear (5.6x), confirming large partitions now use all cores. Pure Go is ~1.94x slower than cgo (previously ~6x with `ulikunitz/xz`). `GOAMD64=v4` offers no gain on CPUs without AVX-512; `v3` remains recommended. Neither v4 nor pure Go is added to CI or releases.

### Verified

- `go test ./...`, `CGO_ENABLED=0 go test -tags purego ./...`, `go test -tags pdgbench ./...`, `CGO_ENABLED=0 go test -tags "pdgbench purego" ./...`, and `go test -race ./payload` all pass.
- Full extraction output is bit-exact (sha256 per partition) against the pre-change baseline for both cgo and pure Go builds.

## [2.1.0] - 2026-09-23

### Added

- dm-verity FEC generation for incremental (delta) payloads. Delta payloads omit the Reed-Solomon parity and expect the device to compute it on install, so partitions like `system`, `product` and `vendor` previously failed with "requires FEC (forward error correction) data reconstruction, which is not supported yet" ([#69](https://github.com/ssut/payload-dumper-go/issues/69)). They now extract bit-exact.
- `-no-fec` to skip FEC generation and final image verification for partitions that require FEC. These images must not be flashed.
- `ProgressEvent.Phase`, `PhaseCompleted` and `PhaseTotal` for the verity phase that runs after the install operations. `ProgressFunc` must now be safe for concurrent use.

### Changed

- The hash tree and FEC are regenerated whenever the payload declares the matching extents, not only when a partition uses source images. Delta partitions whose operations are all full-replace previously skipped hash tree generation and failed verification.
- Extraction is cancellable during the verity phase; `ctx` was only checked between install operations.

### Fixed

- Reject invalid hash-tree extents before allocation or writing, including extents outside the verified partition image.
- Bound FEC worker buffers by the shared concurrency limit across partitions and reject overflowing FEC sizes.

## [2.0.2] - 2026-08-20

### Changed

- Built with Go 1.27 (`go.mod` go directive 1.25.0 -> 1.27.0). CI and release builds pick up `go1.27.0` automatically through `GOTOOLCHAIN=auto`.

### Note

- macOS builds now require macOS 13 Ventura or later, following Go 1.27 dropping support for earlier macOS versions.

## [2.0.1] - 2026-08-19

### Added

- windows/arm64 release artifact, cross-compiled with llvm-mingw against a dedicated liblzma/libzstd sysroot.

## [2.0.0] - 2026-08-14

### Added

- Incremental (delta) OTA support: `SOURCE_COPY`, `MOVE`, `SOURCE_BSDIFF`, `BSDIFF`, `BROTLI_BSDIFF` applied on top of base images (`-old <dir>`), with a pure Go bspatch (BSDIFF40/BSDF2).
- Virtual A/B fall-through (unmodified blocks carried over from base) and dm-verity hash tree computation, producing bit-exact images.
- sha256 verification of operation data, source images, and final images (`-no-verify` to skip).
- Go library package: `github.com/ssut/payload-dumper-go/payload`.
- `-q`/`-quiet` (#45) and `-m`/`-machine-readable` (#42) flags.
- payload.bin stored in an OTA zip is read in place, without a temp copy (#40, #61).

### Fixed

- Failures no longer exit with code 0: every error aborts with a non-zero exit code (#65).
- Operations with multiple destination extents write all extents, not just the first.

### Changed

- Codebase restructured into `payload/`, `cmd/` and `internal/` packages (rework of #57).
- Progress bars render on stderr; stdout carries only data output.
- Default worker count is the number of CPUs.
