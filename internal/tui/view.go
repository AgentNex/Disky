package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/AgentNex/Disky/internal/format"
	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/scan"
	"github.com/AgentNex/Disky/internal/tui/theme"
)

// View implements tea.Model.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "Disky — disk space commander"
	return v
}

func (m *Model) render() string {
	w, h := m.width, m.height
	header := m.renderHeader(w)
	body := m.renderBody(w, m.bodyHeight())
	footer := m.renderFooter(w)
	out := header + "\n" + strings.Join(body, "\n") + "\n" + footer
	return theme.Fit(out, w, h)
}

func (m *Model) headerHeight() int {
	if m.height < 20 {
		return 1
	}
	return 2
}

func (m *Model) footerHeight() int {
	if m.height < 18 {
		return 1
	}
	if m.filtering {
		return 2
	}
	return 2
}

func (m *Model) bodyHeight() int {
	h := m.height - m.headerHeight() - m.footerHeight()
	if h < 3 {
		h = 3
	}
	return h
}

func (m *Model) browserHeight() int { return m.bodyHeight() - 2 }

func (m *Model) renderHeader(w int) string {
	left := theme.WordmarkInline()
	if m.width >= 34 {
		// Release builds already carry the "v"; dev builds do not.
		left += "  " + theme.MutedText.Render("v"+strings.TrimPrefix(m.version, "v"))
	}
	right := m.headerStatus()
	line1 := " " + spread(left, right, w-2) + " "

	if m.headerHeight() == 1 {
		return line1
	}

	context := theme.Subtitle.Render(m.screenName())
	if m.screen == ScreenBrowser || m.screen == ScreenDetails || m.screen == ScreenReview {
		path := m.currentPath()
		if path == "" {
			path = "scanning…"
		}
		context = theme.MutedText.Render(theme.TruncateLeft(relativeToRoot(path), w-24))
	}
	var chips []string
	if n, size, _ := m.sel.EffectiveTotals(); n > 0 {
		chips = append(chips, theme.Chip.Render(fmt.Sprintf("◆ %d sel · %s", n, format.Size(size, m.units))))
	}
	if m.stats.Errors > 0 {
		chips = append(chips, theme.WarnText.Render(fmt.Sprintf("⚠ %d unreadable", m.stats.Errors)))
	}
	line2 := " " + spread(context, strings.Join(chips, " "), w-2) + " "
	return line1 + "\n" + line2
}

func (m *Model) screenName() string {
	switch m.screen {
	case ScreenBrowser:
		return "browser"
	case ScreenLargest:
		return "largest items"
	case ScreenRoots:
		return "storage roots"
	case ScreenIssues:
		return "inaccessible paths"
	case ScreenSearch:
		return "search"
	case ScreenDetails:
		return "details"
	case ScreenHelp:
		return "shortcuts"
	case ScreenReview:
		return "deletion review"
	case ScreenConfirm:
		return "confirm deletion"
	case ScreenResult:
		return "deletion result"
	default:
		return "dashboard"
	}
}

func (m *Model) headerStatus() string {
	if m.scanning {
		p := m.progress
		dot := theme.SpinnerFrame(m.frame)
		if m.reduced {
			dot = theme.Accent.Render("▸")
		}
		return dot + theme.MutedText.Render(fmt.Sprintf(" scanning · %s %s · %s",
			format.Count(p.Files), plural64(p.Files, "file", "files"), format.Size(p.Size, m.units)))
	}
	if m.scanErr != "" {
		return theme.WarnText.Render(theme.Truncate("⚠ "+m.scanErr, m.width/2))
	}
	return theme.Accent.Render("✓") + theme.MutedText.Render(fmt.Sprintf(" %s · %s files · %s",
		format.Size(m.stats.Size, m.units), format.Count(m.stats.Files), format.Count(m.stats.Dirs)+" dirs"))
}

func (m *Model) renderFooter(w int) string {
	var lines []string
	if m.screen == ScreenSearch {
		field := theme.SkyText.Render(theme.TruncateCells(m.searchQuery+"▏", maxInt(w-30, 6)))
		lines = append(lines, " "+theme.Accent.Render("/")+" search  "+field+
			theme.MutedText.Render("   enter jump · esc close"))
	} else if m.filtering {
		field := theme.SkyText.Render(theme.TruncateCells(m.filterIn+"▏", maxInt(w-26, 6)))
		lines = append(lines, " "+theme.Accent.Render("f")+" filter  "+field+
			theme.MutedText.Render("   enter keep · esc clear"))
	} else if m.screen == ScreenConfirm && m.confirm != nil && m.confirm.NeedsTyping() {
		lines = append(lines, " "+theme.Key("type", m.confirm.Phrase())+"  "+
			theme.SkyText.Render(theme.TruncateCells(m.confirm.Typed()+"▏", maxInt(w-30, 6)))+
			theme.MutedText.Render("   enter confirm · esc back"))
	} else {
		lines = append(lines, theme.MutedText.Render(theme.Truncate(m.hints(), w-2)))
	}

	if m.footerHeight() == 1 {
		return " " + lines[0]
	}

	lines = append(lines, " "+m.statusLine())
	return strings.Join(lines, "\n")
}

