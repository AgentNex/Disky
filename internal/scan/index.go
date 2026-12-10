// Package scan discovers storage roots and builds an in-memory index of the
// filesystem accessible to the process.
package scan

import (
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/AgentNex/Disky/internal/fsinfo"
)

// NodeID addresses a node in the index. 0 is the null id (no parent/sibling).
type NodeID int32

// Kind mirrors fsinfo.Kind but is stored compactly so large trees stay cheap.
type Kind uint8

const (
	KindOther Kind = iota
	KindFile
	KindDir
	KindSymlink
)

func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDir:
		return "dir"
	case KindSymlink:
		return "link"
	default:
		return "other"
	}
}

// Node flags.
const (
	FlagUnreadable uint8 = 1 << iota
	FlagMountPoint
	FlagRoot
	FlagError
	FlagTruncated
)

// Node is one entry in the index. It is intentionally compact: Disky can hold
// hundreds of thousands of these on a phone without exhausting memory.
type Node struct {
	Name        string
	Size        int64 // attributed disk size for the subtree (allocated bytes)
	Apparent    int64 // apparent size for the subtree
	ModTime     int64 // unix seconds, 0 when unknown
	Parent      NodeID
	FirstChild  NodeID
	NextSibling NodeID
	Files       int32 // files in this subtree
	Dirs        int32 // directories in this subtree, excluding self
	Flags       uint8
	Kind        Kind
	Root        int16 // index into Index.Roots, -1 for non-root

	pending  int32 // unfinished child directories (scan bookkeeping)
	selfDone bool  // this directory's own traversal finished
}

// Has reports whether flag is set on the node.
func (n Node) Has(flag uint8) bool { return n.Flags&flag != 0 }

// SortMode selects the browser ordering.
type SortMode int

const (
	// SortSize orders by subtree size, largest first when descending.
	SortSize SortMode = iota
	// SortName orders case-insensitively by name.
	SortName
	// SortCount orders by number of contained items.
	SortCount
	// SortType orders by extension/type label.
	SortType
	// SortModified orders by modification time.
	SortModified
)

func (s SortMode) String() string {
	switch s {
	case SortName:
		return "name"
	case SortCount:
		return "items"
	case SortType:
		return "type"
	case SortModified:
		return "modified"
	default:
		return "size"
	}
}

// Next returns the next sort mode in the cycle.
func (s SortMode) Next() SortMode { return (s + 1) % 5 }

// Row is a detached view of a node, safe to use after the index lock is
// released.
type Row struct {
	ID         NodeID
	Parent     NodeID
	Name       string
	Size       int64
	Apparent   int64
	ModTime    time.Time
	Files      int32
	Dirs       int32
	Kind       Kind
	Flags      uint8
	Root       int16
	LinkTarget string
}

// Has reports whether flag is set.
func (r Row) Has(flag uint8) bool { return r.Flags&flag != 0 }

// Items is the number of entries contained in the subtree.
func (r Row) Items() int32 { return r.Files + r.Dirs }

// Issue records a path Disky could not read or traverse.
type Issue struct {
	Path   string
	Op     string
	Err    string
	Fatal  bool
	RootID NodeID
}

// Stats summarises a scan.
type Stats struct {
	Files     int64
	Dirs      int64
	Symlinks  int64
	Other     int64
	Errors    int64
	Skipped   int64
	Size      int64
	Apparent  int64
	Elapsed   time.Duration
	Complete  bool
	Canceled  bool
	Truncated bool
	Roots     int
}

// Index is a thread-safe tree of directories and files.
type Index struct {
	mu       sync.RWMutex
	nodes    []Node
	roots    []NodeID
	rootMeta []Root
	issues   []Issue
	issueCnt int64
	files    int64
	dirs     int64
	links    int64
	other    int64
	errors   int64
	skipped  int64
	size     int64
	apparent int64
	maxNodes int
	trunc    bool
	topFiles *topList
	topDirs  *topList
	allocOK  bool
}

