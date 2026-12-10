// Package cli implements the dsc command line interface.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/AgentNex/Disky/internal/config"
	"github.com/AgentNex/Disky/internal/format"
	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/scan"
	"github.com/AgentNex/Disky/internal/tui"
	"github.com/AgentNex/Disky/internal/tui/theme"
)

// Build information injected with -ldflags.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// MultiFlag collects repeated flag values.
type MultiFlag []string

// String implements flag.Value.
func (m *MultiFlag) String() string { return strings.Join(*m, ",") }

// Set implements flag.Value.
func (m *MultiFlag) Set(v string) error {
	*m = append(*m, v)
	return nil
}

type flags struct {
	roots        MultiFlag
	exclude      MultiFlag
	noTUI        bool
	json         bool
	noColor      bool
	reduced      bool
	followMounts bool
	allowProt    bool
	concurrency  int
	units        string
	showVersion  bool
}

// Run executes the CLI and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "-help" {
			printHelp(stdout)
			return 0
		}
	}
	if len(args) == 0 {
		args = []string{"scan"}
	}
	command := args[0]
	if strings.HasPrefix(command, "-") {
		// Global flags without a command.
		command = "scan"
	} else {
		args = args[1:]
	}
	switch command {
	case "help", "-h", "--help":
		printHelp(stdout)
		return 0
	case "version", "--version", "-v":
		fmt.Fprintln(stdout, versionLine())
		return 0
	case "scan":
		return runScanCmd(args, stdout, stderr)
	case "roots":
		return runRootsCmd(args, stdout, stderr)
	case "config":
		return runConfigCmd(args, stdout)
	default:
		fmt.Fprintf(stderr, "dsc: unknown command %q\n\n", command)
		printHelp(stderr)
		return 2
	}
}

func versionLine() string {
	return fmt.Sprintf("dsc %s (%s, built %s, %s %s/%s)", Version, Commit, Date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

func newFlagSet(name string, stdout, stderr io.Writer) (*flag.FlagSet, *flags) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	f := &flags{concurrency: 0, units: ""}
	fs.Var(&f.roots, "root", "limit the scan to this path (repeatable)")
	fs.Var(&f.exclude, "exclude", "skip base names matching this glob (repeatable)")
	fs.BoolVar(&f.noTUI, "no-tui", false, "print a scan summary instead of opening the TUI")
	fs.BoolVar(&f.json, "json", false, "emit machine-readable JSON")
	fs.BoolVar(&f.noColor, "no-color", false, "disable colour output")
	fs.BoolVar(&f.reduced, "reduced-motion", false, "disable animation")
	fs.BoolVar(&f.followMounts, "follow-mounts", false, "cross filesystem mount boundaries")
	fs.BoolVar(&f.allowProt, "allow-protected-deletes", false, "allow deleting inside the Termux prefix (hazardous)")
	fs.IntVar(&f.concurrency, "concurrency", 0, "directory workers (1-32)")
	fs.StringVar(&f.units, "units", "", "size units: iec or si")
	fs.BoolVar(&f.showVersion, "version", false, "print the version and exit")
	fs.Usage = func() { printHelp(stderr) }
	return fs, f
}

func loadConfig(stderr io.Writer) config.Config {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "dsc: warning: %v (using defaults)\n", err)
		return config.Default()
	}
	return cfg
}

func discoverRoots(explicit []string, extra []string) []scan.Root {
	return scan.Discover(scan.DiscoverOptions{Explicit: explicit, Extra: extra})
}

func buildScanOptions(cfg config.Config, f *flags) scan.Options {
	opts := scan.Options{
		Concurrency:  cfg.Concurrency,
		FollowMounts: cfg.FollowMounts,
		Exclude:      append(append([]string{}, cfg.Exclude...), f.exclude...),
	}
	if f.concurrency > 0 {
		opts.Concurrency = f.concurrency
	}
	if opts.Concurrency <= 0 {
		opts.Concurrency = 6
	}
	if f.followMounts {
		opts.FollowMounts = true
	}
	return opts
}

func unitMode(cfg config.Config, override string) format.Units {
	if strings.EqualFold(override, "si") {
		return format.SI
	}
	if strings.EqualFold(override, "iec") {
		return format.IEC
	}
	return cfg.UnitMode()
}

func runScanCmd(args []string, stdout, stderr io.Writer) int {
	fs, f := newFlagSet("dsc scan", stdout, stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if f.showVersion {
		fmt.Fprintln(stdout, versionLine())
		return 0
	}
	cfg := loadConfig(stderr)
	roots := discoverRoots(f.roots, cfg.Roots)
	included := scan.IncludedRoots(roots)
	opts := buildScanOptions(cfg, f)
	units := unitMode(cfg, f.units)

	if len(included) == 0 {
		fmt.Fprintln(stderr, "dsc: no readable storage roots found.")
		for _, r := range roots {
			fmt.Fprintf(stderr, "  %-10s %s (%s)\n", r.Status, r.Path, r.Note)
		}
		fmt.Fprintln(stderr, "\nIf shared storage is missing, run termux-setup-storage and grant access.")
		return 1
	}

	if f.noTUI || f.json {
		opts.Roots = included
		sc := scan.New(opts)
		stats := sc.Run(context.Background())
		if f.json {
			payload := map[string]any{
				"roots":    roots,
				"stats":    stats,
				"top_dirs": sc.Index().TopDirs()[:min(10, len(sc.Index().TopDirs()))],
			}
			enc := json.NewEncoder(stdout)
			enc.SetIndent("", "  ")
			if err := enc.Encode(payload); err != nil {
				fmt.Fprintf(stderr, "dsc: %v\n", err)
				return 1
			}
			return 0
		}
		printSummary(stdout, roots, stats, sc.Index(), units)
		return 0
	}

	colorEnabled := !f.noColor && os.Getenv("NO_COLOR") == "" && cfg.ColorMode != "none"
	tuiTheme(colorEnabled)

	guard := fsinfo.NewGuard(rootPaths(included), protectedPaths(), []string{fsinfo.ExecutablePath()}, f.allowProt)

	model := tui.New(tui.Options{
		Version:    Version,
		Found:      roots,
		Included:   included,
		Config:     cfg,
		ScanOpts:   opts,
		Guard:      guard,
		Reduced:    f.reduced || cfg.ReducedMotion,
		Units:      units,
		NoColor:    !colorEnabled,
		AllowProt:  f.allowProt,
		Executable: fsinfo.ExecutablePath(),
	})

	p := tea.NewProgram(model)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		p.Quit()
	}()
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(stderr, "dsc: %v\n", err)
		return 1
	}
	return 0
}

