//go:build !pdgbench

package payload

import (
	"context"
	"fmt"
	"os"
)

// outputFile is the minimal file interface required by the extraction
// pipeline. In default builds it is simply *os.File.
type outputFile = *os.File

// benchDiscardRequested is always false in default builds; benchmark-only
// output handling is compiled exclusively with -tags pdgbench.
func benchDiscardRequested(context.Context) bool { return false }

func openOutput(_ context.Context, path string, size uint64) (outputFile, error) {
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