func (m *Model) statusLine() string {
	var left string
	switch {
	case m.deleting:
		left = theme.WarnText.Render("deleting selected entries…")
	case m.toast != "":
		left = theme.Accent.Render(m.toast)
	case m.scanning:
		left = theme.MutedText.Render(fmt.Sprintf("%s files · %s dirs · %s scanned · root %d/%d",
			format.Count(m.progress.Files), format.Count(m.progress.Dirs),
			format.Size(m.progress.Size, m.units), m.progress.RootsDone, maxInt(m.progress.Roots, 1)))
	default:
		ok := "scan complete"
		if !m.stats.Complete && m.stats.Roots > 0 {
			ok = "scan incomplete"
		}
		roots := fmt.Sprintf("%d %s", m.stats.Roots, plural(m.stats.Roots, "root", "roots"))
		if m.width >= 74 {
			left = theme.MutedText.Render(fmt.Sprintf("%s · %s items · %s · %s",
				ok, format.Count(m.stats.Files+m.stats.Dirs), roots, format.Duration(m.stats.Elapsed)))
		} else {
			left = theme.MutedText.Render(fmt.Sprintf("%s · %s · %s",
				ok, roots, format.Duration(m.stats.Elapsed)))
		}
	}
	right := ""
	if n, size, overlaps := m.sel.EffectiveTotals(); n > 0 {
		right = theme.Accent.Render(fmt.Sprintf("selected %d · %s", n, format.Size(size, m.units)))
		if overlaps > 0 {
			right += theme.MutedText.Render(fmt.Sprintf(" (%d nested)", overlaps))
		}
	} else if m.sort != scan.SortSize || m.reverse || m.filter != "" {
		right = theme.MutedText.Render(fmt.Sprintf("sort %s %s", m.sort.String(), directionWord(m.reverse)))
	}
	left = theme.Truncate(left, m.width-4)
	return spread(left, right, m.width-2)
}

func directionWord(rev bool) string {
	if rev {
		return "↑"
	}
	return "↓"
}

func (m *Model) hints() string {
	k := theme.Key
	switch m.screen {
	case ScreenDashboard:
		return k("↵", "browse") + " · " + k("g", "largest") + " · " + k("t", "roots") +
			" · " + k("e", "issues") + " · " + k("R", "rescan") + " · " + k("?", "help") + " · " + k("q", "quit")
	case ScreenBrowser:
		return k("space", "select") + " · " + k("d", "delete") + " · " + k("/", "filter") +
			" · " + k("s", "sort") + " · " + k("i", "details") + " · " + k("tab", "views") + " · " + k("?", "help")
	case ScreenDetails:
		return k("space", "select") + " · " + k("d", "delete") + " · " + k("esc", "back") + " · " + k("?", "help")
	case ScreenLargest:
		return k("tab", "files/dirs") + " · " + k("↵", "jump") + " · " + k("esc", "back") + " · " + k("?", "help")
	case ScreenRoots:
		return k("↵", "browse root") + " · " + k("R", "rescan all") + " · " + k("esc", "back") + " · " + k("?", "help")
	case ScreenIssues:
		return k("j/k", "scroll") + " · " + k("esc", "back") + " · " + k("?", "help")
	case ScreenSearch:
		return k("↑↓", "choose") + " · " + k("↵", "jump to it") + " · " + k("⌫", "edit") + " · " + k("esc", "close")
	case ScreenReview:
		return k("↵", "confirm") + " · " + k("space", "remove") + " · " + k("esc", "cancel")
	case ScreenConfirm:
		return k("esc", "back") + " · " + k("?", "help")
	case ScreenResult:
		return k("any key", "continue") + " · " + k("q", "quit")
	default:
		return k("esc", "close") + " · " + k("j/k", "scroll") + " · " + k("?", "help")
	}
}

// renderBody returns exactly height lines.
func (m *Model) renderBody(w, h int) []string {
	var lines []string
	switch m.screen {
	case ScreenDashboard:
		lines = m.renderDashboard(w, h)
	case ScreenBrowser:
		lines = m.renderBrowser(w, h)
	case ScreenLargest:
		lines = m.renderLargest(w, h)
	case ScreenRoots:
		lines = m.renderRoots(w, h)
	case ScreenIssues:
		lines = m.renderIssues(w, h)
	case ScreenSearch:
		lines = m.renderSearch(w, h)
	case ScreenDetails:
		lines = m.renderDetails(w, h)
	case ScreenHelp:
		lines = m.renderHelp(w, h)
	case ScreenReview:
		lines = m.renderReview(w, h)
	case ScreenConfirm:
		lines = m.renderConfirm(w, h)
	case ScreenResult:
		lines = m.renderResult(w, h)
	}
	for len(lines) < h {
		lines = append(lines, "")
	}
	if len(lines) > h {
		lines = lines[:h]
	}
	return lines
}

// --- dashboard ---------------------------------------------------------------

func (m *Model) renderDashboard(w, h int) []string {
	totals := m.stats
	if m.scanning {
		totals = m.liveTotals()
	}
	inner := w - 2
	if inner < 20 {
		inner = 20
	}

	var lines []string

	// Hero line: wordmark + overview.
	if w >= 58 {
		mark := theme.WordmarkLines()
		overview := m.overviewPanel(inner-30, totals)
		markBlock := make([]string, 0, 4)
		for _, l := range mark {
			markBlock = append(markBlock, "  "+l)
		}
		markBlock = append(markBlock, "", "  "+theme.MutedText.Render("all storage accessible to Termux"))
		left := padBlock(markBlock, 29)
		right := overview
		rows := maxInt(len(left), len(right))
		for i := 0; i < rows; i++ {
			l := strings.Repeat(" ", 29)
			if i < len(left) {
				l = theme.Pad(theme.Truncate(left[i], 29), 29)
			}
			r := ""
			if i < len(right) {
				r = right[i]
			}
			lines = append(lines, l+" "+theme.Truncate(r, w-32))
		}
	} else {
		for _, l := range theme.WordmarkLines() {
			lines = append(lines, l)
		}
		lines = append(lines, theme.MutedText.Render("all storage accessible to Termux"), "")
		lines = append(lines, m.overviewPanel(inner, totals)...)
	}

	lines = append(lines, "")

	// Top directories and files.
	topDirs := m.rankedDirs(6)
	topFiles := m.index.TopFiles()

	if w >= 96 {
		half := (inner - 3) / 2
		dirLines := m.rankPanel("TOP DIRECTORIES", half, topDirs, 6)
		fileLines := m.rankPanel("LARGEST FILES", half, topFiles, 6)
		joined := lipglossJoin(strings.Join(dirLines, "\n"), strings.Join(fileLines, "\n"))
		lines = append(lines, strings.Split(joined, "\n")...)
	} else {
		lines = append(lines, m.rankPanel("TOP DIRECTORIES", inner, topDirs, 6)...)
		lines = append(lines, "")
		lines = append(lines, m.rankPanel("LARGEST FILES", inner, topFiles, 6)...)
	}

	if h-len(lines) > 3 {
		lines = append(lines, "")
		lines = append(lines, m.rootsSummaryPanel(inner)...)
	}
	return lines
}

