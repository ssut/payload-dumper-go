//go:build purego

package payload

import (
	"compress/bzip2"
	"io"

	purexz "github.com/go-compressions/xz"
	"github.com/klauspost/compress/zstd"
)

type readCloser struct {
	io.Reader
	closeFn func() error
}

func (rc readCloser) Close() error {
	if rc.closeFn != nil {
		return rc.closeFn()
	}
	return nil
}

func newXZReader(r io.Reader) io.ReadCloser {
	zr, err := purexz.NewReader(r)
	if err != nil {
		return readCloser{Reader: errorReader{err: err}}
	}
	return readCloser{Reader: zr}
}

func newBzip2Reader(r io.Reader) io.ReadCloser {
	return readCloser{Reader: bzip2.NewReader(r)}
}

func newZstdReader(r io.Reader) io.ReadCloser {
	zr, err := zstd.NewReader(r)
	if err != nil {
		return readCloser{Reader: errorReader{err: err}}
	}
	return readCloser{Reader: zr, closeFn: func() error {
		zr.Close()
		return nil
	}}
}

type errorReader struct{ err error }

func (e errorReader) Read([]byte) (int, error) { return 0, e.err }
