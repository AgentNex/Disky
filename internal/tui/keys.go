package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/AgentNex/Disky/internal/delete"
	"github.com/AgentNex/Disky/internal/format"
	"github.com/AgentNex/Disky/internal/scan"
)

// handleKey routes a key press to the active screen.
func (m *Model) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()

	if key == "ctrl+c" {
		return m, m.quitCmd()
	}

	// Typed text takes precedence in input modes.
	if m.filtering {
		return m.handleFilterKey(k)
	}
	if m.screen == ScreenConfirm {
		return m.handleConfirmKey(k)
	}
	if m.screen == ScreenSearch {
		return m.handleSearchKey(k)
	}

	switch m.screen {
	case ScreenHelp:
		if key == "?" || key == "esc" || key == "q" {
			m.screen = m.prevScreen
			return m, nil
		}
		switch key {
		case "j", "down":
			m.helpScroll++
		case "k", "up":
			m.helpScroll--
		case "pgdown", "space":
			m.helpScroll += 10
		case "pgup":
			m.helpScroll -= 10
		case "g":
			m.helpScroll = 0
		case "G":
			m.helpScroll = 1000
		}
		if m.helpScroll < 0 {
			m.helpScroll = 0
		}
		return m, nil

	case ScreenReview:
		return m.handleReviewKey(k)

	case ScreenResult:
		if key == "q" {
			return m, m.quitCmd()
		}
		m.screen = ScreenBrowser
		return m, nil
	}

	switch key {
	case "?":
		m.prevScreen = m.screen
		m.screen = ScreenHelp
		return m, nil
	case "tab", "right":
		m.cycleScreen(1)
		return m, nil
	case "shift+tab", "left":
		m.cycleScreen(-1)
		return m, nil
	case "q":
		return m, m.quitCmd()
	case "/":
		if m.index != nil && !m.scanning {
			m.openSearch()
			return m, nil
		}
	}

	switch m.screen {
	case ScreenDashboard:
		return m.handleDashboardKey(k)
	case ScreenBrowser:
		return m.handleBrowserKey(k)
	case ScreenLargest:
		return m.handleLargestKey(k)
	case ScreenRoots:
		return m.handleRootsKey(k)
	case ScreenIssues:
		return m.handleIssuesKey(k)
	case ScreenDetails:
		return m.handleDetailsKey(k)
	}
	return m, nil
}

func (m *Model) cycleScreen(dir int) {
	order := []Screen{ScreenDashboard, ScreenBrowser, ScreenLargest, ScreenRoots, ScreenIssues}
	cur := 0
	for i, s := range order {
		if s == m.screen {
			cur = i
			break
		}
	}
	if m.screen == ScreenDetails || m.screen == ScreenReview || m.screen == ScreenConfirm ||
		m.screen == ScreenResult || m.screen == ScreenSearch {
		cur = 1
	}
	next := (cur + dir + len(order)) % len(order)
	m.screen = order[next]
	if m.screen == ScreenBrowser {
		m.refreshRows()
	}
}

func (m *Model) handleDashboardKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "enter", "l":
		m.screen = ScreenBrowser
		m.refreshRows()
	case "g":
		m.screen = ScreenLargest
	case "e":
		m.screen = ScreenIssues
	case "t":
		m.screen = ScreenRoots
	case "r":
		return m, m.rescan(false)
	case "R":
		return m, m.rescan(true)
	}
	return m, nil
}

