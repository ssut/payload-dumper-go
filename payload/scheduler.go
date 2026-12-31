package payload

import (
	"context"
	"sync/atomic"

	"golang.org/x/sync/errgroup"
)

// scheduledTask is a unit of work in the extraction DAG. A task runs only
// after all of its prerequisites have completed successfully.
type scheduledTask struct {
	run  func(context.Context) error
	deps atomic.Int32
	next []*scheduledTask
}

// taskGraph schedules independent operations across all partitions on a
// single bounded worker pool. Unlike partition-level concurrency, a large
// partition with thousands of operations can occupy every worker.
type taskGraph struct {
	tasks     []*scheduledTask
	remaining atomic.Int64
}

func (g *taskGraph) add(run func(context.Context) error, prerequisites ...*scheduledTask) *scheduledTask {
	t := &scheduledTask{run: run}
	t.deps.Store(int32(len(prerequisites)))
	for _, prereq := range prerequisites {
		prereq.next = append(prereq.next, t)
	}
	g.tasks = append(g.tasks, t)
	g.remaining.Add(1)
	return t
}

// addDependency wires an edge prereq -> t after both tasks have been created.
func addDependency(t, prereq *scheduledTask) {
	t.deps.Add(1)
	prereq.next = append(prereq.next, t)
}

func (g *taskGraph) run(ctx context.Context, workers int) error {
	ready := make(chan *scheduledTask, len(g.tasks))
	for _, t := range g.tasks {
		if t.deps.Load() == 0 {
			ready <- t
		}
	}

	eg, ctx := errgroup.WithContext(ctx)
	for i := 0; i < workers; i++ {
		eg.Go(func() error {
			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case t, ok := <-ready:
					if !ok {
						return nil
					}
					if err := t.run(ctx); err != nil {
						return err
					}
					for _, n := range t.next {
						if n.deps.Add(-1) == 0 {
							ready <- n
						}
					}
					if g.remaining.Add(-1) == 0 {
						close(ready)
					}
				}
			}
		})
	}
	return eg.Wait()
}