// NewIndex creates an empty index. maxNodes caps retained entries; when it is
// exceeded, further file entries are aggregated without a node.
func NewIndex(maxNodes int) *Index {
	if maxNodes <= 0 {
		maxNodes = 2_000_000
	}
	return &Index{
		nodes:    make([]Node, 1), // id 0 is the null node
		maxNodes: maxNodes,
		topFiles: newTopList(400),
		topDirs:  newTopList(300),
		allocOK:  true,
	}
}

// SetAllocAvailable records whether the platform reported allocated sizes.
func (ix *Index) SetAllocAvailable(ok bool) {
	ix.mu.Lock()
	ix.allocOK = ok
	ix.mu.Unlock()
}

// AllocAvailable reports whether sizes are allocated rather than apparent.
func (ix *Index) AllocAvailable() bool {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.allocOK
}

func (ix *Index) addRoot(root Root) NodeID {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	id := NodeID(len(ix.nodes))
	ix.nodes = append(ix.nodes, Node{
		Name:   root.Path,
		Parent: 0,
		Kind:   KindDir,
		Root:   int16(len(ix.roots)),
		Flags:  FlagRoot,
	})
	ix.roots = append(ix.roots, id)
	ix.rootMeta = append(ix.rootMeta, root)
	return id
}

// seedRoot records the root directory's own metadata before traversal.
func (ix *Index) seedRoot(id NodeID, info fsinfo.Info) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if id <= 0 || int(id) >= len(ix.nodes) {
		return
	}
	n := &ix.nodes[id]
	n.Size = info.DiskSize()
	n.Apparent = info.Size
	if !info.ModTime.IsZero() {
		n.ModTime = info.ModTime.Unix()
	}
	ix.allocOK = ix.allocOK && info.AllocKnown
	ix.dirs++
	ix.size += n.Size
	ix.apparent += n.Apparent
}

// addChild inserts a directory entry and links it to its parent.
func (ix *Index) addChild(parent NodeID, name string, kind Kind, disk, apparent, mod int64, flags uint8, allocKnown bool) (NodeID, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if parent <= 0 || int(parent) >= len(ix.nodes) {
		return 0, false
	}
	ix.allocOK = ix.allocOK && allocKnown
	if len(ix.nodes) >= ix.maxNodes {
		ix.trunc = true
		p := &ix.nodes[parent]
		p.Size += disk
		p.Apparent += apparent
		p.Flags |= FlagTruncated
		ix.dirs++
		ix.size += disk
		ix.apparent += apparent
		return 0, false
	}
	id := NodeID(len(ix.nodes))
	ix.nodes = append(ix.nodes, Node{
		Name: name, Size: disk, Apparent: apparent, ModTime: mod,
		Parent: parent, Kind: kind, Flags: flags, Root: ix.nodes[parent].Root,
	})
	p := &ix.nodes[parent]
	ix.nodes[id].NextSibling = p.FirstChild
	p.FirstChild = id
	p.pending++
	ix.dirs++
	ix.size += disk
	ix.apparent += apparent
	return id, true
}

// addFile inserts a non-directory entry and adds its size to the parent.
func (ix *Index) addFile(parent NodeID, name string, kind Kind, disk, apparent, mod int64, allocKnown bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if parent <= 0 || int(parent) >= len(ix.nodes) {
		return
	}
	ix.allocOK = ix.allocOK && allocKnown
	p := &ix.nodes[parent]
	p.Size += disk
	p.Apparent += apparent
	p.Files++
	ix.size += disk
	ix.apparent += apparent
	switch kind {
	case KindSymlink:
		ix.links++
	case KindFile:
		ix.files++
	default:
		ix.other++
	}
	if len(ix.nodes) >= ix.maxNodes {
		ix.trunc = true
		p.Flags |= FlagTruncated
		return
	}
	id := NodeID(len(ix.nodes))
	ix.nodes = append(ix.nodes, Node{
		Name: name, Size: disk, Apparent: apparent, ModTime: mod,
		Parent: parent, Kind: kind, Root: ix.nodes[parent].Root,
	})
	p = &ix.nodes[parent]
	ix.nodes[id].NextSibling = p.FirstChild
	p.FirstChild = id
	ix.topFiles.offer(id, disk)
}