func (m *Model) handleBrowserKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "pgup":
		m.moveCursor(-m.browserHeight())
	case "space":
		m.toggleFocused()
	case "pgdown":
		m.moveCursor(m.browserHeight())
	case "home", "g":
		if k.String() == "g" {
			m.screen = ScreenLargest
			return m, nil
		}
		m.cursor = 0
		m.clampCursor()
	case "end", "G":
		m.cursor = len(m.rows) - 1
		m.clampCursor()
	case "enter", "l":
		return m, m.openFocused()
	case "backspace", "h":
		return m, m.goParent()
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.refreshRows()
			return m, nil
		}
		m.screen = ScreenDashboard
	case "a":
		m.selectAllVisible()
	case "n":
		m.sel.Clear()
		m.notify("selection cleared")
	case "v":
		m.multi = !m.multi
		if m.multi {
			m.notify("select mode on — space toggles, a selects all")
		} else {
			m.notify("select mode off")
		}
	case "d":
		return m, m.openReview()
	case "/":
		m.openSearch()
	case "f":
		m.filtering = true
		m.filterIn = m.filter
	case "s":
		m.sort = m.sort.Next()
		m.refreshRows()
		m.notify("sort: " + m.sort.String())
	case "S":
		m.reverse = !m.reverse
		m.refreshRows()
		m.notify("reverse: " + boolWord(m.reverse))
	case "i":
		if r, ok := m.focusedRow(); ok {
			m.details = screenDetails{row: r, path: m.rowPath(r)}
			m.prevScreen = ScreenBrowser
			m.screen = ScreenDetails
		}
	case "r":
		return m, m.rescan(false)
	case "R":
		return m, m.rescan(true)
	}
	return m, nil
}

func (m *Model) handleDetailsKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc", "enter", "i", "backspace":
		m.screen = m.prevScreen
		if m.screen == 0 {
			m.screen = ScreenBrowser
		}
	case "space":
		m.ensureFocusSelection(m.details.row)
	case "d":
		if m.sel.Len() > 0 {
			return m, m.openReview()
		}
	}
	return m, nil
}

func (m *Model) handleLargestKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	rows := m.largestRows()
	h := m.bodyHeight() - 3
	if h < 1 {
		h = 1
	}
	switch k.String() {
	case "tab", "l", "right":
		m.largeTab = (m.largeTab + 1) % 2
		m.largeCursor, m.largeOffset = 0, 0
	case "shift+tab", "h", "left":
		m.largeTab = (m.largeTab + 1) % 2
		m.largeCursor, m.largeOffset = 0, 0
	case "up", "k":
		m.largeCursor--
	case "down", "j":
		m.largeCursor++
	case "pgup":
		m.largeCursor -= h
	case "pgdown":
		m.largeCursor += h
	case "esc":
		m.screen = ScreenBrowser
	case "enter":
		if m.largeCursor >= 0 && m.largeCursor < len(rows) {
			row := rows[m.largeCursor]
			if m.navigateToPath(m.index.Path(row.ID)) {
				m.screen = ScreenBrowser
				// Focus the entry itself.
				for i, r := range m.rows {
					if r.ID == row.ID {
						m.cursor = i
						m.clampCursor()
						break
					}
				}
			}
		}
	}
	if m.largeCursor < 0 {
		m.largeCursor = 0
	}
	if m.largeCursor >= len(rows) && len(rows) > 0 {
		m.largeCursor = len(rows) - 1
	}
	if m.largeCursor < m.largeOffset {
		m.largeOffset = m.largeCursor
	}
	if m.largeCursor >= m.largeOffset+h {
		m.largeOffset = m.largeCursor - h + 1
	}
	return m, nil
}

func (m *Model) largestRows() []scan.Row {
	if m.largeTab == 0 {
		return m.rankedDirs(0)
	}
	return m.index.TopFiles()
}