func (m *Model) liveTotals() scan.Stats {
	t := m.index.Totals()
	t.Roots = len(m.active)
	return t
}

func (m *Model) overviewPanel(width int, totals scan.Stats) []string {
	if width < 18 {
		width = 18
	}
	state := "static"
	if m.scanning {
		state = "scanning"
	}
	label := "TOTAL ON DISK"
	if m.scanning {
		label = "TOTAL COUNTED SO FAR"
	}
	body := []string{
		theme.MutedText.Render(label),
		theme.Accent.Render(theme.GradientText(format.Size(totals.Size, m.units))),
		theme.MutedText.Render(fmt.Sprintf("%s files · %s dirs", format.Count(totals.Files), format.Count(totals.Dirs))),
	}
	if m.scanning {
		pct := 0
		if m.progress.Roots > 0 {
			pct = m.progress.RootsDone * 100 / m.progress.Roots
		}
		barW := maxInt(width-12, 6)
		bar := theme.Bar(int64(pct), 100, barW)
		body = append(body,
			theme.MutedText.Render(fmt.Sprintf("%s · %s", state, format.Duration(m.progress.Elapsed))),
			bar+theme.MutedText.Render(fmt.Sprintf(" %3d%%", pct)),
			theme.TruncateLeft("scanning "+relativeToRoot(m.progress.Current), width-3),
		)
	} else {
		body = append(body,
			theme.MutedText.Render(fmt.Sprintf("%d %s · %s", totals.Roots, plural(totals.Roots, "root", "roots"), format.Duration(totals.Elapsed))),
		)
		if totals.Errors > 0 {
			body = append(body, theme.WarnText.Render(fmt.Sprintf("⚠ %d unreadable paths", totals.Errors)))
		} else {
			body = append(body, theme.MutedText.Render("everything readable"))
		}
	}
	return panelLines("OVERVIEW", width, body, true)
}

func (m *Model) rankPanel(title string, width int, rows []scan.Row, limit int) []string {
	if limit <= 0 {
		limit = 5
	}
	var body []string
	if len(rows) == 0 {
		body = append(body, theme.MutedText.Render("nothing indexed yet"))
	}
	var maxSize int64 = 1
	for _, r := range rows {
		if r.Size > maxSize {
			maxSize = r.Size
		}
	}
	barW := 10
	if width < 44 {
		barW = 5
	}
	nameW := width - 4 - 10 - barW - 2
	if nameW < 8 {
		nameW = 8
	}
	for i, r := range rows {
		if i >= limit {
			break
		}
		name := theme.TruncateCells(m.displayPath(r.ID), nameW)
		if r.Kind != scan.KindDir {
			name = theme.TruncateCells(r.Name, nameW)
		}
		bar := theme.Bar(r.Size, maxSize, barW)
		body = append(body,
			theme.Body.Render(theme.PadCells(name, nameW))+
				" "+bar+" "+theme.MutedText.Render(rightAlign(format.Size(r.Size, m.units), 9)))
	}
	return panelLines(title, width, body, false)
}

func (m *Model) rootsSummaryPanel(width int) []string {
	included := m.foundIncluded()
	var body []string
	body = append(body, theme.MutedText.Render(fmt.Sprintf("%d storage roots readable · %d indexed now", len(included), len(m.active))))
	for _, r := range included {
		if len(body) > 6 {
			break
		}
		path := theme.TruncateLeft(relativeToRoot(r.Path), width-34)
		body = append(body, theme.Accent.Render("●")+" "+
			theme.Body.Render(theme.Pad(theme.Truncate(r.Label, 22), 22))+
			theme.MutedText.Render("  "+path))
	}
	if others := len(m.found) - len(included); others > 0 {
		body = append(body, theme.MutedText.Render(fmt.Sprintf("○ %d covered or unavailable candidate(s) · t for details", others)))
	}
	return panelLines("STORAGE ROOTS", width, body, false)
}

// --- browser -----------------------------------------------------------------

func (m *Model) renderBrowser(w, h int) []string {
	inner := w - 2
	if inner < 20 {
		inner = 20
	}
	var lines []string

	// Breadcrumb and sort line.
	breadcrumb := m.breadcrumb(inner)
	lines = append(lines, breadcrumb)
	lines = append(lines, m.browserTableHeader(inner))

	listH := h - 2
	if listH < 0 {
		listH = 0
	}
	m.listHeight = listH

	if len(m.rows) == 0 {
		msg := "this folder is empty"
		switch {
		case m.scanning:
			msg = "still scanning this folder…"
		case m.filter != "":
			msg = "no entries match “" + m.filter + "”"
		}
		lines = append(lines, "", "  "+theme.MutedText.Render(msg))
		return lines
	}

	end := m.offset + listH
	if end > len(m.rows) {
		end = len(m.rows)
	}
	for i := m.offset; i < end; i++ {
		lines = append(lines, m.browserRow(m.rows[i], inner, i == m.cursor))
	}
	return lines
}

