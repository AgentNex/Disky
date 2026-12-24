package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/AgentNex/Disky/internal/config"
	"github.com/AgentNex/Disky/internal/delete"
	"github.com/AgentNex/Disky/internal/format"
	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/scan"
	"github.com/AgentNex/Disky/internal/selection"
	"github.com/AgentNex/Disky/internal/tui/theme"
)

// fixtureModel scans a temporary tree and returns a ready (non-scanning) model.
func fixtureModel(t *testing.T) (*Model, string) {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"alpha.txt":            strings.Repeat("a", 1200),
		"beta.bin":             strings.Repeat("b", 4096),
		"projects/app/main.go": "package main\n",
		"projects/app/go.mod":  "module x\n",
		"projects/notes.md":    "# notes\n",
		"media/photo.jpg":      strings.Repeat("j", 2048),
		"media/clip.mp4":       strings.Repeat("m", 8192),
		"empty/.keep":          "",
	}
	for name, body := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	roots := scan.Discover(scan.DiscoverOptions{Explicit: []string{root}})
	included := scan.IncludedRoots(roots)
	sc := scan.New(scan.Options{Roots: included, Concurrency: 2})
	stats := sc.Run(context.Background())

	m := New(Options{
		Version:  "test",
		Found:    roots,
		Included: included,
		Config:   config.Default(),
		ScanOpts: scan.Options{Concurrency: 2},
		Guard:    fsinfo.NewGuard([]string{root}, nil, nil, false),
		Units:    format.IEC,
		Reduced:  true,
	})
	m.index = sc.Index()
	m.scanner = sc
	m.scanning = false
	m.stats = stats
	m.progress.Complete = true
	m.ensureNavigation()
	return m, root
}

// assertFrame checks that a rendered frame fills the terminal exactly.
func assertFrame(t *testing.T, m *Model, label string) {
	t.Helper()
	frame := m.render()
	lines := strings.Split(frame, "\n")
	if len(lines) != m.height {
		t.Fatalf("%s: %d lines, want %d (w=%d h=%d)", label, len(lines), m.height, m.width, m.height)
	}
	for i, line := range lines {
		if strings.ContainsRune(line, '\t') {
			t.Fatalf("%s: line %d contains a tab: %q", label, i, line)
		}
		if w := theme.Width(line); w != m.width {
			t.Fatalf("%s: line %d width %d, want %d: %q", label, i, w, m.width, line)
		}
	}
}

func TestRenderAllScreensAllSizes(t *testing.T) {
	m, root := fixtureModel(t)
	sizes := []struct{ w, h int }{
		{24, 10}, {32, 16}, {40, 12}, {60, 20}, {80, 24}, {96, 30}, {132, 40},
	}
	for _, size := range sizes {
		m.width, m.height = size.w, size.h

		m.screen = ScreenDashboard
		assertFrame(t, m, "dashboard")

		m.screen = ScreenBrowser
		m.refreshRows()
		assertFrame(t, m, "browser")

		m.screen = ScreenLargest
		assertFrame(t, m, "largest dirs")
		m.largeTab = 1
		assertFrame(t, m, "largest files")
		m.largeTab = 0

		m.screen = ScreenRoots
		assertFrame(t, m, "roots")

		m.screen = ScreenSearch
		m.searchQuery = "a"
		m.runSearch()
		assertFrame(t, m, "search")
		m.searchQuery = ""
		m.runSearch()
		assertFrame(t, m, "search empty")
		m.screen = ScreenIssues
		assertFrame(t, m, "issues")

		m.screen = ScreenIssues
		assertFrame(t, m, "issues")

		m.screen = ScreenHelp
		assertFrame(t, m, "help")

		// Details needs a focused row.
		rows := m.rows
		if len(rows) > 0 {
			m.details = screenDetails{row: rows[0], path: m.rowPath(rows[0])}
			m.prevScreen = ScreenBrowser
			m.screen = ScreenDetails
			assertFrame(t, m, "details")
		}
	}
	if root == "" {
		t.Fatal("fixture root missing")
	}
}

