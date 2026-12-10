// Package format renders human-friendly sizes, counts, times and paths.
package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Units selects the base used for human readable sizes.
type Units int

const (
	// IEC uses powers of 1024 with B, KiB, MiB ... suffixes.
	IEC Units = iota
	// SI uses powers of 1000 with B, KB, MB ... suffixes.
	SI
)

func (u Units) String() string {
	if u == SI {
		return "SI"
	}
	return "IEC"
}

func (u Units) base() float64 {
	if u == SI {
		return 1000
	}
	return 1024
}

func (u Units) suffixes() []string {
	if u == SI {
		return []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}
	}
	return []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
}

// Size renders a byte count such as "1.4 GiB". Negative values are clamped to
// zero. The value is deliberately compact: three significant digits at most.
func Size(bytes int64, u Units) string {
	if bytes <= 0 {
		return "0 " + u.suffixes()[0]
	}
	base := u.base()
	f := float64(bytes)
	i := 0
	suf := u.suffixes()
	for f >= base && i < len(suf)-1 {
		f /= base
		i++
	}
	return formatScaled(f, i, suf[i])
}

// SizeValue and SizeSuffix split a size into its numeric text and unit, which
// lets the TUI right-align sizes and style the unit separately.
func SizeValue(bytes int64, u Units) (string, string) {
	if bytes <= 0 {
		return "0", u.suffixes()[0]
	}
	base := u.base()
	f := float64(bytes)
	i := 0
	suf := u.suffixes()
	for f >= base && i < len(suf)-1 {
		f /= base
		i++
	}
	return formatNumber(f, i), suf[i]
}

func formatScaled(f float64, step int, unit string) string {
	return formatNumber(f, step) + " " + unit
}

func formatNumber(f float64, step int) string {
	switch {
	case step == 0:
		return strconv.FormatInt(int64(f+0.5), 10)
	case f >= 100:
		return strconv.FormatInt(int64(f+0.5), 10)
	case f >= 10:
		return strconv.FormatFloat(f, 'f', 1, 64)
	default:
		return strconv.FormatFloat(f, 'f', 2, 64)
	}
}

// Count renders integers with thousands separators for readability.
func Count(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Duration renders an elapsed time compactly, e.g. "3.2s", "1m05s".
func Duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	if d < time.Hour {
		m := int(d.Minutes())
		s := int(d.Seconds()) - m*60
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) - h*60
	return fmt.Sprintf("%dh%02dm", h, m)
}

// Date renders a modification time as a compact local timestamp.
func Date(t time.Time) string {
	if t.IsZero() || t.Unix() <= 0 {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04")
}

// Percent renders a ratio 0..1 as a rounded percentage without decimals.
func Percent(part, total int64) string {
	if total <= 0 || part <= 0 {
		return "0%"
	}
	p := float64(part) / float64(total) * 100
	if p > 100 {
		p = 100
	}
	if p < 0.1 {
		return "<0.1%"
	}
	return strconv.FormatInt(int64(math.Round(p)), 10) + "%"
}

// Bar renders a proportional unicode bar of the given cell width.
func Bar(part, total int64, width int) string {
	if width <= 0 {
		return ""
	}
	if total <= 0 || part <= 0 {
		return strings.Repeat("░", width)
	}
	filled := int(math.Round(float64(part) / float64(total) * float64(width)))
	if filled < 1 {
		filled = 1
	}
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}
