//go:build pdgbench

package cmd

import (
	"context"
	"flag"

	"github.com/ssut/payload-dumper-go/payload"
)

var benchDiscard bool

func registerBenchFlags() {
	flag.BoolVar(&benchDiscard, "discard", false, "Discard all output without writing files (benchmark build only; skips FEC and hash verification)")
}

func benchDiscardEnabled() bool { return benchDiscard }

func withBenchDiscard(ctx context.Context, enabled bool) context.Context {
	return payload.WithBenchDiscard(ctx, enabled)
}
