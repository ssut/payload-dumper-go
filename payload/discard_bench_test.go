//go:build pdgbench

package payload_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ssut/payload-dumper-go/chromeos_update_engine"
	"github.com/ssut/payload-dumper-go/payload"
)

func TestExtractDiscardOutput(t *testing.T) {
	bootNew := concat(block('A'), block('B'), block('C'), block('D'))
	data := buildPayload(t, 0, []partitionSpec{
		{
			name:    "boot",
			newData: bootNew,
			ops: []opSpec{
				{typ: chromeos_update_engine.InstallOperation_REPLACE, data: block('A'), dst: []*chromeos_update_engine.Extent{ext(0, 1)}},
				{typ: chromeos_update_engine.InstallOperation_REPLACE_BZ, data: bz2(t, block('B')), dst: []*chromeos_update_engine.Extent{ext(1, 1)}},
				{typ: chromeos_update_engine.InstallOperation_REPLACE_XZ, data: xzCompress(t, concat(block('C'), block('D'))), dst: []*chromeos_update_engine.Extent{ext(2, 2)}},
			},
		},
	})
	p := openPayload(t, data)
	// Point OutputDir at a path inside a fresh temp dir that must never be created.
	base := t.TempDir()
	missingDir := filepath.Join(base, "should-not-exist")
	var mu sync.Mutex
	done := 0
	ctx := payload.WithBenchDiscard(context.Background(), true)
	err := p.Extract(ctx, payload.ExtractOptions{
		OutputDir: missingDir,
		OnProgress: func(ev payload.ProgressEvent) {
			if ev.Done {
				mu.Lock()
				done++
				mu.Unlock()
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if done != 1 {
		t.Fatalf("expected 1 done event, got %d", done)
	}
	if _, err := os.Stat(missingDir); !os.IsNotExist(err) {
		t.Fatal("discard mode must not create output directory or files")
	}
}