func (m *Model) breadcrumb(width int) string {
	id, ok := m.currentDir()
	if !ok {
		return theme.MutedText.Render("waiting for the first scan…")
	}
	path := m.index.Path(id)
	root := ""
	if len(m.stack) > 0 {
		root = m.index.Path(m.stack[0])
	}
	rel := strings.TrimPrefix(strings.TrimPrefix(path, root), string(filepath.Separator))
	if rel == "" {
		rel = filepath.Base(root)
	}
	crumb := theme.Accent.Render("⌂ ") + theme.Body.Render(theme.Truncate(rel, width-30))
	if m.filter != "" {
		crumb += theme.MutedText.Render("  /" + m.filter)
	}
	right := theme.MutedText.Render(fmt.Sprintf("%s %s", m.sort.String(), directionWord(m.reverse)))
	return spread(crumb, right, width)
}

func (m *Model) browserColumns(width int) (nameW, sizeW, typeW, itemsW, dateW, shareW int) {
	sizeW = 10
	switch {
	case width >= 132:
		typeW, itemsW, dateW, shareW = 5, 7, 16, 6
	case width >= 108:
		typeW, itemsW, dateW = 5, 7, 16
	case width >= 86:
		typeW, itemsW = 5, 7
	case width >= 64:
		typeW = 5
	}
	nameW = width - 4 - sizeW - typeW - itemsW - dateW - shareW
	if nameW < 8 {
		nameW = 8
	}
	return
}

func (m *Model) browserTableHeader(width int) string {
	nameW, sizeW, typeW, itemsW, dateW, shareW := m.browserColumns(width)
	var b strings.Builder
	b.WriteString("   ")
	b.WriteString(theme.Pad(theme.MutedText.Render("NAME"), nameW))
	if typeW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render("TYPE"), typeW))
	}
	if itemsW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render("ITEMS"), itemsW))
	}
	b.WriteString(theme.Pad(theme.MutedText.Render("SIZE"), sizeW))
	if dateW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render("MODIFIED"), dateW))
	}
	if shareW > 0 {
		b.WriteString(theme.MutedText.Render("SHARE "))
	}
	return theme.Fit(strings.TrimRight(b.String(), " "), width, 1)
}

func (m *Model) browserRow(r scan.Row, width int, focused bool) string {
	nameW, sizeW, typeW, itemsW, dateW, shareW := m.browserColumns(width)
	path := m.rowPath(r)
	selected := m.sel.Has(path)

	glyph := "  "
	switch r.Kind {
	case scan.KindDir:
		glyph = "▸ "
	case scan.KindSymlink:
		glyph = "↗ "
	}
	name := theme.TruncateCells(glyph+r.Name, nameW)
	sizeTxt := rightAlign(format.Size(r.Size, m.units), sizeW-1)
	typeTxt := scan.TypeLabel(r.Name, r.Kind)
	itemsTxt := ""
	if r.Kind == scan.KindDir {
		itemsTxt = format.Count(int64(r.Items()))
	}
	dateTxt := format.Date(r.ModTime)

	if focused || selected {
		marker := " "
		if selected {
			marker = "●"
		}
		plain := marker + " " + theme.PadCells(name, nameW)
		if typeW > 0 {
			plain += theme.Pad(typeTxt, typeW)
		}
		if itemsW > 0 {
			plain += theme.Pad(itemsTxt, itemsW)
		}
		plain += theme.Pad(sizeTxt, sizeW)
		if dateW > 0 {
			plain += theme.Pad(dateTxt, dateW)
		}
		if shareW > 0 {
			plain += theme.Bar(r.Size, m.fileMax(), shareW) + " "
		}
		style := theme.Selected
		if focused {
			style = theme.Cursor
		}
		return theme.Accent.Render("▌") + style.Render(theme.Pad(plain, width-1))
	}

	var b strings.Builder
	b.WriteString("  ")
	b.WriteString(nameStyle(r).Render(theme.PadCells(name, nameW)))
	if typeW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render(typeTxt), typeW))
	}
	if itemsW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render(itemsTxt), itemsW))
	}
	sizeStyle := theme.SkyText
	if r.Kind == scan.KindDir {
		sizeStyle = theme.Accent
	}
	b.WriteString(theme.Pad(sizeStyle.Render(sizeTxt), sizeW))
	if dateW > 0 {
		b.WriteString(theme.Pad(theme.MutedText.Render(dateTxt), dateW))
	}
	if shareW > 0 {
		b.WriteString(theme.Bar(r.Size, m.fileMax(), shareW) + " ")
	}
	if r.Has(scan.FlagUnreadable) {
		b.WriteString(theme.WarnText.Render("⚠"))
	}
	return b.String()
}

func nameStyle(r scan.Row) lipgloss.Style {
	if r.Kind == scan.KindDir {
		return theme.Title
	}
	return theme.Body
}

func (m *Model) fileMax() int64 {
	var max int64 = 1
	if id, ok := m.currentDir(); ok {
		if parent, ok2 := m.index.Node(id); ok2 && parent.Size > max {
			max = parent.Size
		}
	}
	return max
}

// --- largest -----------------------------------------------------------------

