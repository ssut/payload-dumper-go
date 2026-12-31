//go:build !pdgbench

package cmd

import "context"

// Benchmark-only hooks are compiled out of default builds.
func registerBenchFlags() {}

func benchDiscardEnabled() bool { return false }

func withBenchDiscard(ctx context.Context, _ bool) context.Context { return ctx }
