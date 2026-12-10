package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/AgentNex/Disky/internal/config"
	"github.com/AgentNex/Disky/internal/delete"
	"github.com/AgentNex/Disky/internal/format"
	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/scan"
	"github.com/AgentNex/Disky/internal/selection"
)

// Screen identifies the active view.
type Screen int

const (
	// ScreenDashboard summarises the scan.
	ScreenDashboard Screen = iota
	// ScreenBrowser is the main file browser.
	ScreenBrowser
	// ScreenLargest lists the biggest files and directories.
	ScreenLargest
	// ScreenRoots lists discovered storage roots.
	ScreenRoots
	// ScreenIssues lists unreadable paths.
	ScreenIssues
	// ScreenSearch searches the whole scanned index by name.
	ScreenSearch
	// ScreenDetails shows metadata for one entry.
	ScreenDetails
	// ScreenHelp is the shortcut overlay.
	ScreenHelp
	// ScreenReview lists the deletion plan.
	ScreenReview
	// ScreenConfirm asks for deliberate confirmation.
	ScreenConfirm
	// ScreenResult reports deletion outcome.
	ScreenResult
)

// Options seeds the UI.
type Options struct {
	Version    string
	Found      []scan.Root
	Included   []scan.Root
	Config     config.Config
	ScanOpts   scan.Options
	Guard      *fsinfo.Guard
	Reduced    bool
	Units      format.Units
	NoColor    bool
	AllowProt  bool
	Executable string
}

// Model is the Disky application state.
type Model struct {
	version string

	width, height int

	// discovery
	found    []scan.Root
	active   []scan.Root
	scanOpts scan.Options

	// scanning
	scanner  *scan.Scanner
	index    *scan.Index
	cancel   context.CancelFunc
	scanning bool
	scanGen  int
	progress scan.Progress
	stats    scan.Stats
	scanErr  string

	// navigation
	screen     Screen
	prevScreen Screen
	stack      []scan.NodeID
	rows       []scan.Row
	cursor     int
	offset     int
	listHeight int
	sort       scan.SortMode
	reverse    bool
	filter     string
	filtering  bool
	filterIn   string

	// global search
	searchQuery  string
	searchRows   []scan.Row
	searchCursor int
	searchOffset int

	// selection
	sel   *selection.Selection
	multi bool

	// overlays
	details      screenDetails
	largeTab     int
	largeCursor  int
	largeOffset  int
	rootsCursor  int
	issuesScroll int
	helpScroll   int
	reviewCursor int
	reviewOffset int
	pendingPath  string

	// deletion
	guard         *fsinfo.Guard
	plan          delete.Plan
	confirm       *delete.Confirmation
	deleting      bool
	result        delete.Result
	resultNote    string
	allowProt     bool
	strictConfirm bool

	// presentation
	units     format.Units
	reduced   bool
	frame     int
	toast     string
	toastTick int
	started   time.Time
	quit      bool
}

type screenDetails struct {
	row  scan.Row
	path string
}

// Messages.
type progressMsg struct {
	gen int
	p   scan.Progress
}

type scanDoneMsg struct {
	gen   int
	stats scan.Stats
}

type progressClosedMsg struct{ gen int }

type tickMsg time.Time

type deleteDoneMsg struct{ res delete.Result }

// New builds the application model.
func New(opts Options) *Model {
	m := &Model{
		version:       opts.Version,
		found:         opts.Found,
		active:        opts.Included,
		scanOpts:      opts.ScanOpts,
		sel:           selection.New(),
		sort:          scan.SortSize,
		guard:         opts.Guard,
		units:         opts.Units,
		reduced:       opts.Reduced,
		allowProt:     opts.AllowProt,
		strictConfirm: opts.Config.ConfirmStrict,
		screen:        ScreenDashboard,
		width:         80,
		height:        24,
	}
	m.scanOpts.Roots = m.active
	m.started = time.Now()
	return m
}

// Init starts the first scan.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.startScan(m.active, ""), m.tick())
}