// rankedDirs lists the biggest directories while keeping the list honest:
// a folder is dropped when a bigger listed ancestor already contains it, since
// both rows would describe the same bytes. The ancestor stays and can be
// drilled into, so nothing is hidden — only double-counted.
func (m *Model) rankedDirs(limit int) []scan.Row {
	all := m.index.TopDirs()
	if len(all) == 0 {
		return nil
	}
	out := make([]scan.Row, 0, minInt(len(all), 64))
	kept := make([]string, 0, 64)
	for _, r := range all {
		p := m.index.Path(r.ID)
		if p == "" {
			continue
		}
		nested := false
		if !r.Has(scan.FlagRoot) {
			for _, kp := range kept {
				if hasPathPrefix(p, kp) {
					nested = true
					break
				}
			}
		}
		if nested {
			continue
		}
		out = append(out, r)
		kept = append(kept, p)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// hasPathPrefix reports whether child sits inside parent, not merely beside a
// name that shares a prefix.
func hasPathPrefix(child, parent string) bool {
	if len(child) <= len(parent) {
		return false
	}
	if !strings.HasPrefix(child, parent) {
		return false
	}
	return child[len(parent)] == filepath.Separator
}

func (m *Model) handleRootsKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	perPage := maxInt((m.bodyHeight()-5)/2, 1)
	switch k.String() {
	case "up", "k":
		m.rootsCursor--
	case "down", "j":
		m.rootsCursor++
	case "pgup":
		m.rootsCursor -= perPage
	case "pgdown":
		m.rootsCursor += perPage
	case "home", "g":
		m.rootsCursor = 0
	case "end", "G":
		m.rootsCursor = len(m.found) - 1
	case "enter", "l":
		if m.rootsCursor >= 0 && m.rootsCursor < len(m.found) {
			r := m.found[m.rootsCursor]
			if r.Included() && m.navigateToPath(r.Path) {
				m.screen = ScreenBrowser
				return m, nil
			}
			if r.CoveredBy != "" {
				m.notify("already counted inside " + relativeToRoot(r.CoveredBy))
			} else {
				m.notify(string(r.Status) + " — nothing to open")
			}
		}
	case "esc", "h":
		m.screen = ScreenDashboard
	}
	if m.rootsCursor < 0 {
		m.rootsCursor = 0
	}
	if m.rootsCursor >= len(m.found) && len(m.found) > 0 {
		m.rootsCursor = len(m.found) - 1
	}
	return m, nil
}

func (m *Model) handleIssuesKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	perPage := maxInt((m.bodyHeight()-5)/2, 1)
	switch k.String() {
	case "up", "k":
		m.issuesScroll--
	case "down", "j":
		m.issuesScroll++
	case "pgup":
		m.issuesScroll -= perPage
	case "pgdown":
		m.issuesScroll += perPage
	case "home", "g":
		m.issuesScroll = 0
	case "end", "G":
		m.issuesScroll = int(m.index.IssueCount())
	case "esc", "h":
		m.screen = ScreenDashboard
	}
	if m.issuesScroll < 0 {
		m.issuesScroll = 0
	}
	return m, nil
}

// --- filter ------------------------------------------------------------------

func (m *Model) handleFilterKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.filtering = false
		m.filterIn = ""
		m.filter = ""
		m.refreshRows()
	case "enter":
		m.filtering = false
		m.filter = m.filterIn
		m.refreshRows()
		m.cursor, m.offset = 0, 0
	case "backspace":
		if len(m.filterIn) > 0 {
			r := []rune(m.filterIn)
			m.filterIn = string(r[:len(r)-1])
			m.filter = m.filterIn
			m.refreshRows()
		}
	case "ctrl+u":
		m.filterIn = ""
		m.filter = ""
		m.refreshRows()
	case "up":
		m.filtering = false
		m.moveCursor(-1)
	case "down":
		m.filtering = false
		m.moveCursor(1)
	default:
		if k.Text != "" {
			m.filterIn += k.Text
			m.filter = m.filterIn
			m.refreshRows()
		}
	}
	return m, nil
}

// --- global search -----------------------------------------------------------

func (m *Model) openSearch() {
	m.prevScreen = m.screen
	m.screen = ScreenSearch
	m.searchQuery = ""
	m.searchRows = nil
	m.searchCursor, m.searchOffset = 0, 0
}

func (m *Model) runSearch() {
	if m.index == nil || strings.TrimSpace(m.searchQuery) == "" {
		m.searchRows = nil
		m.searchCursor, m.searchOffset = 0, 0
		return
	}
	m.searchRows = m.index.Search(m.searchQuery, 400)
	m.searchCursor, m.searchOffset = 0, 0
	m.clampSearch()
}

func (m *Model) searchListHeight() int {
	h := m.bodyHeight() - 2
	if h < 1 {
		h = 1
	}
	return h
}

func (m *Model) clampSearch() {
	if len(m.searchRows) == 0 {
		m.searchCursor, m.searchOffset = 0, 0
		return
	}
	if m.searchCursor >= len(m.searchRows) {
		m.searchCursor = len(m.searchRows) - 1
	}
	if m.searchCursor < 0 {
		m.searchCursor = 0
	}
	h := m.searchListHeight()
	if m.searchCursor < m.searchOffset {
		m.searchOffset = m.searchCursor
	}
	if m.searchCursor >= m.searchOffset+h {
		m.searchOffset = m.searchCursor - h + 1
	}
	if m.searchOffset < 0 {
		m.searchOffset = 0
	}
}