func (m *Model) renderLargest(w, h int) []string {
	inner := w - 2
	tab := func(i int, label string) string {
		if i == m.largeTab {
			return theme.AccentBg.Render(" " + label + " ")
		}
		return theme.MutedText.Render(" " + label + " ")
	}
	tabs := tab(0, "DIRECTORIES") + " " + tab(1, "FILES")
	rows := m.largestRows()
	right := theme.MutedText.Render(fmt.Sprintf("%d entries", len(rows)))
	var lines []string
	lines = append(lines, spread(tabs, right, inner))
	lines = append(lines, theme.Divider(inner))

	listH := h - 2
	if listH < 0 {
		listH = 0
	}
	if len(rows) == 0 {
		lines = append(lines, "", "  "+theme.MutedText.Render("no completed entries yet — waiting for the scan"))
		return lines
	}
	if m.largeCursor < m.largeOffset {
		m.largeOffset = m.largeCursor
	}
	if m.largeCursor >= m.largeOffset+listH {
		m.largeOffset = m.largeCursor - listH + 1
	}
	if m.largeOffset < 0 {
		m.largeOffset = 0
	}
	var maxSize int64 = 1
	for _, r := range rows {
		if r.Size > maxSize {
			maxSize = r.Size
		}
	}
	barW := 12
	if inner < 60 {
		barW = 6
	}
	for i := m.largeOffset; i < len(rows) && i < m.largeOffset+listH; i++ {
		r := rows[i]
		nameW := inner - barW - 14
		if nameW < 10 {
			nameW = 10
		}
		label := theme.TruncateCells(m.displayPath(r.ID), nameW)
		if r.Kind != scan.KindDir {
			label = theme.TruncateCells(r.Name, nameW)
		}
		row := theme.PadCells(label, nameW) + " " +
			theme.Bar(r.Size, maxSize, barW) + " " +
			theme.SkyText.Render(rightAlign(format.Size(r.Size, m.units), 9))
		if i == m.largeCursor {
			lines = append(lines, theme.Accent.Render("▌")+theme.Cursor.Render(theme.PadCells(row, inner)))
		} else {
			lines = append(lines, " "+theme.PadCells(row, inner))
		}
	}
	return lines
}

// --- roots -------------------------------------------------------------------

func (m *Model) renderRoots(w, h int) []string {
	inner := w - 2
	var lines []string
	perPage := maxInt((h-5)/2, 1)
	if m.rootsCursor < 0 {
		m.rootsCursor = 0
	}
	if m.rootsCursor >= len(m.found) && len(m.found) > 0 {
		m.rootsCursor = len(m.found) - 1
	}
	offset := 0
	if m.rootsCursor >= perPage {
		offset = m.rootsCursor - perPage + 1
	}
	end := minInt(offset+perPage, len(m.found))

	lines = append(lines, spread(theme.Body.Render("storage accessible to Termux"),
		theme.MutedText.Render(fmt.Sprintf("%d–%d of %d", offset+1, end, len(m.found))), inner))
	lines = append(lines, theme.Divider(inner))

	for i := offset; i < end; i++ {
		r := m.found[i]
		dot := theme.Accent.Render("●")
		if !r.Included() {
			dot = theme.MutedText.Render("○")
		}
		status := theme.MutedText.Render(string(r.Status))
		switch r.Status {
		case scan.StatusIncluded:
			status = theme.Accent.Render("included")
		case scan.StatusUnreadable:
			status = theme.WarnText.Render("unreadable")
		case scan.StatusMissing:
			status = theme.ErrorText.Render("missing")
		case scan.StatusSkipped:
			status = theme.ErrorText.Render("skipped")
		}
		labelW := maxInt(inner-16, 10)
		label := theme.Body.Render(theme.PadCells(theme.TruncateCells(r.Label, labelW), labelW))
		row := dot + " " + label + " " + status
		pathLine := "   " + theme.MutedText.Render(theme.TruncateLeft(relativeToRoot(r.Path), inner-4))
		if r.CoveredBy != "" {
			pathLine += theme.MutedText.Render("  ↳ " + theme.TruncateLeft(relativeToRoot(r.CoveredBy), 28))
		}
		if r.Note != "" && r.Status != scan.StatusIncluded && r.CoveredBy == "" {
			pathLine += theme.MutedText.Render("  · " + r.Note)
		}
		if i == m.rootsCursor {
			lines = append(lines, theme.Accent.Render("▌")+theme.Cursor.Render(theme.Pad(row, inner-1)))
		} else {
			lines = append(lines, " "+theme.PadCells(row, inner))
		}
		lines = append(lines, pathLine)
	}

	// Permission help.
	var hint string
	switch {
	case !m.sharedStoragePresent():
		hint = "shared storage not visible · run termux-setup-storage, grant permission, then press R"
	case m.stats.Errors > 0:
		hint = "some paths are unreadable · press e for details"
	default:
		hint = "Termux cannot read other apps' private data or bypass Android scoped storage"
	}
	lines = append(lines, "")
	lines = append(lines, "  "+theme.MutedText.Render(theme.Truncate(hint, inner-2)))
	return lines
}

func (m *Model) sharedStoragePresent() bool {
	for _, r := range m.found {
		if r.Source == "shared" && r.Status == scan.StatusIncluded {
			return true
		}
	}
	return false
}

// --- issues ------------------------------------------------------------------

