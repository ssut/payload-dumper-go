package payload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"

	"github.com/ssut/payload-dumper-go/chromeos_update_engine"
)

type ExtractOptions struct {
	OutputDir   string
	Partitions  []string
	Concurrency int
	SourceDir   string
	SkipVerify  bool
	NoFEC       bool
	Logger      *slog.Logger
	OnProgress  ProgressFunc

	fecBatchRounds int
}

func (p *Payload) Extract(ctx context.Context, opts ExtractOptions) error {
	logger := opts.Logger
	if logger == nil {
		logger = p.logger
	}
	selected, err := p.selectPartitions(opts.Partitions)
	if err != nil {
		return err
	}
	if err := checkSupported(selected); err != nil {
		return err
	}
	if err := checkSourceAvailable(selected, opts.SourceDir); err != nil {
		return err
	}
	discard := benchDiscardRequested(ctx)
	if discard {
		// No bytes are retained, so FEC generation and output hash verification
		// would only waste CPU and fail on zero-filled reads.
		opts.NoFEC = true
		opts.SkipVerify = true
	} else if opts.OutputDir != "" {
		if err := os.MkdirAll(opts.OutputDir, 0o755); err != nil {
			return fmt.Errorf("payload: creating output directory: %w", err)
		}
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = runtime.NumCPU()
	}
	logger.Info("starting extraction",
		slog.Int("partitions", len(selected)),
		slog.Int("concurrency", concurrency),
		slog.Bool("delta", p.IsDelta()),
		slog.Uint64("minor_version", uint64(p.MinorVersion())),
	)

	sem := semaphore.NewWeighted(int64(concurrency))
	graph := &taskGraph{}
	states := make([]*partitionState, 0, len(selected))
	for _, part := range selected {
		outPath := ""
		if !discard {
			outPath = filepath.Join(opts.OutputDir, part.GetPartitionName()+".img")
		}
		st := &partitionState{
			p:          p,
			part:       part,
			name:       part.GetPartitionName(),
			outPath:    outPath,
			opts:       opts,
			logger:     logger,
			sem:        sem,
			workers:    concurrency,
			totalOps:   len(part.GetOperations()),
		}
		states = append(states, st)

		init := graph.add(st.init)
		ops := part.GetOperations()
		opTasks := make([]*scheduledTask, len(ops))
		for i, op := range ops {
			i, op := i, op
			opTasks[i] = graph.add(func(context.Context) error {
				return st.runOp(i, op)
			}, init)
		}
		wireOperationDependencies(ops, opTasks)

		prereqs := make([]*scheduledTask, 0, len(opTasks)+1)
		prereqs = append(prereqs, init)
		prereqs = append(prereqs, opTasks...)
		graph.add(st.finalize, prereqs...)
	}

	err = graph.run(ctx, concurrency)
	if err != nil {
		for _, st := range states {
			if !st.finished.Load() {
				st.cleanup()
			}
		}
	}
	return err
}

type partitionState struct {
	p        *Payload
	part     *chromeos_update_engine.PartitionUpdate
	name     string
	outPath  string
	opts     ExtractOptions
	logger   *slog.Logger
	sem      *semaphore.Weighted
	workers  int
	totalOps int

	mu        sync.Mutex
	completed int
	x         *partitionExtractor
	started   time.Time
	finished  atomic.Bool
	closeOnce sync.Once
}

func (s *partitionState) report(completed int, done bool, phase string, phaseDone, phaseTotal int, failure error) {
	if s.opts.OnProgress == nil {
		return
	}
	s.opts.OnProgress(ProgressEvent{
		Partition:      s.name,
		TotalOps:       s.totalOps,
		CompletedOps:   completed,
		Phase:          phase,
		PhaseCompleted: phaseDone,
		PhaseTotal:     phaseTotal,
		Done:           done,
		Err:            failure,
	})
}

func (s *partitionState) init(ctx context.Context) error {
	s.started = time.Now()
	s.logger.Info("extracting partition",
		slog.String("partition", s.name),
		slog.Int("operations", s.totalOps),
		slog.Bool("needs_source", partitionNeedsSource(s.part)),
	)
	s.mu.Lock()
	s.report(0, false, "", 0, 0, nil)
	s.mu.Unlock()

	var src *sourceImage
	if partitionNeedsSource(s.part) {
		var err error
		src, err = openSourceImage(s.opts.SourceDir, s.part, s.opts.SkipVerify, s.logger)
		if err != nil {
			return err
		}
	}

	out, err := openOutput(ctx, s.outPath, s.part.GetNewPartitionInfo().GetSize())
	if err != nil {
		src.Close()
		return err
	}
	if src != nil {
		if err = copySourceFallthrough(out, src, s.part, s.p.blockSize, s.logger); err != nil {
			out.Close()
			src.Close()
			return err
		}
	}
	s.mu.Lock()
	s.x = &partitionExtractor{p: s.p, name: s.name, out: out, src: src, skipVerify: s.opts.SkipVerify}
	s.mu.Unlock()
	return nil
}

func (s *partitionState) runOp(i int, op *chromeos_update_engine.InstallOperation) error {
	if err := s.x.runOp(i, op); err != nil {
		return err
	}
	s.mu.Lock()
	s.completed++
	s.report(s.completed, false, "", 0, 0, nil)
	s.mu.Unlock()
	return nil
}