func (m *Model) startScan(roots []scan.Root, restore string) tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.scanGen++

	opts := m.scanOpts
	opts.Roots = roots
	opts.Concurrency = m.scanOpts.Concurrency
	if opts.Concurrency <= 0 {
		opts.Concurrency = 6
	}
	sc := scan.New(opts)
	m.scanner = sc
	m.index = sc.Index()
	m.scanning = true
	m.progress = scan.Progress{}
	m.stats = scan.Stats{}
	m.scanErr = ""
	m.active = roots
	m.pendingPath = restore
	m.rows = nil
	m.cursor, m.offset = 0, 0
	m.stack = nil
	m.screen = ScreenDashboard

	gen := m.scanGen
	return tea.Batch(runScan(sc, ctx, gen), waitProgress(sc.Progress(), gen))
}

func runScan(sc *scan.Scanner, ctx context.Context, gen int) tea.Cmd {
	return func() tea.Msg {
		return scanDoneMsg{gen: gen, stats: sc.Run(ctx)}
	}
}

func waitProgress(ch <-chan scan.Progress, gen int) tea.Cmd {
	return func() tea.Msg {
		p, ok := <-ch
		if !ok {
			return progressClosedMsg{gen: gen}
		}
		return progressMsg{gen: gen, p: p}
	}
}

