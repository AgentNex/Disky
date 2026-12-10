package scan

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/AgentNex/Disky/internal/fsinfo"
)

// Options configures a scan.
type Options struct {
	// Roots are the discovered, included roots to traverse.
	Roots []Root
	// Concurrency is the number of directory workers.
	Concurrency int
	// FollowMounts crosses into other mounted filesystems when true.
	FollowMounts bool
	// Exclude holds base-name glob patterns that are skipped.
	Exclude []string
	// MaxNodes caps retained index entries.
	MaxNodes int
}

// Progress is a point-in-time scan snapshot delivered to the UI.
type Progress struct {
	Files      int64
	Dirs       int64
	Symlinks   int64
	Size       int64
	Errors     int64
	Skipped    int64
	Current    string
	Elapsed    time.Duration
	Complete   bool
	Canceled   bool
	Roots      int
	RootsDone  int
	AllocKnown bool
}

// Scanner traverses roots concurrently and builds an Index.
type Scanner struct {
	opts       Options
	idx        *Index
	progressCh chan Progress

	currentMu sync.RWMutex
	current   string
	issues    int64
	skipped   int64
	rootsDone int32
	canceled  atomic.Bool
	allocSeen atomic.Bool
	started   time.Time

	mu   sync.Mutex
	once sync.Once
}

// New creates a scanner and its (initially empty) index.
func New(opts Options) *Scanner {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 4
	}
	if opts.Concurrency > 32 {
		opts.Concurrency = 32
	}
	return &Scanner{
		opts:       opts,
		idx:        NewIndex(opts.MaxNodes),
		progressCh: make(chan Progress, 8),
	}
}

// Index exposes the live index. It is safe to read while the scan is running.
func (s *Scanner) Index() *Index { return s.idx }

// Progress returns snapshots while the scan runs. The channel closes when the
// scan ends.
func (s *Scanner) Progress() <-chan Progress { return s.progressCh }

// dirTask is one directory to read.
type dirTask struct {
	id     NodeID
	path   string
	dev    uint64
	root   int16
	isRoot bool
}

// queue is a dynamically sized work queue that closes when no work remains.
type queue struct {
	mu       sync.Mutex
	cond     *sync.Cond
	tasks    []dirTask
	inflight int
	closed   bool
}

func newQueue() *queue {
	q := &queue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *queue) push(t dirTask) {
	q.mu.Lock()
	q.tasks = append(q.tasks, t)
	q.inflight++
	q.cond.Signal()
	q.mu.Unlock()
}

func (q *queue) pop() (dirTask, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.tasks) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.tasks) == 0 {
		return dirTask{}, false
	}
	t := q.tasks[len(q.tasks)-1]
	q.tasks = q.tasks[:len(q.tasks)-1]
	return t, true
}

func (q *queue) done() {
	q.mu.Lock()
	q.inflight--
	if q.inflight == 0 && !q.closed {
		q.closed = true
		q.cond.Broadcast()
	}
	q.mu.Unlock()
}