func (m *Model) handleSearchKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch k.String() {
	case "esc":
		m.screen = ScreenBrowser
		m.refreshRows()
	case "enter":
		m.jumpToSearchResult()
	case "up":
		m.searchCursor--
		m.clampSearch()
	case "down":
		m.searchCursor++
		m.clampSearch()
	case "pgup":
		m.searchCursor -= m.searchListHeight()
		m.clampSearch()
	case "pgdown":
		m.searchCursor += m.searchListHeight()
		m.clampSearch()
	case "home":
		m.searchCursor = 0
		m.clampSearch()
	case "end":
		m.searchCursor = len(m.searchRows) - 1
		m.clampSearch()
	case "backspace":
		if len(m.searchQuery) > 0 {
			r := []rune(m.searchQuery)
			m.searchQuery = string(r[:len(r)-1])
			m.runSearch()
		}
	case "ctrl+u":
		m.searchQuery = ""
		m.runSearch()
	default:
		if k.Text != "" {
			m.searchQuery += k.Text
			m.runSearch()
		}
	}
	return m, nil
}

// jumpToSearchResult opens the folder that holds the chosen hit and focuses it.
func (m *Model) jumpToSearchResult() {
	if m.searchCursor < 0 || m.searchCursor >= len(m.searchRows) {
		return
	}
	row := m.searchRows[m.searchCursor]
	parent := m.index.Path(row.Parent)
	if parent == "" || !m.navigateToPath(parent) {
		m.notify("that entry is no longer in the index — rescan")
		return
	}
	for i, r := range m.rows {
		if r.ID == row.ID {
			m.cursor = i
			break
		}
	}
	m.clampCursor()
	m.screen = ScreenBrowser
}

// --- review / confirm --------------------------------------------------------

// rebuildPlan revalidates the selection against the guard.
func (m *Model) rebuildPlan() {
	g := m.guardFor()
	items := m.sel.Effective()
	m.plan = delete.BuildPlan(g, items)
	m.plan.Strict = m.strictConfirm
	_, _, overlaps := m.sel.EffectiveTotals()
	m.plan.Overlaps = overlaps
}

func (m *Model) handleReviewKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	listH := m.bodyHeight() - 6
	if listH < 1 {
		listH = 1
	}
	switch k.String() {
	case "esc", "q":
		m.screen = ScreenBrowser
		return m, nil
	case "up", "k":
		m.reviewCursor--
	case "down", "j":
		m.reviewCursor++
	case "pgup":
		m.reviewCursor -= listH
	case "pgdown":
		m.reviewCursor += listH
	case "home", "g":
		m.reviewCursor = 0
	case "end", "G":
		m.reviewCursor = len(m.plan.Targets) - 1
	case "space":
		if m.reviewCursor >= 0 && m.reviewCursor < len(m.plan.Targets) {
			path := m.plan.Targets[m.reviewCursor].Path
			m.sel.Remove(path)
			m.rebuildPlan()
			if len(m.plan.Targets) == 0 {
				m.notify("nothing left to delete")
				m.screen = ScreenBrowser
				return m, nil
			}
		}
	case "enter":
		if m.plan.ValidCount == 0 {
			m.notify("no valid targets — nothing to delete")
			return m, nil
		}
		m.confirm = delete.NewConfirmation(m.plan)
		m.screen = ScreenConfirm
		return m, nil
	}
	if m.reviewCursor < 0 {
		m.reviewCursor = 0
	}
	if m.reviewCursor >= len(m.plan.Targets) && len(m.plan.Targets) > 0 {
		m.reviewCursor = len(m.plan.Targets) - 1
	}
	return m, nil
}

func (m *Model) handleConfirmKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.confirm == nil {
		m.screen = ScreenReview
		return m, nil
	}
	switch k.String() {
	case "esc":
		m.confirm = nil
		m.screen = ScreenReview
	case "enter":
		if m.confirm.Ready() && !m.deleting {
			return m, m.openDeleteCommand()
		}
		if m.confirm.NeedsTyping() {
			m.notify("type " + m.confirm.Phrase() + " first")
		}
	case "backspace":
		m.confirm.Backspace()
	case "space":
		if m.confirm.NeedsTyping() {
			m.confirm.Type(' ')
		}
	default:
		if k.Text != "" && m.confirm.NeedsTyping() {
			for _, r := range k.Text {
				m.confirm.Type(r)
			}
		}
	}
	return m, nil
}