func (m *Model) renderIssues(w, h int) []string {
	inner := w - 2
	issues := m.index.Issues(300)
	var lines []string
	perPage := maxInt((h-5)/2, 1)
	scroll := minInt(maxInt(m.issuesScroll, 0), maxInt(len(issues)-perPage, 0))
	m.issuesScroll = scroll
	endIdx := minInt(scroll+perPage, len(issues))
	lines = append(lines, spread(theme.Body.Render(fmt.Sprintf("%d unreadable or skipped paths", m.index.IssueCount())),
		theme.MutedText.Render(fmt.Sprintf("%d–%d · totals exclude these", scroll+minInt(len(issues), 1), endIdx)), inner))
	lines = append(lines, theme.Divider(inner))
	if len(issues) == 0 {
		lines = append(lines, "", "  "+theme.Accent.Render("✓ nothing was skipped"))
		lines = append(lines, "", "  "+theme.MutedText.Render("Termux can only read what Android grants this app."))
		return lines
	}
	for i := scroll; i < endIdx; i++ {
		it := issues[i]
		lines = append(lines, theme.WarnText.Render("⚠ ")+theme.Body.Render(theme.TruncateLeft(it.Path, inner-14))+
			theme.MutedText.Render("  "+it.Op))
		lines = append(lines, "   "+theme.MutedText.Render(theme.Truncate(it.Err, inner-6)))
	}
	return lines
}

// --- search ------------------------------------------------------------------

func (m *Model) renderSearch(w, h int) []string {
	inner := w - 2
	var lines []string

	var right string
	switch {
	case strings.TrimSpace(m.searchQuery) == "":
		right = theme.MutedText.Render("type to search every scanned path")
	case len(m.searchRows) == 0:
		right = theme.WarnText.Render("no matches")
	default:
		right = theme.MutedText.Render(fmt.Sprintf("%d results · largest first", len(m.searchRows)))
	}
	lines = append(lines, spread(theme.Body.Render("search"), right, inner))
	lines = append(lines, theme.Divider(inner))

	listH := h - 2
	if listH < 1 {
		listH = 1
	}
	if strings.TrimSpace(m.searchQuery) == "" {
		lines = append(lines, "", "  "+theme.MutedText.Render("name contains…")+"  "+
			theme.Accent.Render("try a file name, a folder name or a fragment"))
		lines = append(lines, "", "  "+theme.MutedText.Render("results are ranked by disk size, not by match position"))
		lines = append(lines, "", "  "+theme.MutedText.Render("enter opens the containing folder with the entry focused"))
		return lines
	}
	if len(m.searchRows) == 0 {
		lines = append(lines, "", "  "+theme.MutedText.Render("nothing matched “"+m.searchQuery+"”"))
		return lines
	}

	m.clampSearch()
	end := minInt(m.searchOffset+listH, len(m.searchRows))
	showPath := inner >= 44
	nameW := inner - 12
	pathW := 0
	if showPath {
		nameW = (inner - 12) / 2
		if nameW < 12 {
			nameW = 12
		}
		pathW = inner - 12 - nameW - 1
	}
	for i := m.searchOffset; i < end; i++ {
		r := m.searchRows[i]
		glyph := "  "
		switch r.Kind {
		case scan.KindDir:
			glyph = "▸ "
		case scan.KindSymlink:
			glyph = "↗ "
		}
		name := theme.TruncateCells(glyph+r.Name, nameW)
		sizeTxt := rightAlign(format.Size(r.Size, m.units), 9)
		var row string
		if showPath {
			parentPath := m.displayPath(r.Parent)
			row = theme.PadCells(name, nameW) + " " +
				theme.PadCells(theme.TruncateCells(parentPath, pathW), pathW) + " " +
				theme.SkyText.Render(sizeTxt)
		} else {
			row = theme.PadCells(name, nameW) + " " + theme.SkyText.Render(sizeTxt)
		}
		if i == m.searchCursor {
			lines = append(lines, theme.Accent.Render("▌")+theme.Cursor.Render(theme.PadCells(row, inner-1)))
		} else {
			lines = append(lines, " "+row)
		}
	}
	return lines
}

// --- details -----------------------------------------------------------------

func (m *Model) renderDetails(w, h int) []string {
	inner := w - 2
	r := m.details.row
	path := m.details.path

	var body []string
	body = append(body, theme.Title.Render(theme.Truncate(r.Name, inner-4)))
	body = append(body, theme.MutedText.Render(theme.TruncateLeft(relativeToRoot(path), inner-4)))
	body = append(body, "")
	kind := r.Kind.String()
	if r.Kind == scan.KindDir {
		kind = "directory"
	}
	body = append(body, kv("type", kind, inner))
	body = append(body, kv("disk size", format.Size(r.Size, m.units), inner))
	body = append(body, kv("apparent size", format.Size(r.Apparent, m.units), inner))
	if r.Kind == scan.KindDir {
		body = append(body, kv("contains", fmt.Sprintf("%s files · %s dirs", format.Count(int64(r.Files)), format.Count(int64(r.Dirs))), inner))
	}
	if !r.ModTime.IsZero() {
		body = append(body, kv("modified", format.Date(r.ModTime), inner))
	}
	if r.Has(scan.FlagMountPoint) {
		body = append(body, kv("note", "mount point — not traversed", inner))
	}
	if r.Has(scan.FlagUnreadable) {
		body = append(body, kv("note", "Android denied read access", inner))
	}
	for _, extra := range detailsExtra(path) {
		body = append(body, theme.MutedText.Render("  "+theme.Truncate(extra, inner-4)))
	}
	body = append(body, "")
	if n, _, _ := m.sel.EffectiveTotals(); n > 0 {
		body = append(body, theme.Accent.Render(fmt.Sprintf("◆ %d selected · %s", n, format.Size(selectedSizeOf(m), m.units))))
	} else {
		body = append(body, theme.MutedText.Render("space selects this entry"))
	}
	panel := panelLines("DETAILS", inner, body, true)
	for len(panel) < h {
		panel = append(panel, "")
	}
	return panel
}

func selectedSizeOf(m *Model) int64 {
	_, size, _ := m.sel.EffectiveTotals()
	return size
}