// Run performs the scan and blocks until it finishes or ctx is canceled.
func (s *Scanner) Run(ctx context.Context) Stats {
	s.started = time.Now()

	if len(s.opts.Roots) == 0 {
		stats := Stats{Complete: true, Roots: 0}
		s.send(Progress{Complete: true})
		close(s.progressCh)
		return stats
	}

	q := newQueue()
	rootIDs := make([]NodeID, 0, len(s.opts.Roots))
	rootDevs := make(map[NodeID]uint64, len(s.opts.Roots))
	for _, root := range s.opts.Roots {
		id := s.idx.addRoot(root)
		rootIDs = append(rootIDs, id)
		if fi, err := os.Stat(root.Path); err == nil {
			dev, _ := fsinfo.DeviceOf(fi)
			rootDevs[id] = dev
		}
		if info, err := fsinfo.Stat(root.Path); err == nil {
			s.idx.seedRoot(id, info)
		}
	}

	for _, id := range rootIDs {
		node, ok := s.idx.Node(id)
		if !ok {
			continue
		}
		q.push(dirTask{id: id, path: node.Name, dev: rootDevs[id], root: node.Root, isRoot: true})
	}

	var wg sync.WaitGroup
	workers := s.opts.Concurrency
	if workers > len(rootIDs) && workers > 2 {
		workers = 2 + len(rootIDs)
	}
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.worker(ctx, q)
		}()
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			stats := s.finalStats(ctx)
			s.send(Progress{
				Files: stats.Files, Dirs: stats.Dirs, Symlinks: stats.Symlinks,
				Size: stats.Size, Errors: stats.Errors, Skipped: stats.Skipped,
				Elapsed: stats.Elapsed, Complete: stats.Complete, Canceled: stats.Canceled,
				Roots: stats.Roots, RootsDone: int(atomic.LoadInt32(&s.rootsDone)),
				AllocKnown: s.idx.AllocAvailable(),
			})
			close(s.progressCh)
			return stats
		case <-ticker.C:
			s.emit(false)
		case <-ctx.Done():
			s.canceled.Store(true)
			s.emit(false)
			// Workers observe ctx and drain the queue; wait for them so no
			// goroutine keeps touching the index after Run returns.
			wg.Wait()
			stats := s.finalStats(ctx)
			s.send(Progress{
				Files: stats.Files, Dirs: stats.Dirs, Symlinks: stats.Symlinks,
				Size: stats.Size, Errors: stats.Errors, Skipped: stats.Skipped,
				Elapsed: stats.Elapsed, Complete: false, Canceled: true,
				Roots: stats.Roots, RootsDone: int(atomic.LoadInt32(&s.rootsDone)),
				AllocKnown: s.idx.AllocAvailable(),
			})
			close(s.progressCh)
			return stats
		}
	}
}

func (s *Scanner) finalStats(ctx context.Context) Stats {
	totals := s.idx.Totals()
	stats := Stats{
		Files: totals.Files, Dirs: totals.Dirs, Symlinks: totals.Symlinks,
		Other: totals.Other, Errors: totals.Errors, Skipped: totals.Skipped,
		Size: totals.Size, Apparent: totals.Apparent,
		Elapsed: time.Since(s.started), Complete: ctx.Err() == nil,
		Canceled: ctx.Err() != nil, Truncated: totals.Truncated,
		Roots: totals.Roots,
	}
	if stats.Canceled {
		stats.Complete = false
	}
	return stats
}

func (s *Scanner) emit(complete bool) {
	totals := s.idx.Totals()
	s.currentMu.RLock()
	current := s.current
	s.currentMu.RUnlock()
	p := Progress{
		Files: totals.Files, Dirs: totals.Dirs, Symlinks: totals.Symlinks,
		Size: totals.Size, Errors: totals.Errors, Skipped: totals.Skipped,
		Current: current, Elapsed: time.Since(s.started), Complete: complete,
		Canceled: s.canceled.Load(), Roots: totals.Roots,
		RootsDone: int(atomic.LoadInt32(&s.rootsDone)), AllocKnown: s.idx.AllocAvailable(),
	}
	s.send(p)
}

func (s *Scanner) send(p Progress) {
	select {
	case s.progressCh <- p:
	default:
		// UI is behind; skip this snapshot rather than blocking the scan.
	}
}

func (s *Scanner) worker(ctx context.Context, q *queue) {
	for {
		task, ok := q.pop()
		if !ok {
			return
		}
		if ctx.Err() != nil {
			q.done()
			continue
		}
		s.processDir(ctx, q, task)
		q.done()
	}
}