func TestBrowserNavigationAndSelection(t *testing.T) {
	m, root := fixtureModel(t)
	m.width, m.height = 90, 26
	m.screen = ScreenBrowser
	m.refreshRows()

	if len(m.rows) == 0 {
		t.Fatal("browser has no rows")
	}
	// Rows are size-sorted, so the largest entry should be first.
	if m.rows[0].Size < m.rows[len(m.rows)-1].Size {
		t.Fatalf("rows not sorted by size: %+v", m.rows)
	}

	// Space selects the focused row.
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.sel.Len() != 1 {
		t.Fatalf("space did not select: %d", m.sel.Len())
	}
	// Toggling again deselects.
	m.Update(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if m.sel.Len() != 0 {
		t.Fatalf("space did not deselect: %d", m.sel.Len())
	}
	// Select all visible.
	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.sel.Len() != len(m.rows) {
		t.Fatalf("select all = %d, want %d", m.sel.Len(), len(m.rows))
	}
	// Clear.
	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.sel.Len() != 0 {
		t.Fatal("clear failed")
	}

	// Navigate into a directory and back out.
	for i, r := range m.rows {
		if r.Kind == scan.KindDir {
			m.cursor = i
			break
		}
	}
	before := m.currentPath()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: ""})
	if m.currentPath() == before {
		t.Fatal("enter did not descend into the directory")
	}
	if !strings.HasPrefix(m.currentPath(), root) {
		t.Fatalf("descended outside the fixture: %s", m.currentPath())
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace, Text: ""})
	if m.currentPath() != before {
		t.Fatalf("backspace did not return to %s (got %s)", before, m.currentPath())
	}

	// Sorting cycles and reversing keeps the row count.
	count := len(m.rows)
	m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	if len(m.rows) != count {
		t.Fatal("sort changed the row count")
	}
	if m.sort == scan.SortSize {
		t.Fatal("sort did not change")
	}
	m.Update(tea.KeyPressMsg{Code: 'S', Text: "S"})
	if !m.reverse {
		t.Fatal("reverse did not engage")
	}
}

