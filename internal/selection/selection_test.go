package selection

import (
	"path/filepath"
	"testing"
)

func TestToggleAndTotals(t *testing.T) {
	s := New()
	if !s.Toggle(Item{Path: "/a/b", Size: 10}) {
		t.Fatal("first toggle should select")
	}
	if s.Len() != 1 || !s.Has("/a/b") {
		t.Fatal("item not selected")
	}
	if s.Toggle(Item{Path: "/a/b", Size: 10}) {
		t.Fatal("second toggle should deselect")
	}
	if s.Len() != 0 {
		t.Fatal("still selected")
	}
	s.AddAll([]Item{{Path: "/x", Size: 5}, {Path: "/y", Size: 7}})
	n, size := s.Totals()
	if n != 2 || size != 12 {
		t.Fatalf("totals = %d/%d", n, size)
	}
	s.Clear()
	if s.Len() != 0 {
		t.Fatal("clear failed")
	}
}

func TestEffectiveRemovesDescendants(t *testing.T) {
	s := New()
	s.AddAll([]Item{
		{Path: "/data/dir", Size: 100, IsDir: true},
		{Path: "/data/dir/child.txt", Size: 20},
		{Path: "/data/dir/sub", Size: 30, IsDir: true},
		{Path: "/data/file.bin", Size: 7},
	})
	eff := s.Effective()
	if len(eff) != 2 {
		t.Fatalf("effective = %+v", eff)
	}
	n, size, overlaps := s.EffectiveTotals()
	if n != 2 || size != 107 || overlaps != 2 {
		t.Fatalf("totals = %d %d %d", n, size, overlaps)
	}
	// A path with a common prefix but no separator must not be treated as a
	// descendant.
	s2 := New()
	s2.Add(Item{Path: "/data/foo", Size: 1, IsDir: true})
	s2.Add(Item{Path: "/data/foobar", Size: 1})
	if len(s2.Effective()) != 2 {
		t.Fatal("sibling with shared prefix must not be covered")
	}
}

func TestSiblingDirectories(t *testing.T) {
	s := New()
	s.Add(Item{Path: filepath.Join("/tmp", "a"), IsDir: true, Size: 10})
	s.Add(Item{Path: filepath.Join("/tmp", "b"), IsDir: true, Size: 20})
	if len(s.Effective()) != 2 {
		t.Fatal("siblings are independent")
	}
}