func (m *Model) tick() tea.Cmd {
	return tea.Tick(130*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.width < 20 {
			m.width = 20
		}
		if m.height < 8 {
			m.height = 8
		}
		return m, nil

	case progressMsg:
		if msg.gen != m.scanGen {
			return m, nil
		}
		m.progress = msg.p
		m.ensureNavigation()
		if m.scanning && m.frame%3 == 0 {
			m.refreshRows()
		}
		return m, waitProgress(m.scanner.Progress(), msg.gen)

	case progressClosedMsg:
		return m, nil

	case scanDoneMsg:
		if msg.gen != m.scanGen {
			return m, nil
		}
		m.scanning = false
		m.stats = msg.stats
		m.progress.Complete = msg.stats.Complete
		m.progress.Canceled = msg.stats.Canceled
		m.ensureNavigation()
		m.restorePath()
		m.refreshRows()
		if msg.stats.Roots == 0 {
			m.scanErr = "no readable storage roots were found"
		} else if msg.stats.Errors > 0 {
			m.scanErr = fmt.Sprintf("scan finished with %d unreadable path(s) — see issues", msg.stats.Errors)
		}
		return m, nil

	case tickMsg:
		m.frame++
		if m.toastTick > 0 {
			m.toastTick--
			if m.toastTick == 0 {
				m.toast = ""
			}
		}
		if m.scanning || m.toastTick > 0 {
			return m, m.tick()
		}
		return m, nil

	case deleteDoneMsg:
		m.deleting = false
		m.result = msg.res
		m.sel.Clear()
		m.plan = delete.Plan{}
		m.confirm = nil
		m.prevScreen = m.screen
		m.screen = ScreenResult
		m.resultNote = "space totals refresh with the rescan"
		m.toast = fmt.Sprintf("deleted %d · %s", msg.res.Deleted, format.Size(msg.res.Freed, m.units))
		m.toastTick = 12
		cmd := m.startScan(m.active, "")
		m.screen = ScreenResult
		return m, cmd

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// quitCmd cancels any running scan and quits.
func (m *Model) quitCmd() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	return tea.Quit
}

func (m *Model) notify(text string) {
	m.toast = text
	m.toastTick = 14
}

// ensureNavigation selects the first root once the index knows it.
func (m *Model) ensureNavigation() {
	if len(m.stack) > 0 {
		return
	}
	roots := m.index.RootIDs()
	if len(roots) == 0 {
		return
	}
	m.stack = []scan.NodeID{roots[0]}
	m.refreshRows()
}

// currentDir returns the node id of the directory being browsed.
func (m *Model) currentDir() (scan.NodeID, bool) {
	if len(m.stack) == 0 {
		return 0, false
	}
	return m.stack[len(m.stack)-1], true
}

// currentPath returns the absolute path being browsed.
func (m *Model) currentPath() string {
	if id, ok := m.currentDir(); ok {
		return m.index.Path(id)
	}
	return ""
}

func (m *Model) refreshRows() {
	id, ok := m.currentDir()
	if !ok {
		m.rows = nil
		m.clampCursor()
		return
	}
	rows := m.index.Children(id, m.sort, m.reverse)
	if m.filter != "" {
		needle := strings.ToLower(m.filter)
		filtered := rows[:0]
		for _, r := range rows {
			if strings.Contains(strings.ToLower(r.Name), needle) {
				filtered = append(filtered, r)
			}
		}
		rows = filtered
	}
	m.rows = rows
	m.clampCursor()
}

func (m *Model) clampCursor() {
	if len(m.rows) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	h := m.browserHeight()
	if h < 1 {
		h = 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) moveCursor(delta int) {
	m.cursor += delta
	m.clampCursor()
}

func (m *Model) focusedRow() (scan.Row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return scan.Row{}, false
	}
	return m.rows[m.cursor], true
}

func (m *Model) rowPath(r scan.Row) string { return m.index.Path(r.ID) }

func (m *Model) itemFor(r scan.Row) selection.Item {
	return selection.Item{
		Path:  m.rowPath(r),
		Size:  r.Size,
		IsDir: r.Kind == scan.KindDir,
		Items: int64(r.Items()),
	}
}

func (m *Model) toggleFocused() {
	r, ok := m.focusedRow()
	if !ok {
		return
	}
	item := m.itemFor(r)
	if m.sel.Toggle(item) {
		m.notify("selected " + r.Name)
	} else {
		m.notify("deselected " + r.Name)
	}
}

func (m *Model) selectAllVisible() {
	added := 0
	for _, r := range m.rows {
		if !m.sel.Has(m.rowPath(r)) {
			m.sel.Add(m.itemFor(r))
			added++
		}
	}
	m.notify(fmt.Sprintf("selected %d more · %d total", added, m.sel.Len()))
}

// restorePath returns to the directory browsed before a rescan when it still
// exists in the new index.
func (m *Model) restorePath() {
	if m.pendingPath == "" {
		return
	}
	target := m.pendingPath
	m.pendingPath = ""
	if m.navigateToPath(target) {
		return
	}
	m.ensureNavigation()
}

func (m *Model) navigateToPath(path string) bool {
	path = filepath.Clean(path)
	roots := m.index.RootIDs()
	for _, rid := range roots {
		rootPath := m.index.Path(rid)
		if path == rootPath {
			m.stack = []scan.NodeID{rid}
			m.cursor, m.offset = 0, 0
			m.refreshRows()
			return true
		}
		if !fsinfo.IsWithin(rootPath, path) {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, rootPath), string(filepath.Separator))
		stack := []scan.NodeID{rid}
		cur := rid
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			if part == "" {
				continue
			}
			child, ok := m.index.FindChild(cur, part)
			if !ok || child.Kind != scan.KindDir {
				return false
			}
			cur = child.ID
			stack = append(stack, cur)
		}
		m.stack = stack
		m.cursor, m.offset = 0, 0
		m.refreshRows()
		return true
	}
	return false
}

// guardFor returns the deletion guard, building one only when the CLI did not
// supply it (tests and embedded use).
func (m *Model) guardFor() *fsinfo.Guard {
	if m.guard != nil {
		return m.guard
	}
	var roots []string
	for _, r := range m.active {
		roots = append(roots, r.Path)
	}
	var protected []string
	if prefix := os.Getenv("PREFIX"); prefix != "" {
		protected = append(protected, prefix)
	}
	return fsinfo.NewGuard(roots, protected, []string{fsinfo.ExecutablePath()}, m.allowProt)
}

// selfExecutable is used to protect the running binary.
func (m *Model) selfExecutable() string { return fsinfo.ExecutablePath() }
