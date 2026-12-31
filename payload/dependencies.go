package payload

import (
	"sort"

	"github.com/ssut/payload-dumper-go/chromeos_update_engine"
)

type writtenSpan struct {
	start uint64
	end   uint64
	level int
	task  *scheduledTask
}

// wireOperationDependencies orders operations that share destination blocks
// while leaving disjoint operations free to run in parallel.
//
// Source extents are read from the immutable source image, so they cannot be
// modified by any operation; only destination overlaps create dependencies.
// Operations are visited in manifest order, preserving the sequential
// semantics of update_engine. Each operation depends only on the conflicting
// operations at the immediately preceding level (transitive reduction).
func wireOperationDependencies(ops []*chromeos_update_engine.InstallOperation, tasks []*scheduledTask) {
	var written []writtenSpan
	for i, op := range ops {
		spans := dstSpans(op)
		maxLevel := -1
		for _, span := range spans {
			lo, hi := overlappingSpans(written, span.start, span.end)
			for _, w := range written[lo:hi] {
				if w.level > maxLevel {
					maxLevel = w.level
				}
			}
		}
		level := maxLevel + 1
		if maxLevel >= 0 {
			seen := map[*scheduledTask]bool{}
			for _, span := range spans {
				lo, hi := overlappingSpans(written, span.start, span.end)
				for _, w := range written[lo:hi] {
					if w.level == maxLevel && !seen[w.task] {
						seen[w.task] = true
						addDependency(tasks[i], w.task)
					}
				}
			}
		}
		for _, span := range spans {
			ws := writtenSpan{start: span.start, end: span.end, level: level, task: tasks[i]}
			if len(written) == 0 || ws.start >= written[len(written)-1].start {
				written = append(written, ws)
			} else {
				pos := sort.Search(len(written), func(j int) bool { return written[j].start >= ws.start })
				written = append(written, writtenSpan{})
				copy(written[pos+1:], written[pos:])
				written[pos] = ws
			}
		}
	}
}

type blockSpan struct {
	start uint64
	end   uint64
}

func dstSpans(op *chromeos_update_engine.InstallOperation) []blockSpan {
	var spans []blockSpan
	for _, e := range op.GetDstExtents() {
		if e.GetNumBlocks() == 0 || e.GetStartBlock() == sparseHoleBlock {
			continue
		}
		spans = append(spans, blockSpan{start: e.GetStartBlock(), end: e.GetStartBlock() + e.GetNumBlocks()})
	}
	return spans
}

// overlappingSpans returns the index range of written spans that intersect [start, end).
func overlappingSpans(written []writtenSpan, start, end uint64) (int, int) {
	idx := sort.Search(len(written), func(i int) bool { return written[i].start >= start })
	lo := idx
	for lo > 0 && written[lo-1].end > start {
		lo--
	}
	hi := idx
	for hi < len(written) && written[hi].start < end {
		hi++
	}
	return lo, hi
}
