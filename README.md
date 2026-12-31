# payload-dumper-go

An android OTA payload dumper written in Go.

## Features

![screenshot](https://i.imgur.com/IJtwoWU.png)

See how fast payload-dumper-go is: https://imgur.com/a/X6HKJT4. (MacBook Pro 16-inch 2019 i9-9750H, 16G)

- Incredibly fast decompression. Install operations are scheduled in parallel across all partitions, so even a single large partition uses every CPU core.
- Incremental OTA (delta) payload support. Applied on top of the base images (`-old`), bit-exact output.
- Regenerates the dm-verity metadata delta payloads omit (hash tree and FEC parity). No `avbtool` or `fec` tooling needed.
- Verifies everything: operation data, source images, and final images (sha256). Fails loudly with a non-zero exit code.
- Support original zip package that contains payload.bin, read in place without a temp copy.
- Usable as a Go library. (`github.com/ssut/payload-dumper-go/payload`)

### Cautions

- The default build links `liblzma` and `libzstd` via cgo (on Linux you need `liblzma-dev` to build from source). A pure Go variant exists for developers building locally with `CGO_ENABLED=0 go build -tags purego`; it is not part of CI or release artifacts — see [Performance](#performance) for the trade-off.
- Working on a SSD is highly recommended for performance reasons, a HDD could be a bottle-neck.

### Limitations

- `PUFFDIFF`, `ZUCCHINI` and `LZ4DIFF_*` delta operations are not supported yet. Affected partitions (usually only `system`/`product`/`system_ext`) fail with a clear error; extract the rest with `-p`.

## Installation

### Linux and macOS (From releases, recommended)

1. Download the latest binary for your platform from [here](https://github.com/ssut/payload-dumper-go/releases) and extract the contents of the downloaded file to a directory on your system.
2. Make sure the extracted binary file has executable permissions. You can use the following command to set the permissions if necessary:

```
chmod +x payload-dumper-go
```

3. Run the following command to add the directory path to your system's PATH environment variable:

```
export PATH=$PATH:/path/to/payload-dumper-go
```

Note: This command sets the PATH environment variable only for the current terminal session. To make it permanent, you need to add the command to your system's profile file (e.g. .bashrc or .zshrc for Linux/Unix systems).

### macOS (Homebrew)

Just simply run:

```sh
$ brew install payload-dumper-go
```

### Windows

1. Download the latest binary for your platform from [here](https://github.com/ssut/payload-dumper-go/releases) and extract the contents of the downloaded file to a directory on your system.
2. Open the Start menu and search for "Environment Variables".
3. Click on "Edit the system environment variables".
4. Click on the "Environment Variables" button at the bottom right corner of the "System Properties" window.
5. Under "System Variables", scroll down and click on the "Path" variable, then click on "Edit".
6. Click "New" and add the path to the directory where the extracted binary is located.
7. Click "OK" on all the windows to save the changes.

## Usage

Run the following command in your terminal:

```
payload-dumper-go /path/to/payload.bin
```

The input can be a raw `payload.bin` or an OTA zip, detected by content.

```
Options:
  -c, -concurrency       Number of workers to extract concurrently (default: number of CPUs)
  -l, -list              Show list of partitions in payload.bin
  -o, -output            Set output directory
  -p, -partitions        Dump only selected partitions (comma-separated)
  -old                   Directory with base images, required for incremental OTA
  -q, -quiet             Quiet mode - suppress non-essential output
  -m, -machine-readable  Machine-readable output format
  -no-verify             Skip sha256 verification
  -no-fec                Skip dm-verity FEC generation
```

### Benchmark builds

`-discard` is available only in a benchmark build (`go build -tags pdgbench`). It
runs the full decompression pipeline but writes nothing to disk, automatically
skips FEC generation and output hash verification, and is useful for measuring
throughput on RAM disks. Output from such a build must not be used for flashing.

```sh
go build -tags pdgbench -o payload-dumper-go.bench .
payload-dumper-go.bench -q -discard -c 32 payload.bin
```

`GOAMD64=v4` can be built locally for testing AVX-512 CPUs, but is not included in
CI or release artifacts.

### Incremental (delta) OTA

Extract the base (previous) full OTA first, then pass it via `-old`:

```
payload-dumper-go -o base_images base_full_ota.zip
payload-dumper-go -old base_images -o new_images incremental_ota.zip
```

Delta payloads omit the dm-verity hash tree and FEC parity for partitions like `system`
and `vendor`, expecting the device to compute them on install. Both are computed here,
so the output is bit-exact.

`-no-fec` skips FEC generation and final image verification for partitions that
require FEC. These images must not be flashed; use this option only to inspect contents. Note that `-m` reports 100% when
the operations finish, while FEC still runs; wait for the process to exit.

### Library usage

```go
import "github.com/ssut/payload-dumper-go/payload"

p, _ := payload.Open("ota.zip")
defer p.Close()

err := p.Extract(context.Background(), payload.ExtractOptions{
    OutputDir: "out",
    SourceDir: "base_images",
})
```

## Performance

Machine: MacBook Pro 16-inch 2021 (Apple M1 Max, 64G), OS: macOS Sonoma 14.5, Go: 1.22.4.

Tested with a 2.31GB payload.bin file from https://developers.google.com/android/ota (akita).

```shell
payload.bin: payload.bin
Payload Version: 2
Payload Manifest Length: 154250
Payload Manifest Signature Length: 523
Found partitions:
abl (1.8 MB), bl1 (16 kB), bl2 (537 kB), bl31 (106 kB), boot (67 MB), dtbo (17 MB), gcf (8.2 kB), gsa (348 kB), gsa_bl1 (33 kB), init_boot (8.4 MB), ldfw (2.4 MB), modem (102 MB), pbl (49 kB), product (3.4 GB), pvmfw (1.0 MB), system (821 MB), system_dlkm (11 MB), system_ext (288 MB), tzsw (7.9 MB), vbmeta (12 kB), vbmeta_system (8.2 kB), vbmeta_vendor (4.1 kB), vendor (693 MB), vendor_boot (67 MB), vendor_dlkm (28 MB), vendor_kernel_boot (67 MB)
Number of workers: 4
abl (1.8 MB)                [===================================================================================================================] 100 %
bl2 (537 kB)                [===================================================================================================================] 100 %
bl1 (16 kB)                 [===================================================================================================================] 100 %
bl31 (106 kB)               [===================================================================================================================] 100 %
boot (67 MB)                [===================================================================================================================] 100 %
dtbo (17 MB)                [===================================================================================================================] 100 %
gcf (8.2 kB)                [===================================================================================================================] 100 %
gsa (348 kB)                [===================================================================================================================] 100 %
gsa_bl1 (33 kB)             [===================================================================================================================] 100 %
init_boot (8.4 MB)          [===================================================================================================================] 100 %
ldfw (2.4 MB)               [===================================================================================================================] 100 %
modem (102 MB)              [===================================================================================================================] 100 %
pbl (49 kB)                 [===================================================================================================================] 100 %
product (3.4 GB)            [===================================================================================================================] 100 %
pvmfw (1.0 MB)              [===================================================================================================================] 100 %
system (821 MB)             [===================================================================================================================] 100 %
system_dlkm (11 MB)         [===================================================================================================================] 100 %
system_ext (288 MB)         [===================================================================================================================] 100 %
tzsw (7.9 MB)               [===================================================================================================================] 100 %
vbmeta (12 kB)              [===================================================================================================================] 100 %
vbmeta_system (8.2 kB)      [===================================================================================================================] 100 %
vbmeta_vendor (4.1 kB)      [===================================================================================================================] 100 %
vendor (693 MB)             [===================================================================================================================] 100 %
vendor_boot (67 MB)         [===================================================================================================================] 100 %
vendor_dlkm (28 MB)         [===================================================================================================================] 100 %
vendor_kernel_boot (67 MB)  [===================================================================================================================] 100 %
go run *.go payload.bin  87.93s user 3.51s system 145% cpu 1:02.99 total
```

### Why not use the pure Go implementation for xz decompression?

[The pure Go implementation of xz](https://github.com/ulikunitz/xz) is very slow compared to [the C implementation used with CGO](https://github.com/spencercw/go-xz). Here's the result with the same payload.bin file on the same conditions:

```shell
payload.bin: payload.bin
Payload Version: 2
Payload Manifest Length: 154250
Payload Manifest Signature Length: 523
Found partitions:
abl (1.8 MB), bl1 (16 kB), bl2 (537 kB), bl31 (106 kB), boot (67 MB), dtbo (17 MB), gcf (8.2 kB), gsa (348 kB), gsa_bl1 (33 kB), init_boot (8.4 MB), ldfw (2.4 MB), modem (102 MB), pbl (49 kB), product (3.4 GB), pvmfw (1.0 MB), system (821 MB), system_dlkm (11 MB), system_ext (288 MB), tzsw (7.9 MB), vbmeta (12 kB), vbmeta_system (8.2 kB), vbmeta_vendor (4.1 kB), vendor (693 MB), vendor_boot (67 MB), vendor_dlkm (28 MB), vendor_kernel_boot (67 MB)
Number of workers: 4
abl (1.8 MB)                [===================================================================================================================] 100 %
bl1 (16 kB)                 [===================================================================================================================] 100 %
bl2 (537 kB)                [===================================================================================================================] 100 %
bl31 (106 kB)               [===================================================================================================================] 100 %
boot (67 MB)                [===================================================================================================================] 100 %
dtbo (17 MB)                [===================================================================================================================] 100 %
gcf (8.2 kB)                [===================================================================================================================] 100 %
gsa (348 kB)                [===================================================================================================================] 100 %
gsa_bl1 (33 kB)             [===================================================================================================================] 100 %
init_boot (8.4 MB)          [===================================================================================================================] 100 %
ldfw (2.4 MB)               [===================================================================================================================] 100 %
modem (102 MB)              [===================================================================================================================] 100 %
pbl (49 kB)                 [===================================================================================================================] 100 %
product (3.4 GB)            [===================================================================================================================] 100 %
pvmfw (1.0 MB)              [===================================================================================================================] 100 %
system (821 MB)             [===================================================================================================================] 100 %
system_dlkm (11 MB)         [===================================================================================================================] 100 %
system_ext (288 MB)         [===================================================================================================================] 100 %
tzsw (7.9 MB)               [===================================================================================================================] 100 %
vbmeta (12 kB)              [===================================================================================================================] 100 %
vbmeta_system (8.2 kB)      [===================================================================================================================] 100 %
vbmeta_vendor (4.1 kB)      [===================================================================================================================] 100 %
vendor (693 MB)             [===================================================================================================================] 100 %
vendor_boot (67 MB)         [===================================================================================================================] 100 %
vendor_dlkm (28 MB)         [===================================================================================================================] 100 %
vendor_kernel_boot (67 MB)  [===================================================================================================================] 100 %
go run *.go payload.bin  587.89s user 2428.69s system 248% cpu 20:12.19 total
```

As you can see, at the time the pure Go implementation was about 6~ times slower than the C implementation.

### 2026 update

That benchmark used `ulikunitz/xz` and `valyala/gozstd`. Install operations are now
scheduled across all partitions, and the opt-in pure Go build uses
`github.com/go-compressions/xz` with `github.com/klauspost/compress/zstd`. On a
32-thread AMD Ryzen (Windows, Go 1.27, `GOAMD64=v3`), measured with a
`-tags pdgbench` build and `-q -discard -c 32` on a large OTA payload:

| Build | Wall time |
| --- | --- |
| cgo (default) | 8.08s |
| pure Go (`CGO_ENABLED=0 -tags "pdgbench purego"`, developer build only) | 15.70s |

The gap is now roughly 2x instead of 6x. Pure Go is kept as an opt-in developer
build for debugging and static linking; release artifacts stay on cgo. `GOAMD64=v4`
is likewise available for local builds only, and offers no gain on CPUs without
AVX-512.

## Sources

https://android.googlesource.com/platform/system/update_engine/+/master/update_metadata.proto

## License

This source code is licensed under the Apache License 2.0 as described in the LICENSE file.