// aggregate folds an entry into a parent without creating a node.
func (ix *Index) aggregate(parent NodeID, disk, apparent int64, files int32) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if parent <= 0 || int(parent) >= len(ix.nodes) {
		return
	}
	p := &ix.nodes[parent]
	p.Size += disk
	p.Apparent += apparent
	p.Files += files
	ix.size += disk
	ix.apparent += apparent
}

// markFlag sets a flag on a node.
func (ix *Index) markFlag(id NodeID, flag uint8) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	if id <= 0 || int(id) >= len(ix.nodes) {
		return
	}
	ix.nodes[id].Flags |= flag
}

// addSkipped increments the skipped counter.
func (ix *Index) addSkipped() {
	ix.mu.Lock()
	ix.skipped++
	ix.mu.Unlock()
}

// addIssue records a traversal problem.
func (ix *Index) addIssue(issue Issue) {
	ix.mu.Lock()
	ix.errors++
	ix.issueCnt++
	if len(ix.issues) < 500 {
		ix.issues = append(ix.issues, issue)
	}
	ix.mu.Unlock()
}

// Roots returns the discovered roots in scan order.
func (ix *Index) Roots() []Root {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	out := make([]Root, len(ix.rootMeta))
	copy(out, ix.rootMeta)
	return out
}

// RootIDs returns the root node ids.
func (ix *Index) RootIDs() []NodeID {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	out := make([]NodeID, len(ix.roots))
	copy(out, ix.roots)
	return out
}

// Node returns a copy of the node.
func (ix *Index) Node(id NodeID) (Node, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if id <= 0 || int(id) >= len(ix.nodes) {
		return Node{}, false
	}
	return ix.nodes[id], true
}

// Row returns a detached row for id.
func (ix *Index) Row(id NodeID) (Row, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if id <= 0 || int(id) >= len(ix.nodes) {
		return Row{}, false
	}
	n := ix.nodes[id]
	r := Row{
		ID: id, Parent: n.Parent, Name: n.Name, Size: n.Size, Apparent: n.Apparent,
		Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root,
	}
	if n.ModTime > 0 {
		r.ModTime = time.Unix(n.ModTime, 0)
	}
	return r, true
}

// Path reconstructs the absolute path of a node.
func (ix *Index) Path(id NodeID) string {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.pathLocked(id)
}

func (ix *Index) pathLocked(id NodeID) string {
	if id <= 0 || int(id) >= len(ix.nodes) {
		return ""
	}
	n := ix.nodes[id]
	if n.Has(FlagRoot) || n.Parent == 0 {
		return n.Name
	}
	parts := make([]string, 0, 8)
	cur := id
	for cur > 0 && int(cur) < len(ix.nodes) {
		node := ix.nodes[cur]
		if node.Has(FlagRoot) || node.Parent == 0 {
			base := node.Name
			if len(parts) == 0 {
				return base
			}
			return joinPath(base, reverse(parts))
		}
		parts = append(parts, node.Name)
		cur = node.Parent
	}
	return joinPath("", reverse(parts))
}

func reverse(in []string) []string {
	for i, j := 0, len(in)-1; i < j; i, j = i+1, j-1 {
		in[i], in[j] = in[j], in[i]
	}
	return in
}

func joinPath(base string, parts []string) string {
	if len(parts) == 0 {
		return base
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(base, "/"))
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteByte('/')
		b.WriteString(p)
	}
	if b.Len() == 0 {
		return "/"
	}
	return b.String()
}

