//go:build pdgbench

package payload

import (
	"context"
	"fmt"
	"io"
	"os"
)

// outputFile is the minimal file interface required by the extraction
// pipeline. Benchmark builds can substitute a discard implementation.
type outputFile interface {
	io.WriterAt
	io.ReaderAt
	Truncate(int64) error
	Close() error
}

type benchDiscardKey struct{}

// WithBenchDiscard enables discard output for the extraction performed under ctx.
// Available only in -tags pdgbench builds.
func WithBenchDiscard(ctx context.Context, enabled bool) context.Context {
	if enabled {
		return context.WithValue(ctx, benchDiscardKey{}, true)
	}
	return ctx
}

func benchDiscardRequested(ctx context.Context) bool {
	v, _ := ctx.Value(benchDiscardKey{}).(bool)
	return v
}

func openOutput(ctx context.Context, path string, size uint64) (outputFile, error) {
	if benchDiscardRequested(ctx) {
		d := &discardOutput{}
		if size > 0 {
			d.Truncate(int64(size))
		}
		return d, nil
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("payload: creating output file: %w", err)
	}
	if size > 0 {
		if err := f.Truncate(int64(size)); err != nil {
			f.Close()
			return nil, fmt.Errorf("payload: sizing output file to %d bytes: %w", size, err)
		}
	}
	return f, nil
}

// discardOutput implements outputFile without allocating or writing any bytes.
type discardOutput struct {
	size int64
}

func (d *discardOutput) WriteAt(p []byte, off int64) (int, error) {
	return len(p), nil
}

func (d *discardOutput) ReadAt(p []byte, off int64) (int, error) {
	if off >= d.size {
		return 0, io.EOF
	}
	n := int64(len(p))
	if rem := d.size - off; n > rem {
		n = rem
	}
	for i := int64(0); i < n; i++ {
		p[i] = 0
	}
	if n < int64(len(p)) {
		return int(n), io.EOF
	}
	return int(n), nil
}

func (d *discardOutput) Truncate(size int64) error {
	d.size = size
	return nil
}

func (d *discardOutput) Close() error { return nil }
