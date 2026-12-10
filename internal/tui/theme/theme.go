// Package theme holds Disky's visual language: palette, styles, the block
// wordmark and small layout helpers.
package theme

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Palette from the Disky design: near-black charcoal, teal to blue accents.
const (
	HexBG      = "#191A24"
	HexSurface = "#20232E"
	HexRaised  = "#262B38"
	HexBorder  = "#343A49"
	HexTeal    = "#35C6A5"
	HexMint    = "#6BD8C2"
	HexBlue    = "#63A8E8"
	HexSky     = "#9BC5F2"
	HexText    = "#E5EAF2"
	HexMuted   = "#8493A7"
	HexWarn    = "#E7B86B"
	HexError   = "#E47783"
	HexDim     = "#5B6779"
)

var (
	// BG is the main background.
	BG = lipgloss.Color(HexBG)
	// Surface is the raised panel background.
	Surface = lipgloss.Color(HexSurface)
	// Raised is used for focus rows.
	Raised = lipgloss.Color(HexRaised)
	// Border is the subtle panel border.
	Border = lipgloss.Color(HexBorder)
	// Teal is the primary accent.
	Teal = lipgloss.Color(HexTeal)
	// Mint is the brighter accent.
	Mint = lipgloss.Color(HexMint)
	// Blue is the secondary accent.
	Blue = lipgloss.Color(HexBlue)
	// Sky is the lightest blue.
	Sky = lipgloss.Color(HexSky)
	// Text is near-white body text.
	Text = lipgloss.Color(HexText)
	// Muted is secondary text.
	Muted = lipgloss.Color(HexMuted)
	// Warn is the warning accent.
	Warn = lipgloss.Color(HexWarn)
	// Err is the error accent.
	Err = lipgloss.Color(HexError)
	// Dim is the deepest text tone.
	Dim = lipgloss.Color(HexDim)
)

// Styles are rebuilt by SetColorEnabled so NO_COLOR and dumb terminals get a
// clean monochrome interface.
var (
	Title      lipgloss.Style
	Subtitle   lipgloss.Style
	Body       lipgloss.Style
	MutedText  lipgloss.Style
	Accent     lipgloss.Style
	AccentBg   lipgloss.Style
	BlueText   lipgloss.Style
	SkyText    lipgloss.Style
	WarnText   lipgloss.Style
	ErrorText  lipgloss.Style
	KeyCap     lipgloss.Style
	KeyLabel   lipgloss.Style
	Panel      lipgloss.Style
	PanelHot   lipgloss.Style
	Cursor     lipgloss.Style
	Selected   lipgloss.Style
	Header     lipgloss.Style
	Footer     lipgloss.Style
	Chip       lipgloss.Style
	Danger     lipgloss.Style
	Input      lipgloss.Style
	BorderText lipgloss.Style
)

var colorEnabled = true

// SetColorEnabled switches between the full palette and plain text.
func SetColorEnabled(enabled bool) {
	colorEnabled = enabled
	buildStyles()
}

// ColorEnabled reports whether the palette is active.
func ColorEnabled() bool { return colorEnabled }

func buildStyles() {
	c := func(hex string) color.Color {
		if !colorEnabled {
			return nil
		}
		return lipgloss.Color(hex)
	}
	st := func() lipgloss.Style {
		s := lipgloss.NewStyle()
		if colorEnabled {
			s = s.Background(BG).Foreground(Text)
		}
		return s
	}
	Title = st().Foreground(c(HexText)).Bold(true)
	Subtitle = st().Foreground(c(HexMuted))
	Body = st().Foreground(c(HexText))
	MutedText = st().Foreground(c(HexMuted))
	Accent = st().Foreground(c(HexTeal))
	AccentBg = st().Foreground(c(HexBG)).Background(c(HexTeal)).Bold(true)
	BlueText = st().Foreground(c(HexBlue))
	SkyText = st().Foreground(c(HexSky))
	WarnText = st().Foreground(c(HexWarn))
	ErrorText = st().Foreground(c(HexError))
	KeyCap = st().Foreground(c(HexMint)).Bold(true)
	KeyLabel = st().Foreground(c(HexMuted))
	Panel = st().Border(lipgloss.RoundedBorder()).BorderForeground(c(HexBorder)).Padding(0, 1)
	PanelHot = Panel.BorderForeground(c(HexTeal))
	Cursor = st().Foreground(c(HexText)).Background(c(HexRaised)).Bold(true)
	Selected = st().Foreground(c(HexMint)).Background(c(HexRaised))
	Header = st().Foreground(c(HexText))
	Footer = st().Foreground(c(HexMuted))
	Chip = st().Foreground(c(HexTeal)).Background(c(HexSurface)).Padding(0, 1)
	Danger = st().Border(lipgloss.NormalBorder()).BorderForeground(c(HexError)).Padding(0, 1)
	Input = st().Foreground(c(HexMint)).Border(lipgloss.RoundedBorder()).BorderForeground(c(HexTeal)).Padding(0, 1)
	BorderText = st().Foreground(c(HexBorder))
}

func init() { buildStyles() }