func TestFilterNarrowsRows(t *testing.T) {
	m, _ := fixtureModel(t)
	m.width, m.height = 90, 26
	m.screen = ScreenBrowser
	m.refreshRows()
	all := len(m.rows)

	m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	if !m.filtering {
		t.Fatal("filter mode did not open")
	}
	for _, r := range "zzzz" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if len(m.rows) != 0 {
		t.Fatalf("nonsense filter matched %d rows", len(m.rows))
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.filtering || m.filter != "" {
		t.Fatal("escape did not leave filter mode")
	}
	if len(m.rows) != all {
		t.Fatal("clearing the filter did not restore the rows")
	}

	m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	for _, r := range "beta" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.filtering {
		t.Fatal("enter did not commit the filter")
	}
	if len(m.rows) != 1 || m.rows[0].Name != "beta.bin" {
		t.Fatalf("filter rows = %+v", m.rows)
	}
}

func TestSearchEverywhere(t *testing.T) {
	m, _ := fixtureModel(t)
	m.width, m.height = 90, 26
	m.screen = ScreenBrowser

	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	if m.screen != ScreenSearch {
		t.Fatalf("screen = %v, want search", m.screen)
	}
	for _, r := range "beta" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	if len(m.searchRows) == 0 {
		t.Fatal("search found nothing")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != ScreenBrowser {
		t.Fatalf("enter did not jump back to the browser")
	}
	if got := m.rows[m.cursor].Name; got != "beta.bin" {
		t.Fatalf("focused %q, want beta.bin", got)
	}
	// Every rendered frame must still fit exactly.
	for _, size := range [][2]int{{90, 26}, {44, 20}, {20, 8}} {
		m.width, m.height = size[0], size[1]
		m.screen = ScreenSearch
		m.searchQuery = "beta"
		m.runSearch()
		assertFrame(t, m, "search")
	}
	m.searchQuery = ""
	m.runSearch()
	assertFrame(t, m, "search empty")
}

func TestReviewAndConfirmFlow(t *testing.T) {
	m, root := fixtureModel(t)
	m.width, m.height = 90, 26
	m.screen = ScreenBrowser
	m.refreshRows()

	// Select one small file and open the review.
	var target scan.Row
	for _, r := range m.rows {
		if r.Kind == scan.KindFile {
			target = r
			break
		}
	}
	if target.Name == "" {
		t.Fatal("no file row")
	}
	m.sel.Add(m.itemFor(target))

	m.screen = ScreenReview
	m.rebuildPlan()
	if m.plan.ValidCount != 1 {
		t.Fatalf("plan valid = %d (%v)", m.plan.ValidCount, m.plan.Targets)
	}
	if m.plan.RequireTyped {
		t.Fatal("a single small file must not require typing")
	}
	assertFrame(t, m, "review")

	m.confirm = newTestConfirmation(m.plan)
	m.screen = ScreenConfirm
	assertFrame(t, m, "confirm")
	if !m.confirm.Ready() {
		t.Fatal("small plan should be ready")
	}

	assertFrame(t, m, "confirm again")

	if _, err := os.Stat(filepath.Join(root, target.Name)); err != nil {
		t.Fatalf("target vanished before delete: %v", err)
	}
}

func TestReviewBlocksProtectedPaths(t *testing.T) {
	m, root := fixtureModel(t)
	m.width, m.height = 80, 24
	// Add a target outside the guard's roots.
	outside := t.TempDir()
	m.sel.Add(selectionItemForTest(filepath.Join(outside, "nope")))
	m.sel.Add(selectionItemForTest(filepath.Join(root, "alpha.txt")))
	m.rebuildPlan()
	if m.plan.ValidCount != 1 || m.plan.InvalidCount != 1 {
		t.Fatalf("plan = %d valid, %d invalid", m.plan.ValidCount, m.plan.InvalidCount)
	}
	m.screen = ScreenReview
	assertFrame(t, m, "review with a blocked target")
}

func TestNarrowTerminalKeepsFooter(t *testing.T) {
	m, _ := fixtureModel(t)
	m.width, m.height = 20, 8
	m.screen = ScreenBrowser
	m.refreshRows()
	assertFrame(t, m, "tiny browser")
	m.screen = ScreenDashboard
	assertFrame(t, m, "tiny dashboard")
}

func TestConfirmDeletesTheReviewedFile(t *testing.T) {
	m, root := fixtureModel(t)
	m.width, m.height = 90, 26
	m.screen = ScreenBrowser
	m.refreshRows()

	target := "beta.bin"
	var row scan.Row
	for _, r := range m.rows {
		if r.Name == target {
			row = r
			break
		}
	}
	if row.Name == "" {
		t.Fatal("target row missing")
	}
	m.sel.Add(m.itemFor(row))
	m.screen = ScreenReview
	m.rebuildPlan()

	// Enter moves to the confirmation screen.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != ScreenConfirm || m.confirm == nil {
		t.Fatalf("enter did not open the confirmation: %v", m.screen)
	}
	// Escape must back out without deleting.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != ScreenReview {
		t.Fatalf("escape left the review: %v", m.screen)
	}
	if _, err := os.Stat(filepath.Join(root, target)); err != nil {
		t.Fatalf("escape deleted the file: %v", err)
	}

	// Confirm and execute the deletion command.
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != ScreenConfirm {
		t.Fatal("review did not reopen the confirmation")
	}
	cmd := m.openDeleteCommand()
	if cmd == nil {
		t.Fatal("no delete command produced")
	}
	msg, ok := cmd().(deleteDoneMsg)
	if !ok {
		t.Fatal("unexpected message type")
	}
	if msg.res.Deleted != 1 || msg.res.Failed != 0 {
		t.Fatalf("delete result = %+v", msg.res)
	}
	if _, err := os.Stat(filepath.Join(root, target)); !os.IsNotExist(err) {
		t.Fatal("file still exists")
	}
	// The result message clears the selection and moves to the result screen.
	m.Update(msg)
	if m.screen != ScreenResult {
		t.Fatalf("result screen not shown: %v", m.screen)
	}
	if m.sel.Len() != 0 {
		t.Fatal("selection was not cleared")
	}
	assertFrame(t, m, "result")
}

func selectionItemForTest(path string) selection.Item {
	return selection.Item{Path: path, Size: 1}
}

func newTestConfirmation(p delete.Plan) *delete.Confirmation {
	return delete.NewConfirmation(p)
}

func TestArrowKeysCycleScreens(t *testing.T) {
	m, _ := fixtureModel(t)
	m.width, m.height = 80, 24
	order := []Screen{ScreenDashboard, ScreenBrowser, ScreenLargest, ScreenRoots, ScreenIssues}

	m.screen = ScreenDashboard
	for i := 1; i <= len(order); i++ {
		m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		want := order[i%len(order)]
		if m.screen != want {
			t.Fatalf("right %d: screen = %v, want %v", i, m.screen, want)
		}
	}
	for i := 1; i <= len(order); i++ {
		m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
		want := order[(len(order)-i)%len(order)]
		if m.screen != want {
			t.Fatalf("left %d: screen = %v, want %v", i, m.screen, want)
		}
	}
}

func TestTicketAdvancesAnimation(t *testing.T) {
	m, _ := fixtureModel(t)
	m.width, m.height = 80, 24
	m.scanning = true
	m.toast = "hello"
	m.toastTick = 1
	m.Update(tickMsg(time.Now()))
	if m.toastTick != 0 || m.toast != "" {
		t.Fatalf("toast did not expire: %q %d", m.toast, m.toastTick)
	}
	if m.frame == 0 {
		t.Fatal("frame counter did not advance")
	}
}
