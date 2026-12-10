// Package selection tracks a multi-selection of files and directories.
package selection

import (
	"path/filepath"
	"sort"
)

// Item is one selectable filesystem entry.
type Item struct {
	Path  string
	Size  int64
	IsDir bool
	// Items is the number of entries contained in a directory, used to warn
	// before large recursive deletions.
	Items int64
}

// Selection is an ordered-free set keyed by cleaned absolute path.
type Selection struct {
	items map[string]Item
}

// New creates an empty selection.
func New() *Selection { return &Selection{items: map[string]Item{}} }

func key(path string) string { return filepath.Clean(path) }

// Toggle adds or removes an item and reports whether it is now selected.
func (s *Selection) Toggle(item Item) bool {
	k := key(item.Path)
	if _, ok := s.items[k]; ok {
		delete(s.items, k)
		return false
	}
	item.Path = k
	s.items[k] = item
	return true
}

// Add inserts an item.
func (s *Selection) Add(item Item) {
	item.Path = key(item.Path)
	s.items[item.Path] = item
}

// AddAll inserts several items at once.
func (s *Selection) AddAll(items []Item) {
	for _, it := range items {
		s.Add(it)
	}
}

// Remove deletes an item from the selection.
func (s *Selection) Remove(path string) { delete(s.items, key(path)) }

// Has reports whether path is selected.
func (s *Selection) Has(path string) bool {
	_, ok := s.items[key(path)]
	return ok
}

// Get returns the selected item.
func (s *Selection) Get(path string) (Item, bool) {
	it, ok := s.items[key(path)]
	return it, ok
}

// Clear empties the selection.
func (s *Selection) Clear() { s.items = map[string]Item{} }

// Len returns the number of selected entries.
func (s *Selection) Len() int { return len(s.items) }

// Items returns every selected item sorted by path.
func (s *Selection) Items() []Item {
	out := make([]Item, 0, len(s.items))
	for _, it := range s.items {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Totals returns the number of selected entries and their naive combined size
// (which may double count nested selections).
func (s *Selection) Totals() (count int, size int64) {
	for _, it := range s.items {
		size += it.Size
	}
	return len(s.items), size
}

// Effective returns the targets that would actually be removed: any item whose
// ancestor is also selected is dropped, because removing the ancestor covers
// it. This prevents double counting and duplicate delete operations.
func (s *Selection) Effective() []Item {
	items := s.Items()
	out := make([]Item, 0, len(items))
	for _, it := range items {
		if s.hasSelectedAncestor(it.Path) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (s *Selection) hasSelectedAncestor(path string) bool {
	dir := filepath.Dir(path)
	for dir != path && dir != "." && dir != string(filepath.Separator) {
		if _, ok := s.items[dir]; ok {
			return true
		}
		next := filepath.Dir(dir)
		if next == dir {
			break
		}
		dir = next
	}
	return false
}

// EffectiveTotals returns the deduplicated count and size plus the number of
// selected entries that are already covered by a selected parent.
func (s *Selection) EffectiveTotals() (count int, size int64, overlaps int) {
	eff := s.Effective()
	for _, it := range eff {
		size += it.Size
	}
	return len(eff), size, len(s.items) - len(eff)
}

// Covered returns selected items that are nested inside another selection.
func (s *Selection) Covered() []Item {
	var out []Item
	for _, it := range s.Items() {
		if s.hasSelectedAncestor(it.Path) {
			out = append(out, it)
		}
	}
	return out
}