func runRootsCmd(args []string, stdout, stderr io.Writer) int {
	fs, f := newFlagSet("dsc roots", stdout, stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	cfg := loadConfig(stderr)
	roots := discoverRoots(f.roots, cfg.Roots)
	if f.json {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(roots); err != nil {
			return 1
		}
		return 0
	}
	units := unitMode(cfg, f.units)
	fmt.Fprintf(stdout, "Disky storage roots — all storage accessible to Termux\n\n")
	labelW := 22
	for _, r := range roots {
		if n := len(r.Label); n > labelW && n <= 34 {
			labelW = n
		}
	}
	for _, r := range roots {
		mark := "○"
		if r.Included() {
			mark = "●"
		}
		fmt.Fprintf(stdout, "%s %-10s %-*s %s\n", mark, r.Status, labelW, r.Label, r.Path)
		if r.Note != "" {
			fmt.Fprintf(stdout, "%s %-10s %s\n", " ", "", r.Note)
		}
	}
	included := scan.IncludedRoots(roots)
	fmt.Fprintf(stdout, "\n%d included · %d candidates · %s\n", len(included), len(roots), units)
	return 0
}

func runConfigCmd(args []string, stdout io.Writer) int {
	if len(args) > 0 && args[0] == "path" {
		path, err := config.Path()
		if err != nil {
			fmt.Fprintln(stdout, err)
			return 1
		}
		fmt.Fprintln(stdout, path)
		return 0
	}
	path, err := config.Path()
	if err != nil {
		fmt.Fprintln(stdout, err)
		return 1
	}
	fmt.Fprintf(stdout, "config file: %s\n", path)
	fmt.Fprintln(stdout, "create it with:\n\n  {\n    \"reduced_motion\": false,\n    \"follow_mounts\": false,\n    \"units\": \"iec\",\n    \"concurrency\": 6,\n    \"exclude\": [\"node_modules\"]\n  }")
	return 0
}

func printSummary(w io.Writer, roots []scan.Root, stats scan.Stats, idx *scan.Index, units format.Units) {
	fmt.Fprintf(w, "Disky scan summary\n\n")
	for _, r := range roots {
		fmt.Fprintf(w, "  %-10s %s\n", r.Status, r.Path)
	}
	fmt.Fprintf(w, "\ntotal      %s\nfiles      %s\ndirs       %s\nunreadable %d\nskipped    %d\nroots      %d\nelapsed    %s\ncomplete   %v\n",
		format.Size(stats.Size, units), format.Count(stats.Files), format.Count(stats.Dirs),
		stats.Errors, stats.Skipped, stats.Roots, format.Duration(stats.Elapsed), stats.Complete)

	dirs := idx.TopDirs()
	if len(dirs) > 0 {
		fmt.Fprintf(w, "\nlargest directories\n")
		for i, d := range dirs {
			if i >= 8 {
				break
			}
			fmt.Fprintf(w, "  %10s  %s\n", format.Size(d.Size, units), idx.Path(d.ID))
		}
	}
	files := idx.TopFiles()
	if len(files) > 0 {
		fmt.Fprintf(w, "\nlargest files\n")
		for i, f := range files {
			if i >= 8 {
				break
			}
			fmt.Fprintf(w, "  %10s  %s\n", format.Size(f.Size, units), idx.Path(f.ID))
		}
	}
}

func rootPaths(roots []scan.Root) []string {
	out := make([]string, 0, len(roots))
	for _, r := range roots {
		out = append(out, r.Path)
	}
	return out
}

func protectedPaths() []string {
	var out []string
	if prefix := os.Getenv("PREFIX"); prefix != "" {
		out = append(out, prefix)
	}
	return out
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, `Disky — %s

Usage:
  dsc                 open the dashboard and scan all accessible storage
  dsc scan [flags]    scan and open the TUI (same as dsc)
  dsc roots [--json]  list discovered storage roots
  dsc config [path]   show the configuration file location
  dsc version         print version information

Scan flags:
  --root PATH              limit the scan to PATH (repeatable)
  --exclude GLOB           skip base names matching GLOB (repeatable)
  --no-tui                 print a scan summary instead of the TUI
  --json                   emit JSON (implies --no-tui)
  --concurrency N          directory workers, 1-32
  --follow-mounts          cross mounted filesystems
  --units iec|si           size units
  --reduced-motion         disable animation
  --no-color               disable colour
  --allow-protected-deletes  permit deletions inside $PREFIX (hazardous)

Keys: ? for the in-app shortcut overlay, q to quit.

Storage scope: all storage readable by this Termux process. Android scoped
storage and other apps' private data are not accessible without root.

Full usage and safety model: https://github.com/AgentNex/Disky
`, versionLine())
}

func tuiTheme(enabled bool) { theme.SetColorEnabled(enabled) }

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