func (s *partitionState) finalize(ctx context.Context) error {
	var fecSkipped bool
	var err error
	fecSkipped, err = writeVerity(ctx, s.x.out, s.part, s.p.blockSize, verityOptions{
		sem:         s.sem,
		workers:     s.workers,
		batchRounds: s.opts.fecBatchRounds,
		noFEC:       s.opts.NoFEC,
		progress: func(done, total int) {
			s.mu.Lock()
			s.report(s.totalOps, false, PhaseFEC, done, total, nil)
			s.mu.Unlock()
		},
	}, s.logger)
	if err != nil {
		return err
	}
	if err = s.p.verifyOutput(s.x.out, s.part, s.opts.SkipVerify || fecSkipped, s.logger); err != nil {
		return err
	}
	displayPath := s.outPath
	if displayPath == "" {
		displayPath = "(discard)"
	}
	s.logger.Info("partition extracted",
		slog.String("partition", s.name),
		slog.String("path", displayPath),
		slog.Uint64("bytes", s.part.GetNewPartitionInfo().GetSize()),
		slog.Duration("took", time.Since(s.started)),
	)
	s.mu.Lock()
	s.report(s.totalOps, true, "", 0, 0, nil)
	s.mu.Unlock()
	s.finished.Store(true)
	s.closeFiles()
	return nil
}

func (s *partitionState) closeFiles() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		x := s.x
		s.mu.Unlock()
		if x != nil {
			x.out.Close()
			x.src.Close()
		}
	})
}

func (s *partitionState) cleanup() {
	s.closeFiles()
	if s.outPath == "" {
		return
	}
	if err := os.Remove(s.outPath); err == nil {
		s.logger.Warn("removed incomplete output", slog.String("partition", s.name), slog.String("path", s.outPath))
	}
}

func (p *Payload) selectPartitions(names []string) ([]*chromeos_update_engine.PartitionUpdate, error) {
	all := p.manifest.GetPartitions()
	if len(names) == 0 {
		return all, nil
	}
	byName := make(map[string]*chromeos_update_engine.PartitionUpdate, len(all))
	for _, part := range all {
		byName[part.GetPartitionName()] = part
	}
	var selected []*chromeos_update_engine.PartitionUpdate
	var unknown []string
	for _, name := range names {
		part, ok := byName[name]
		if !ok {
			unknown = append(unknown, name)
			continue
		}
		selected = append(selected, part)
	}
	if len(unknown) > 0 {
		return nil, &UnknownPartitionsError{Names: unknown}
	}
	return selected, nil
}

func checkSupported(parts []*chromeos_update_engine.PartitionUpdate) error {
	unsupported := map[string][]string{}
	for _, part := range parts {
		if ops := partitionUnsupportedOps(part); len(ops) > 0 {
			unsupported[part.GetPartitionName()] = ops
		}
	}
	if len(unsupported) > 0 {
		return &UnsupportedOperationsError{Partitions: unsupported}
	}
	return nil
}

func checkSourceAvailable(parts []*chromeos_update_engine.PartitionUpdate, sourceDir string) error {
	if sourceDir != "" {
		return nil
	}
	var missing []string
	for _, part := range parts {
		if partitionNeedsSource(part) {
			missing = append(missing, part.GetPartitionName())
		}
	}
	if len(missing) > 0 {
		return &MissingSourceError{Partitions: missing}
	}
	return nil
}

func copySourceFallthrough(out outputFile, src *sourceImage, part *chromeos_update_engine.PartitionUpdate, blockSize uint64, logger *slog.Logger) error {
	newSize := int64(part.GetNewPartitionInfo().GetSize())
	if newSize <= 0 {
		return nil
	}
	totalBlocks := (uint64(newSize) + blockSize - 1) / blockSize
	var dst []*chromeos_update_engine.Extent
	for _, op := range part.GetOperations() {
		dst = append(dst, op.GetDstExtents()...)
	}
	gaps := uncoveredRanges(dst, totalBlocks)
	if len(gaps) == 0 {
		return nil
	}
	var copied int64
	for _, gap := range gaps {
		offset := int64(gap.start * blockSize)
		end := int64(gap.end * blockSize)
		if end > newSize {
			end = newSize
		}
		if offset >= src.size {
			continue
		}
		if end > src.size {
			end = src.size
		}
		n, err := io.Copy(io.NewOffsetWriter(out, offset), io.NewSectionReader(src.f, offset, end-offset))
		copied += n
		if err != nil {
			return fmt.Errorf("payload: copying unmodified blocks from source image: %w", err)
		}
	}
	logger.Debug("copied unmodified blocks from source image",
		slog.String("partition", part.GetPartitionName()),
		slog.Int("gap_ranges", len(gaps)),
		slog.Int64("bytes", copied),
	)
	return nil
}

func (p *Payload) verifyOutput(out outputFile, part *chromeos_update_engine.PartitionUpdate, skipVerify bool, logger *slog.Logger) error {
	newInfo := part.GetNewPartitionInfo()
	if skipVerify || len(newInfo.GetHash()) == 0 {
		return nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(out, 0, int64(newInfo.GetSize()))); err != nil {
		return fmt.Errorf("payload: hashing output: %w", err)
	}
	if sum := h.Sum(nil); !hashEqual(sum, newInfo.GetHash()) {
		return &VerificationError{
			Partition: part.GetPartitionName(),
			Subject:   "output image",
			Expected:  hex.EncodeToString(newInfo.GetHash()),
			Actual:    hex.EncodeToString(sum),
		}
	}
	logger.Debug("output hash verified", slog.String("partition", part.GetPartitionName()))
	return nil
}