func (s *Scanner) processDir(ctx context.Context, q *queue, task dirTask) {
	s.currentMu.Lock()
	s.current = task.path
	s.currentMu.Unlock()

	f, err := os.Open(task.path)
	if err != nil {
		s.recordIssue(task, "open", err)
		s.idx.markFlag(task.id, FlagUnreadable)
		s.completeSelf(task.id)
		return
	}
	entries, readErr := f.ReadDir(-1)
	closeErr := f.Close()
	if readErr != nil {
		s.recordIssue(task, "read", readErr)
		s.idx.markFlag(task.id, FlagUnreadable)
	}
	if closeErr != nil {
		s.recordIssue(task, "close", closeErr)
	}

	for _, entry := range entries {
		if ctx.Err() != nil || s.canceled.Load() {
			break
		}
		name := entry.Name()
		if s.excluded(name) {
			atomic.AddInt64(&s.skipped, 1)
			s.idx.addSkipped()
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				atomic.AddInt64(&s.skipped, 1)
				s.idx.addSkipped()
			} else {
				s.recordIssue(task, "stat", err)
			}
			continue
		}
		kind := KindOf(info.Mode())
		fi := fsinfo.FromFileInfo(filepath.Join(task.path, name), info)
		disk := fi.DiskSize()

		switch kind {
		case KindDir:
			dev, _ := fsinfo.DeviceOf(info)
			mount := !s.opts.FollowMounts && task.dev != 0 && dev != 0 && dev != task.dev
			flags := uint8(0)
			if mount {
				flags |= FlagMountPoint
			}
			id, ok := s.idx.addChild(task.id, name, kind, disk, fi.Size, fi.ModTime.Unix(), flags, fi.AllocKnown)
			if !ok {
				s.idx.markFlag(task.id, FlagTruncated)
				continue
			}
			if mount {
				// Record the mount point but never cross into it.
				s.completeSelf(id)
				continue
			}
			q.push(dirTask{id: id, path: filepath.Join(task.path, name), dev: dev, root: task.root})
		case KindSymlink:
			s.idx.addFile(task.id, name, kind, disk, fi.Size, fi.ModTime.Unix(), fi.AllocKnown)
		case KindFile:
			s.idx.addFile(task.id, name, kind, disk, fi.Size, fi.ModTime.Unix(), fi.AllocKnown)
		default:
			s.idx.addFile(task.id, name, kind, fi.Size, fi.Size, fi.ModTime.Unix(), fi.AllocKnown)
		}
	}

	s.completeSelf(task.id)
}

// completeSelf marks a directory's own traversal as finished and propagates
// sizes upward when all of its children are finished too.
func (s *Scanner) completeSelf(id NodeID) {
	s.idx.mu.Lock()
	defer s.idx.mu.Unlock()
	if id <= 0 || int(id) >= len(s.idx.nodes) {
		return
	}
	s.idx.nodes[id].selfDone = true
	s.propagateLocked(id)
}

func (s *Scanner) propagateLocked(id NodeID) {
	for {
		n := &s.idx.nodes[id]
		if !n.selfDone || n.pending > 0 {
			return
		}
		if n.Kind == KindDir && !n.Has(FlagRoot) {
			s.idx.topDirs.offer(id, n.Size)
		}
		parent := n.Parent
		if parent == 0 {
			if n.Has(FlagRoot) {
				atomic.AddInt32(&s.rootsDone, 1)
			}
			return
		}
		p := &s.idx.nodes[parent]
		p.Size += n.Size
		p.Apparent += n.Apparent
		p.Files += n.Files
		p.Dirs += 1 + n.Dirs
		p.pending--
		if p.pending > 0 || !p.selfDone {
			return
		}
		id = parent
	}
}

func (s *Scanner) excluded(name string) bool {
	for _, pattern := range s.opts.Exclude {
		if ok, _ := filepath.Match(pattern, name); ok {
			return true
		}
	}
	return false
}

func (s *Scanner) recordIssue(task dirTask, op string, err error) {
	atomic.AddInt64(&s.issues, 1)
	s.idx.addIssue(Issue{Path: task.path, Op: op, Err: err.Error(), Fatal: false, RootID: task.id})
}

// KindOf maps a file mode to an index Kind.
func KindOf(mode fs.FileMode) Kind {
	switch {
	case mode.IsDir():
		return KindDir
	case mode&fs.ModeSymlink != 0:
		return KindSymlink
	case mode.IsRegular():
		return KindFile
	default:
		return KindOther
	}
}