// WordmarkLines returns the three-line block wordmark, colored left to right
// with the teal-to-blue gradient.
func WordmarkLines() []string {
	letters := []struct {
		rows [3]string
		col  string
	}{
		{[3]string{"█▀▀▄", "█  █", "█▄▄▀"}, HexTeal},
		{[3]string{"▀█▀", " █ ", "▀█▀"}, HexMint},
		{[3]string{"▄▀▀▀", "▀▀▀▄", "▄▄▄▀"}, HexMint},
		{[3]string{"█  █", "██▀ ", "█  █"}, HexBlue},
		{[3]string{"█▄█", " █ ", " █ "}, HexSky},
	}
	out := make([]string, 3)
	for row := 0; row < 3; row++ {
		var b strings.Builder
		for i, letter := range letters {
			text := letter.rows[row]
			if colorEnabled {
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(letter.col)).Bold(true).Render(text))
			} else {
				b.WriteString(text)
			}
			if i != len(letters)-1 {
				b.WriteByte(' ')
			}
		}
		out[row] = b.String()
	}
	return out
}

// WordmarkInline is the compact wordmark used on narrow terminals.
func WordmarkInline() string {
	mark := "▚▞"
	word := "DISKY"
	if !colorEnabled {
		return mark + " " + word
	}
	markStyled := lipgloss.NewStyle().Foreground(Teal).Bold(true).Render(mark)
	wordStyled := lipgloss.NewStyle().Foreground(Mint).Bold(true).Render(word)
	return markStyled + " " + wordStyled
}

// Wordmark renders the full 3-line mark for the dashboard.
func Wordmark() string {
	lines := WordmarkLines()
	tag := "disk space commander"
	if colorEnabled {
		tag = lipgloss.NewStyle().Foreground(Muted).Render(tag)
	}
	lines = append(lines, tag)
	return strings.Join(lines, "\n")
}

// Truncate shortens s to width columns with an ellipsis.
func Truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	if width <= 1 {
		return ansi.Truncate(s, width, "")
	}
	return ansi.Truncate(s, width, "…")
}

// TruncateLeft keeps the tail of s, which is right for filesystem paths.
func TruncateLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	if width <= 1 {
		return ansi.TruncateLeft(s, ansi.StringWidth(s)-width, "")
	}
	return "…" + ansi.TruncateLeft(s, ansi.StringWidth(s)-width+1, "")
}

// Pad right-pads a styled string to width columns.
func Pad(s string, width int) string {
	w := ansi.StringWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// Fit clips or pads s to exactly width columns and height lines. This keeps the
// alternate-screen layout stable on phone terminals that reflow aggressively.
func Fit(s string, width, height int) string {
	if width < 1 {
		width = 1
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		line = ansi.Truncate(line, width, "")
		lines[i] = Pad(line, width)
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}

// Bar renders a proportional bar with distinct filled and empty styles.
func Bar(filled, total int64, width int) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 {
		total = 1
	}
	n := 0
	if filled > 0 {
		n = int(float64(filled) / float64(total) * float64(width))
		if n < 1 {
			n = 1
		}
	}
	if n > width {
		n = width
	}
	on, off := "█", "░"
	if colorEnabled {
		return lipgloss.NewStyle().Foreground(Teal).Render(strings.Repeat(on, n)) +
			lipgloss.NewStyle().Foreground(Dim).Render(strings.Repeat(off, width-n))
	}
	return strings.Repeat(on, n) + strings.Repeat(off, width-n)
}

// Key renders one key hint as "key label".
func Key(key, label string) string {
	if !colorEnabled {
		return key + " " + label
	}
	return KeyCap.Render(key) + " " + KeyLabel.Render(label)
}

// Divider renders a horizontal rule that fills width columns.
func Divider(width int) string {
	if width < 1 {
		return ""
	}
	line := strings.Repeat("─", width)
	if colorEnabled {
		return lipgloss.NewStyle().Foreground(Border).Render(line)
	}
	return line
}

// SpinnerFrame returns a frame for index i.
func SpinnerFrame(i int) string {
	if !colorEnabled {
		frames := []string{"|", "/", "-", "\\"}
		return frames[i%len(frames)]
	}
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return lipgloss.NewStyle().Foreground(Teal).Render(frames[i%len(frames)])
}

// GradientText colors each rune along a small teal→blue gradient.
func GradientText(s string) string {
	if !colorEnabled {
		return s
	}
	stops := []string{HexTeal, HexMint, HexBlue, HexSky}
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		idx := 0
		if len(runes) > 1 {
			idx = i * (len(stops) - 1) / (len(runes) - 1)
		}
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(stops[idx])).Bold(true).Render(string(r)))
	}
	return b.String()
}

// Share returns the rounded percentage of part in total as an int.
func Share(part, total int64) int {
	if total <= 0 || part <= 0 {
		return 0
	}
	p := int(float64(part) / float64(total) * 100)
	if p < 1 {
		p = 1
	}
	if p > 100 {
		p = 100
	}
	return p
}

// Width reports the display width of a styled string.
func Width(s string) int { return ansi.StringWidth(s) }

// CellWidth measures plain text conservatively: every rune occupies at least
// one terminal cell. Terminals disagree about zero-width combining marks (a
// Bengali filename can render twice as wide as its measured width), so table
// cells built from this width never push the right-hand columns off screen.
func CellWidth(s string) int {
	s = ansi.Strip(s)
	w := 0
	for _, r := range s {
		rw := ansi.StringWidth(string(r))
		if rw < 1 {
			rw = 1
		}
		w += rw
	}
	return w
}

// TruncateCells shortens plain text to width cells using CellWidth.
func TruncateCells(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if CellWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	used := 0
	for _, r := range s {
		rw := ansi.StringWidth(string(r))
		if rw < 1 {
			rw = 1
		}
		if used+rw > width-1 {
			break
		}
		b.WriteRune(r)
		used += rw
	}
	return b.String() + "…"
}

// PadCells right-pads plain text to width cells using CellWidth.
func PadCells(s string, width int) string {
	w := CellWidth(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}