func (m *Model) openDeleteCommand() tea.Cmd {
	if m.confirm == nil || !m.confirm.Ready() {
		return nil
	}
	targets := m.plan.Valid()
	if len(targets) == 0 {
		return nil
	}
	g := m.guardFor()
	m.deleting = true
	return func() tea.Msg {
		return deleteDoneMsg{res: delete.Execute(context.Background(), g, targets)}
	}
}

// openReview builds and shows the deletion review.
func (m *Model) openReview() tea.Cmd {
	if m.sel.Len() == 0 {
		m.notify("nothing selected — space selects, a selects all")
		return nil
	}
	m.rebuildPlan()
	m.reviewCursor, m.reviewOffset = 0, 0
	m.screen = ScreenReview
	return nil
}

func (m *Model) ensureFocusSelection(r scan.Row) {
	if m.sel.Has(m.rowPath(r)) {
		m.sel.Remove(m.rowPath(r))
		m.notify("deselected")
	} else {
		m.sel.Add(m.itemFor(r))
		m.notify("selected " + r.Name)
	}
}

func (m *Model) openFocused() tea.Cmd {
	r, ok := m.focusedRow()
	if !ok {
		return nil
	}
	if r.Kind == scan.KindDir {
		m.stack = append(m.stack, r.ID)
		m.cursor, m.offset = 0, 0
		m.filter = ""
		m.filterIn = ""
		m.refreshRows()
		return nil
	}
	m.details = screenDetails{row: r, path: m.rowPath(r)}
	m.prevScreen = ScreenBrowser
	m.screen = ScreenDetails
	return nil
}

func (m *Model) goParent() tea.Cmd {
	id, ok := m.currentDir()
	if !ok {
		m.screen = ScreenRoots
		return nil
	}
	if len(m.stack) <= 1 {
		m.screen = ScreenRoots
		return nil
	}
	m.stack = m.stack[:len(m.stack)-1]
	// Keep the directory we came from focused.
	m.refreshRows()
	for i, r := range m.rows {
		if r.ID == id {
			m.cursor = i
			break
		}
	}
	m.clampCursor()
	return nil
}

// rescan restarts the scan. all=false rescans only the current root.
func (m *Model) rescan(all bool) tea.Cmd {
	var roots []scan.Root
	if all || len(m.stack) == 0 {
		roots = m.foundIncluded()
	} else {
		rootID := m.stack[0]
		rootPath := m.index.Path(rootID)
		for _, r := range m.foundIncluded() {
			if r.Path == rootPath {
				roots = []scan.Root{r}
				break
			}
		}
		if len(roots) == 0 {
			roots = m.foundIncluded()
		}
	}
	if len(roots) == 0 {
		m.notify("no readable roots to scan")
		return nil
	}
	restore := m.currentPath()
	cmd := m.startScan(roots, restore)
	if !all {
		m.notify("rescanning current root · R rescans all")
	} else {
		m.notify("rescanning all accessible roots")
	}
	return cmd
}

func (m *Model) foundIncluded() []scan.Root {
	var out []scan.Root
	for _, r := range m.found {
		if r.Included() {
			out = append(out, r)
		}
	}
	return out
}

// detailsExtra returns platform-specific detail lines.
func detailsExtra(path string) []string {
	var lines []string
	if target, err := os.Readlink(path); err == nil {
		lines = append(lines, "link target  "+target)
	}
	return lines
}

// pathShare returns the share of the parent's size.
func (m *Model) pathShare(r scan.Row) string {
	if id, ok := m.currentDir(); ok {
		if parent, ok2 := m.index.Node(id); ok2 && parent.Size > 0 {
			return format.Percent(r.Size, parent.Size)
		}
	}
	return ""
}

func boolWord(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// relativeToRoot shortens a path for display.
func relativeToRoot(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && strings.HasPrefix(path, home) {
		rest := strings.TrimPrefix(path, home)
		if rest == "" {
			return "~"
		}
		return "~" + rest
	}
	return path
}

func baseOrPath(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