func kv(key, value string, width int) string {
	k := theme.MutedText.Render(theme.Pad(key, 14))
	return "  " + k + theme.Body.Render(theme.Truncate(value, width-18))
}

// --- help --------------------------------------------------------------------

type helpItem struct{ key, desc string }

var helpGroups = []struct {
	title string
	items []helpItem
}{
	{"move", []helpItem{
		{"↑ / k", "move up"}, {"↓ / j", "move down"},
		{"pgup / pgdown", "page"}, {"home / end", "first / last"},
		{"enter / l", "open folder or details"}, {"backspace / h", "parent folder"},
	}},
	{"select", []helpItem{
		{"space", "toggle selection"}, {"a", "select all in view"},
		{"n", "clear selection"}, {"v", "select mode"},
		{"d", "review and delete selection"},
	}},
	{"organise", []helpItem{
		{"/", "search every scanned path"}, {"f", "filter this folder"},
		{"s", "cycle sort"}, {"S", "reverse sort"},
		{"g", "largest items"}, {"i", "details"},
	}},
	{"scan", []helpItem{
		{"r", "rescan current root"}, {"R", "rescan all roots"},
		{"tab / →", "next view"}, {"shift+tab / ←", "previous view"},
	}},
	{"app", []helpItem{
		{"?", "toggle this help"}, {"esc", "close / cancel"}, {"q", "quit"},
	}},
}

func (m *Model) renderHelp(w, h int) []string {
	var lines []string
	lines = append(lines, theme.Title.Render("shortcuts"))
	lines = append(lines, theme.MutedText.Render("every action is keyboard-first"))
	lines = append(lines, "")

	var flat []string
	for _, g := range helpGroups {
		flat = append(flat, theme.Accent.Render(g.title))
		for _, it := range g.items {
			key := theme.KeyCap.Render(theme.Pad(it.key, 16))
			flat = append(flat, "  "+key+" "+theme.Body.Render(it.desc))
		}
		flat = append(flat, "")
	}
	maxScroll := len(flat) - (h - 2)
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.helpScroll > maxScroll {
		m.helpScroll = maxScroll
	}
	end := m.helpScroll + h - 2
	if end > len(flat) {
		end = len(flat)
	}
	lines = append(lines, flat[m.helpScroll:end]...)
	return lines
}

// --- review / confirm / result ----------------------------------------------

func (m *Model) renderReview(w, h int) []string {
	inner := w - 2
	plan := m.plan
	var lines []string
	lines = append(lines, theme.WarnText.Render("review before deleting"))
	lines = append(lines, theme.MutedText.Render(fmt.Sprintf("%d %s · %s · %d nested selection(s) collapsed",
		plan.ValidCount, plural(plan.ValidCount, "target", "targets"), format.Size(plan.TotalSize, m.units), plan.Overlaps)))
	if plan.InvalidCount > 0 {
		lines = append(lines, theme.ErrorText.Render(fmt.Sprintf("%d target(s) blocked by safety rules", plan.InvalidCount)))
	}
	lines = append(lines, theme.Divider(inner))

	listH := h - 6
	if listH < 1 {
		listH = 1
	}
	if len(plan.Targets) == 0 {
		lines = append(lines, "", "  "+theme.MutedText.Render("nothing selected"))
		return lines
	}
	if m.reviewCursor < m.reviewOffset {
		m.reviewOffset = m.reviewCursor
	}
	if m.reviewCursor >= m.reviewOffset+listH {
		m.reviewOffset = m.reviewCursor - listH + 1
	}
	for i := m.reviewOffset; i < len(plan.Targets) && i < m.reviewOffset+listH; i++ {
		t := plan.Targets[i]
		mark := theme.Accent.Render("●")
		label := theme.Body.Render(theme.TruncateLeft(relativeToRoot(t.Path), inner-14))
		if !t.Valid() {
			mark = theme.ErrorText.Render("✕")
			label = theme.MutedText.Render(theme.TruncateLeft(relativeToRoot(t.Path), inner-14))
		}
		line := mark + " " + label + theme.MutedText.Render("  "+format.Size(t.Size, m.units))
		if i == m.reviewCursor {
			lines = append(lines, theme.Accent.Render("▌")+theme.Cursor.Render(theme.Pad(line, inner-1)))
			if !t.Valid() {
				lines = append(lines, "   "+theme.ErrorText.Render(theme.Truncate(t.Err.Error(), inner-4)))
			}
		} else {
			lines = append(lines, " "+line)
		}
		if len(lines) >= h-2 {
			break
		}
	}
	lines = append(lines, "")
	lines = append(lines, "  "+theme.MutedText.Render("enter continues to confirmation · space removes a target · esc cancels"))
	return lines
}

func (m *Model) renderConfirm(w, h int) []string {
	inner := w - 2
	plan := m.plan
	var lines []string
	lines = append(lines, theme.ErrorText.Bold(true).Render("⚠ PERMANENT DELETION"))
	lines = append(lines, "")
	lines = append(lines, "  "+theme.Body.Render(fmt.Sprintf("remove %d %s, about %s",
		plan.ValidCount, plural(plan.ValidCount, "item", "items"), format.Size(plan.TotalSize, m.units))))
	lines = append(lines, "  "+theme.MutedText.Render("Android and Termux do not provide a universal desktop trash;"))
	lines = append(lines, "  "+theme.MutedText.Render("this deletes the reviewed paths immediately."))
	lines = append(lines, "")
	for i, t := range plan.Targets {
		if i >= 8 {
			lines = append(lines, "  "+theme.MutedText.Render(fmt.Sprintf("… and %d more", len(plan.Targets)-i)))
			break
		}
		lines = append(lines, "  "+theme.WarnText.Render("• ")+theme.Body.Render(theme.TruncateLeft(relativeToRoot(t.Path), inner-6)))
	}
	lines = append(lines, "")
	if m.confirm != nil && m.confirm.NeedsTyping() {
		lines = append(lines, "  "+theme.MutedText.Render("type ")+theme.Accent.Render(plan.Phrase)+theme.MutedText.Render(" to enable the delete"))
		lines = append(lines, indentBlock("  ", m.confirmInputBox(inner)))
	} else {
		lines = append(lines, "  "+theme.Accent.Render("press enter to delete · esc to go back"))
	}
	lines = append(lines, "")
	lines = append(lines, "  "+theme.MutedText.Render("the running Disky binary and Termux prefix are protected"))
	return lines
}

