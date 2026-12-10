// Package delete plans, confirms and executes deletion of reviewed targets.
package delete

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/selection"
)

// Target is one path in a deletion plan.
type Target struct {
	Path  string
	Size  int64
	IsDir bool
	Items int64
	// Err is set when the guard rejected the path.
	Err error
}

// Valid reports whether the target can be deleted.
func (t Target) Valid() bool { return t.Err == nil }

// Plan is the reviewed deletion set.
type Plan struct {
	Targets       []Target
	InvalidCount  int
	ValidCount    int
	TotalSize     int64
	TotalItems    int64
	Overlaps      int
	RequireTyped  bool
	Strict        bool
	Phrase        string
	LargestTarget string
}

// BuildPlan validates every selected item. It never touches the filesystem
// beyond path resolution.
func BuildPlan(guard *fsinfo.Guard, items []selection.Item) Plan {
	plan := Plan{Phrase: "DELETE"}
	var maxSize int64
	for _, item := range items {
		t := Target{Path: item.Path, Size: item.Size, IsDir: item.IsDir, Items: item.Items}
		t.Err = guard.ValidateDelete(item.Path)
		if t.Err != nil {
			plan.InvalidCount++
		} else {
			plan.ValidCount++
			plan.TotalSize += item.Size
			plan.TotalItems += item.Items
			if item.Size > maxSize {
				maxSize = item.Size
				plan.LargestTarget = item.Path
			}
		}
		plan.Targets = append(plan.Targets, t)
	}
	// Typed confirmation for broad or large operations.
	if plan.ValidCount > 20 || plan.TotalSize > 512<<20 || plan.TotalItems > 500 {
		plan.RequireTyped = true
	}
	for _, t := range plan.Targets {
		if t.Valid() && t.IsDir && t.Items > 500 {
			plan.RequireTyped = true
		}
	}
	return plan
}

func sizeOf(targets []Target) int64 {
	var max int64
	for _, t := range targets {
		if t.Size > max {
			max = t.Size
		}
	}
	return max
}

// Valid returns the deletable targets.
func (p Plan) Valid() []Target {
	out := make([]Target, 0, p.ValidCount)
	for _, t := range p.Targets {
		if t.Valid() {
			out = append(out, t)
		}
	}
	return out
}

// Confirmation is the typed-confirmation state machine. Small operations are
// confirmed with a single explicit key; broad ones require typing the phrase.
type Confirmation struct {
	plan  Plan
	typed []rune
}

// NewConfirmation starts a confirmation for the plan.
func NewConfirmation(plan Plan) *Confirmation {
	return &Confirmation{plan: plan}
}

// Phrase is the text the user must type when required.
func (c *Confirmation) Phrase() string { return c.plan.Phrase }

// NeedsTyping reports whether typing is required.
func (c *Confirmation) NeedsTyping() bool { return c.plan.RequireTyped || c.plan.Strict }

// Type appends a character.
func (c *Confirmation) Type(r rune) {
	if !c.NeedsTyping() || len(c.typed) >= 32 {
		return
	}
	c.typed = append(c.typed, r)
}

// Backspace removes the last character.
func (c *Confirmation) Backspace() {
	if len(c.typed) > 0 {
		c.typed = c.typed[:len(c.typed)-1]
	}
}

// Typed returns what the user has entered.
func (c *Confirmation) Typed() string { return string(c.typed) }

// Ready reports whether the operation may proceed.
func (c *Confirmation) Ready() bool {
	if c.plan.ValidCount == 0 {
		return false
	}
	if !c.NeedsTyping() {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(string(c.typed)), c.plan.Phrase)
}

// Failure describes one failed removal.
type Failure struct {
	Path  string
	Error string
}

// Result reports what was actually removed.
type Result struct {
	Deleted  int
	Failed   int
	Missing  int
	Freed    int64
	Errors   []Failure
	Started  time.Time
	Finished time.Time
}

// Execute revalidates and removes each target. It never follows a symlink: a
// selected link removes only the link itself.
func Execute(ctx context.Context, guard *fsinfo.Guard, targets []Target) Result {
	res := Result{Started: time.Now()}
	for _, t := range targets {
		if ctx.Err() != nil {
			res.Errors = append(res.Errors, Failure{Path: t.Path, Error: "canceled"})
			res.Failed++
			continue
		}
		// Revalidate immediately before touching the filesystem: the tree may
		// have changed since the plan was built.
		if err := guard.ValidateDelete(t.Path); err != nil {
			res.Errors = append(res.Errors, Failure{Path: t.Path, Error: err.Error()})
			res.Failed++
			continue
		}
		if _, err := os.Lstat(t.Path); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				res.Missing++
				continue
			}
			res.Failed++
			res.Errors = append(res.Errors, Failure{Path: t.Path, Error: err.Error()})
			continue
		}
		if err := os.RemoveAll(t.Path); err != nil {
			res.Failed++
			res.Errors = append(res.Errors, Failure{Path: t.Path, Error: err.Error()})
			continue
		}
		res.Deleted++
		res.Freed += t.Size
	}
	res.Finished = time.Now()
	return res
}

// Summarise renders a one-line result for the UI.
func (r Result) Summarise() string {
	parts := []string{fmt.Sprintf("removed %d", r.Deleted)}
	if r.Failed > 0 {
		parts = append(parts, fmt.Sprintf("failed %d", r.Failed))
	}
	if r.Missing > 0 {
		parts = append(parts, fmt.Sprintf("already gone %d", r.Missing))
	}
	return strings.Join(parts, " · ")
}