// Children returns the rows of a directory ordered by the requested mode.
func (ix *Index) Children(dir NodeID, mode SortMode, reverseOrder bool) []Row {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if dir <= 0 || int(dir) >= len(ix.nodes) {
		return nil
	}
	out := make([]Row, 0, 32)
	for child := ix.nodes[dir].FirstChild; child != 0 && int(child) < len(ix.nodes); child = ix.nodes[child].NextSibling {
		n := ix.nodes[child]
		r := Row{
			ID: child, Parent: n.Parent, Name: n.Name, Size: n.Size, Apparent: n.Apparent,
			Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root,
		}
		if n.ModTime > 0 {
			r.ModTime = time.Unix(n.ModTime, 0)
		}
		out = append(out, r)
	}
	SortRows(out, mode, reverseOrder)
	return out
}

// SortRows orders rows in place. Directories sort before files when ordering by
// name or type; size ordering is pure magnitude so the biggest item is first.
func SortRows(rows []Row, mode SortMode, reverseOrder bool) {
	less := func(a, b Row) bool {
		switch mode {
		case SortName:
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case SortCount:
			if a.Items() != b.Items() {
				return a.Items() > b.Items()
			}
			return a.Size > b.Size
		case SortType:
			at, bt := typeLabel(a.Name, a.Kind), typeLabel(b.Name, b.Kind)
			if at != bt {
				return at < bt
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		case SortModified:
			return a.ModTime.After(b.ModTime)
		default:
			if a.Size != b.Size {
				return a.Size > b.Size
			}
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		// Keep directories grouped above files for name/type orderings only.
		if mode == SortName || mode == SortType {
			ad, bd := a.Kind == KindDir, b.Kind == KindDir
			if ad != bd {
				return ad
			}
		}
		if reverseOrder {
			return less(b, a)
		}
		return less(a, b)
	})
}

// typeLabel returns a short uppercase type tag used by the browser.
func typeLabel(name string, kind Kind) string {
	if kind == KindDir {
		return "DIR"
	}
	if kind == KindSymlink {
		return "LNK"
	}
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 || dot == len(name)-1 {
		return "FILE"
	}
	ext := strings.ToUpper(name[dot+1:])
	if len(ext) > 5 {
		ext = ext[:5]
	}
	return ext
}

// TypeLabel exposes the browser type tag.
func TypeLabel(name string, kind Kind) string { return typeLabel(name, kind) }

// Totals returns aggregate statistics.
func (ix *Index) Totals() Stats {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return Stats{
		Files: ix.files, Dirs: ix.dirs, Symlinks: ix.links, Other: ix.other,
		Errors: ix.errors, Skipped: ix.skipped, Size: ix.size, Apparent: ix.apparent,
		Truncated: ix.trunc, Roots: len(ix.roots),
	}
}

// Issues returns up to limit recorded issues.
func (ix *Index) Issues(limit int) []Issue {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if limit <= 0 || limit > len(ix.issues) {
		limit = len(ix.issues)
	}
	out := make([]Issue, limit)
	copy(out, ix.issues[:limit])
	return out
}

// IssueCount returns the total number of recorded issues.
func (ix *Index) IssueCount() int64 {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.issueCnt
}

// TopFiles returns the largest files seen, largest first.
func (ix *Index) TopFiles() []Row {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.rowsFor(ix.topFiles.sortedIDs())
}

// TopDirs returns the largest completed directories, largest first, excluding
// roots.
func (ix *Index) TopDirs() []Row {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.rowsFor(ix.topDirs.sortedIDs())
}

func (ix *Index) rowsFor(ids []NodeID) []Row {
	out := make([]Row, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || int(id) >= len(ix.nodes) {
			continue
		}
		n := ix.nodes[id]
		if n.Flags&FlagTruncated != 0 {
			continue
		}
		r := Row{
			ID: id, Parent: n.Parent, Name: n.Name, Size: n.Size, Apparent: n.Apparent,
			Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root,
		}
		if n.ModTime > 0 {
			r.ModTime = time.Unix(n.ModTime, 0)
		}
		out = append(out, r)
	}
	return out
}

// SearchDirs returns directories whose name contains query, largest first.
func (ix *Index) SearchDirs(query string, limit int) []Row {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	var hits []Row
	for id := NodeID(1); int(id) < len(ix.nodes); id++ {
		n := ix.nodes[id]
		if n.Kind != KindDir || n.Has(FlagRoot) {
			continue
		}
		if !strings.Contains(strings.ToLower(n.Name), q) {
			continue
		}
		hits = append(hits, Row{ID: id, Parent: n.Parent, Name: n.Name, Size: n.Size, Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root})
		if len(hits) >= limit*8 {
			break
		}
	}
	SortRows(hits, SortSize, false)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// topList maintains the N largest node ids without sorting on every insert.
type topList struct {
	limit int
	ids   []NodeID
	sizes []int64
}

func newTopList(limit int) *topList { return &topList{limit: limit} }

// offer inserts id when it is larger than the smallest retained entry.
func (t *topList) offer(id NodeID, size int64) {
	if size <= 0 {
		return
	}
	if len(t.ids) < t.limit {
		t.ids = append(t.ids, id)
		t.sizes = append(t.sizes, size)
		return
	}
	minIdx := 0
	for i := 1; i < len(t.sizes); i++ {
		if t.sizes[i] < t.sizes[minIdx] {
			minIdx = i
		}
	}
	if size <= t.sizes[minIdx] {
		return
	}
	t.ids[minIdx] = id
	t.sizes[minIdx] = size
}

func (t *topList) sortedIDs() []NodeID {
	idx := make([]int, len(t.ids))
	for i := range idx {
		idx[i] = i
	}
	sort.Slice(idx, func(a, b int) bool { return t.sizes[idx[a]] > t.sizes[idx[b]] })
	out := make([]NodeID, len(idx))
	for i, j := range idx {
		out[i] = t.ids[j]
	}
	return out
}

// FindChild returns the direct child of dir with the given name.
func (ix *Index) FindChild(dir NodeID, name string) (Row, bool) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if dir <= 0 || int(dir) >= len(ix.nodes) {
		return Row{}, false
	}
	for child := ix.nodes[dir].FirstChild; child != 0 && int(child) < len(ix.nodes); child = ix.nodes[child].NextSibling {
		n := ix.nodes[child]
		if n.Name != name {
			continue
		}
		r := Row{ID: child, Parent: n.Parent, Name: n.Name, Size: n.Size, Apparent: n.Apparent,
			Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root}
		if n.ModTime > 0 {
			r.ModTime = time.Unix(n.ModTime, 0)
		}
		return r, true
	}
	return Row{}, false
}

// Search finds files and directories whose name contains query, largest first.
// The scan index is capped, so the result is a best-effort top list rather
// than an exhaustive match set.
func (ix *Index) Search(query string, limit int) []Row {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || limit <= 0 {
		return nil
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	hits := make([]Row, 0, limit*2)
	for id := NodeID(1); int(id) < len(ix.nodes); id++ {
		n := ix.nodes[id]
		if n.Has(FlagRoot) {
			continue
		}
		if !strings.Contains(strings.ToLower(n.Name), q) {
			continue
		}
		r := Row{ID: id, Parent: n.Parent, Name: n.Name, Size: n.Size, Apparent: n.Apparent,
			Files: n.Files, Dirs: n.Dirs, Kind: n.Kind, Flags: n.Flags, Root: n.Root}
		if n.ModTime > 0 {
			r.ModTime = time.Unix(n.ModTime, 0)
		}
		hits = append(hits, r)
		if len(hits) >= limit*8 {
			break
		}
	}
	SortRows(hits, SortSize, false)
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}