func (m *Model) confirmInputBox(width int) string {
	typed := ""
	if m.confirm != nil {
		typed = m.confirm.Typed()
	}
	boxW := minInt(28, width-4)
	if boxW < 10 {
		boxW = 10
	}
	return theme.Input.Render(theme.Pad(typed+"▏", boxW-2))
}

func (m *Model) renderResult(w, h int) []string {
	inner := w - 2
	res := m.result
	var lines []string
	icon := theme.Accent.Render("✓")
	if res.Failed > 0 {
		icon = theme.WarnText.Render("!")
	}
	lines = append(lines, icon+" "+theme.Title.Render(res.Summarise()))
	lines = append(lines, "")
	lines = append(lines, "  "+theme.MutedText.Render("reviewed size "+format.Size(res.Freed, m.units)+" · "+format.Duration(res.Finished.Sub(res.Started))))
	lines = append(lines, "  "+theme.MutedText.Render(m.resultNote))
	lines = append(lines, "")
	if len(res.Errors) > 0 {
		lines = append(lines, "  "+theme.ErrorText.Render("failures"))
		for i, f := range res.Errors {
			if i >= 8 {
				lines = append(lines, "  "+theme.MutedText.Render(fmt.Sprintf("… and %d more", len(res.Errors)-i)))
				break
			}
			lines = append(lines, "  "+theme.ErrorText.Render("✕ ")+theme.Body.Render(theme.TruncateLeft(relativeToRoot(f.Path), inner-8)))
			lines = append(lines, "    "+theme.MutedText.Render(theme.Truncate(f.Error, inner-6)))
		}
	}
	return lines
}

// --- small helpers -----------------------------------------------------------

// panelLines draws a titled rounded panel with exact width.
func panelLines(title string, width int, body []string, hot bool) []string {
	if width < 12 {
		width = 12
	}
	border := theme.BorderText
	if hot {
		border = theme.Accent
	}
	titleText := strings.ToUpper(title)
	if len([]rune(titleText)) > width-8 {
		titleText = string([]rune(titleText)[:maxInt(width-8, 0)])
	}
	fill := width - 5 - len([]rune(titleText))
	if fill < 0 {
		fill = 0
	}
	top := border.Render("╭─ ") + theme.SkyText.Render(titleText) + border.Render(" "+strings.Repeat("─", fill)+"╮")
	out := []string{top}
	for _, line := range body {
		out = append(out, border.Render("│")+" "+theme.Pad(theme.Truncate(line, width-4), width-4)+" "+border.Render("│"))
	}
	out = append(out, border.Render("╰"+strings.Repeat("─", maxInt(width-2, 1))+"╯"))
	return out
}

func spread(left, right string, width int) string {
	if width <= 0 {
		return ""
	}
	lw := theme.Width(left)
	rw := theme.Width(right)
	if lw+rw+1 > width {
		right = theme.Truncate(right, maxInt(width-lw-1, 0))
	}
	return left + strings.Repeat(" ", maxInt(width-lw-theme.Width(right), 0)) + right
}

func rightAlign(s string, width int) string {
	w := theme.Width(s)
	if w >= width {
		return s
	}
	return strings.Repeat(" ", width-w) + s
}

func padBlock(lines []string, width int) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = theme.Pad(theme.Truncate(l, width), width)
	}
	return out
}

// displayPath shortens a node path to its location inside the discovered root
// that contains it, which is what the ranked lists show.
func (m *Model) displayPath(id scan.NodeID) string {
	path := m.index.Path(id)
	if path == "" {
		return ""
	}
	best := ""
	for _, rid := range m.index.RootIDs() {
		rootPath := m.index.Path(rid)
		if rootPath == "" {
			continue
		}
		if path == rootPath || fsinfo.IsWithin(rootPath, path) {
			if len(rootPath) > len(best) {
				best = rootPath
			}
		}
	}
	if best != "" {
		rel := strings.TrimPrefix(strings.TrimPrefix(path, best), string(filepath.Separator))
		if rel != "" {
			return rel
		}
		return filepath.Base(path)
	}
	return relativeToRoot(path)
}

func lipglossJoin(a, b string) string {
	al := strings.Split(a, "\n")
	bl := strings.Split(b, "\n")
	n := maxInt(len(al), len(bl))
	aw := 0
	for _, l := range al {
		if w := theme.Width(l); w > aw {
			aw = w
		}
	}
	var out []string
	for i := 0; i < n; i++ {
		var l, r string
		if i < len(al) {
			l = al[i]
		}
		if i < len(bl) {
			r = bl[i]
		}
		out = append(out, theme.Pad(l, aw+2)+r)
	}
	return strings.Join(out, "\n")
}

func plural64(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// indentBlock prefixes every line of a multi-line block.
func indentBlock(prefix, block string) string {
	lines := strings.Split(block, "\n")
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	return strings.Join(lines, "\n")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
