package format

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestSize(t *testing.T) {
	tests := []struct {
		in   int64
		unit Units
		want string
	}{
		{0, IEC, "0 B"},
		{-5, IEC, "0 B"},
		{1, IEC, "1 B"},
		{1023, IEC, "1023 B"},
		{1024, IEC, "1.00 KiB"},
		{1536, IEC, "1.50 KiB"},
		{10 * 1024, IEC, "10.0 KiB"},
		{100 * 1024, IEC, "100 KiB"},
		{1024 * 1024, IEC, "1.00 MiB"},
		{3 * 1024 * 1024 * 1024, IEC, "3.00 GiB"},
		{1000, SI, "1.00 KB"},
		{math.MaxInt64, IEC, "8.00 EiB"},
	}
	for _, tc := range tests {
		if got := Size(tc.in, tc.unit); got != tc.want {
			t.Errorf("Size(%d,%v) = %q, want %q", tc.in, tc.unit, got, tc.want)
		}
	}
}

func TestSizeValueParts(t *testing.T) {
	v, u := SizeValue(1536, IEC)
	if v != "1.50" || u != "KiB" {
		t.Fatalf("got %q %q", v, u)
	}
	if v, u := SizeValue(0, SI); v != "0" || u != "B" {
		t.Fatalf("unexpected %q %q", v, u)
	}
}

func TestCount(t *testing.T) {
	cases := map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1234: "-1,234"}
	for in, want := range cases {
		if got := Count(in); got != want {
			t.Errorf("Count(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0:                           "0ms",
		450 * time.Millisecond:      "450ms",
		3200 * time.Millisecond:     "3.2s",
		65 * time.Second:            "1m05s",
		2*time.Hour + 5*time.Minute: "2h05m",
	}
	for in, want := range cases {
		if got := Duration(in); got != want {
			t.Errorf("Duration(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestDateZero(t *testing.T) {
	if got := Date(time.Time{}); got != "—" {
		t.Fatalf("got %q", got)
	}
	ts := time.Date(2026, 12, 10, 9, 30, 0, 0, time.UTC)
	if got := Date(ts); !strings.Contains(got, "2026-12-10") {
		t.Fatalf("got %q", got)
	}
}

func TestBar(t *testing.T) {
	if got := Bar(0, 100, 5); got != "░░░░░" {
		t.Fatalf("got %q", got)
	}
	if got := Bar(100, 100, 5); got != "█████" {
		t.Fatalf("got %q", got)
	}
	if got := Bar(1, 1000000, 4); got != "█░░░" {
		t.Fatalf("empty bar should show a minimum sliver, got %q", got)
	}
	if got := Bar(5, 10, 0); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestPercent(t *testing.T) {
	if got := Percent(0, 0); got != "0%" {
		t.Fatalf("got %q", got)
	}
	if got := Percent(50, 100); got != "50%" {
		t.Fatalf("got %q", got)
	}
	if got := Percent(200, 100); got != "100%" {
		t.Fatalf("got %q", got)
	}
}
