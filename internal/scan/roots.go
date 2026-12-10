package scan

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/AgentNex/Disky/internal/fsinfo"
)

// RootStatus describes what Disky decided about a discovered storage root.
type RootStatus string

const (
	// StatusIncluded means the root is scanned.
	StatusIncluded RootStatus = "included"
	// StatusCovered means the root lies inside another included root and is
	// therefore counted through it.
	StatusCovered RootStatus = "covered"
	// StatusUnreadable means the root exists but the process cannot read it.
	StatusUnreadable RootStatus = "unreadable"
	// StatusMissing means the root path does not exist.
	StatusMissing RootStatus = "missing"
	// StatusSkipped means the path is a pseudo-filesystem Disky refuses to scan.
	StatusSkipped RootStatus = "skipped"
)

// Root is one storage root candidate.
type Root struct {
	Path      string
	Label     string
	Source    string // home, prefix, app-data, shared, external, configured
	Status    RootStatus
	CoveredBy string
	Note      string
}

// Included reports whether the root is scanned.
func (r Root) Included() bool { return r.Status == StatusIncluded }

// DiscoverOptions configures root discovery.
type DiscoverOptions struct {
	// Explicit limits scanning to exactly these roots (from --root). Auto
	// discovery is skipped when it is non-empty.
	Explicit []string
	// Extra roots come from the user configuration and are added to the
	// automatically discovered roots.
	Extra []string
	// Home overrides $HOME (tests).
	Home string
	// Prefix overrides $PREFIX (tests).
	Prefix string
}

// Discover finds every storage root accessible to the Termux process and
// reduces overlapping candidates to a maximal, non-duplicated set.
func Discover(opts DiscoverOptions) []Root {
	home := opts.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	prefix := opts.Prefix
	if prefix == "" {
		prefix = os.Getenv("PREFIX")
	}
	home = filepath.Clean(home)

	var cands []Root
	add := func(path, label, source string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		cands = append(cands, Root{Path: filepath.Clean(path), Label: label, Source: source})
	}

	if len(opts.Explicit) > 0 {
		for _, p := range opts.Explicit {
			add(p, "explicit root", "configured")
		}
		return resolveCandidates(cands)
	}

	for _, p := range opts.Extra {
		add(p, "configured root", "configured")
	}

	if appData := termuxAppData(prefix); appData != "" {
		add(appData, "Termux app data", "app-data")
	}

	storageDir := filepath.Join(home, "storage")
	if entries, err := os.ReadDir(storageDir); err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			target := filepath.Join(storageDir, name)
			resolved, err := filepath.EvalSymlinks(target)
			if err != nil || !fsinfo.IsDir(resolved) {
				// A broken Termux storage link is worth reporting.
				cands = append(cands, Root{
					Path: target, Label: "storage link " + name, Source: "shared",
					Status: StatusMissing, Note: "termux-setup-storage has not created a usable link",
				})
				continue
			}
			label := "shared storage"
			source := "shared"
			switch name {
			case "shared":
				label = "Android shared storage"
			case "external-1":
				label = "external storage"
				source = "external"
			default:
				label = "shared storage · " + name
			}
			add(resolved, label, source)
		}
	}

	if home != "" && home != "." && home != "/" {
		add(home, "Termux home", "home")
	}
	if prefix != "" && prefix != "/" {
		add(prefix, "Termux prefix", "prefix")
	}

	return resolveCandidates(cands)
}

// termuxAppData derives /data/data/com.termux from $PREFIX.
func termuxAppData(prefix string) string {
	prefix = filepath.Clean(prefix)
	if prefix == "" || prefix == "." || prefix == "/" {
		return ""
	}
	if filepath.Base(prefix) != "usr" || filepath.Base(filepath.Dir(prefix)) != "files" {
		return ""
	}
	return filepath.Dir(filepath.Dir(prefix))
}

// resolveCandidates canonicalizes candidates, drops overlaps and marks the ones
// that are covered by a broader root.
func resolveCandidates(cands []Root) []Root {
	type prepared struct {
		root     Root
		resolved string
		depth    int
	}
	var preparedList []prepared
	seen := map[string]bool{}

	for _, c := range cands {
		resolved, err := fsinfo.Resolve(c.Path)
		if err != nil {
			resolved = c.Path
		}
		if seen[resolved] {
			continue
		}
		seen[resolved] = true
		if fsinfo.IsDangerousSystemPath(resolved) {
			c.Status = StatusSkipped
			c.Note = "virtual or system filesystem, not user storage"
			preparedList = append(preparedList, prepared{root: c, resolved: resolved, depth: pathDepth(resolved)})
			continue
		}
		preparedList = append(preparedList, prepared{root: c, resolved: resolved, depth: pathDepth(resolved)})
	}

	// Shallow paths first so a container root claims its children.
	sort.SliceStable(preparedList, func(i, j int) bool {
		if preparedList[i].depth != preparedList[j].depth {
			return preparedList[i].depth < preparedList[j].depth
		}
		if preparedList[i].root.Source == "configured" && preparedList[j].root.Source != "configured" {
			return true
		}
		return preparedList[i].resolved < preparedList[j].resolved
	})

	var out []Root
	var included []string

	for _, p := range preparedList {
		c := p.root
		if c.Status == StatusSkipped {
			out = append(out, c)
			continue
		}
		c.Path = p.resolved

		if c.Status == StatusMissing {
			out = append(out, c)
			continue
		}

		covered := ""
		for _, root := range included {
			if fsinfo.IsWithin(root, p.resolved) {
				covered = root
				break
			}
		}
		if covered != "" {
			c.Status = StatusCovered
			c.CoveredBy = covered
			c.Note = "already counted inside a broader root"
			out = append(out, c)
			continue
		}

		if !fsinfo.Exists(p.resolved) || !fsinfo.IsDir(p.resolved) {
			c.Status = StatusMissing
			if c.Note == "" {
				c.Note = "path does not exist"
			}
			out = append(out, c)
			continue
		}
		if !fsinfo.Readable(p.resolved) {
			c.Status = StatusUnreadable
			c.Note = "permission denied by Android or the filesystem"
			out = append(out, c)
			continue
		}
		c.Status = StatusIncluded
		if c.Note == "" {
			c.Note = "readable"
		}
		included = append(included, p.resolved)
		out = append(out, c)
	}

	// Included roots first, then the rest by path for a stable UI.
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Status == StatusIncluded) != (out[j].Status == StatusIncluded) {
			return out[i].Status == StatusIncluded
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func pathDepth(p string) int { return strings.Count(filepath.Clean(p), string(filepath.Separator)) }

// IncludedRoots filters the discovery result to scanned roots.
func IncludedRoots(roots []Root) []Root {
	out := make([]Root, 0, len(roots))
	for _, r := range roots {
		if r.Included() {
			out = append(out, r)
		}
	}
	return out
}
