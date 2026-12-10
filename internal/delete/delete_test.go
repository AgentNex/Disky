package delete

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/AgentNex/Disky/internal/fsinfo"
	"github.com/AgentNex/Disky/internal/selection"
)

func fixtureGuard(t *testing.T) (*fsinfo.Guard, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "dir", "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dir/a.txt", "dir/sub/b.txt", "loose.bin"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("0123456789"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return fsinfo.NewGuard([]string{root}, nil, nil, false), root
}

func TestBuildPlanRejectsUnsafe(t *testing.T) {
	guard, root := fixtureGuard(t)
	outside := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := BuildPlan(guard, []selection.Item{
		{Path: filepath.Join(root, "loose.bin"), Size: 10},
		{Path: outside, Size: 1},
		{Path: root, Size: 1000, IsDir: true},
	})
	if plan.ValidCount != 1 || plan.InvalidCount != 2 {
		t.Fatalf("plan counts = %d valid, %d invalid", plan.ValidCount, plan.InvalidCount)
	}
	if plan.TotalSize != 10 {
		t.Fatalf("size = %d", plan.TotalSize)
	}
}

func TestConfirmationStateMachine(t *testing.T) {
	small := Plan{Phrase: "DELETE", ValidCount: 1}
	c := NewConfirmation(small)
	if c.NeedsTyping() || !c.Ready() {
		t.Fatal("small plan should be ready without typing")
	}

	big := Plan{Phrase: "DELETE", ValidCount: 30, RequireTyped: true, TotalSize: 1 << 30}
	c2 := NewConfirmation(big)
	if !c2.NeedsTyping() || c2.Ready() {
		t.Fatal("large plan must require typing")
	}
	for _, r := range "DELET" {
		c2.Type(r)
	}
	if c2.Ready() {
		t.Fatal("partial phrase must not be ready")
	}
	c2.Type('E')
	if !c2.Ready() {
		t.Fatalf("phrase %q should be ready", c2.Typed())
	}
	c2.Backspace()
	if c2.Ready() {
		t.Fatal("edited phrase must not be ready")
	}

	empty := Plan{Phrase: "DELETE"}
	if NewConfirmation(empty).Ready() {
		t.Fatal("empty plan must never be ready")
	}
}

func TestExecuteDeletesOnlyTargets(t *testing.T) {
	guard, root := fixtureGuard(t)
	items := []selection.Item{
		{Path: filepath.Join(root, "dir"), Size: 20, IsDir: true, Items: 3},
		{Path: filepath.Join(root, "loose.bin"), Size: 10},
		{Path: filepath.Join(root, "dir", "a.txt"), Size: 10},
	}
	plan := BuildPlan(guard, items)
	res := Execute(context.Background(), guard, plan.Valid())
	if res.Deleted != 2 || res.Failed != 0 {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Lstat(filepath.Join(root, "dir")); !os.IsNotExist(err) {
		t.Fatal("directory should be gone")
	}
	if _, err := os.Lstat(filepath.Join(root, "loose.bin")); !os.IsNotExist(err) {
		t.Fatal("file should be gone")
	}
	if res.Freed != 30 {
		t.Fatalf("freed = %d", res.Freed)
	}
	if res.Summarise() == "" {
		t.Fatal("summary empty")
	}
}

func TestExecuteDoesNotFollowSymlinks(t *testing.T) {
	guard, root := fixtureGuard(t)
	outside := t.TempDir()
	target := filepath.Join(outside, "keep.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unsupported: %v", err)
	}
	plan := BuildPlan(guard, []selection.Item{{Path: link, Size: 1}})
	if plan.ValidCount != 1 {
		t.Fatalf("symlink inside root should be a valid target: %+v", plan.Targets)
	}
	res := Execute(context.Background(), guard, plan.Valid())
	if res.Deleted != 1 {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatal("link should be removed")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal("symlink target must not be deleted")
	}
}

func TestExecuteReportsMissing(t *testing.T) {
	guard, root := fixtureGuard(t)
	gone := filepath.Join(root, "gone.bin")
	plan := BuildPlan(guard, []selection.Item{{Path: gone, Size: 5}})
	res := Execute(context.Background(), guard, plan.Valid())
	if res.Missing != 1 || res.Failed != 0 {
		t.Fatalf("result = %+v", res)
	}
}

func TestExecuteCanceled(t *testing.T) {
	guard, root := fixtureGuard(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	plan := BuildPlan(guard, []selection.Item{{Path: filepath.Join(root, "loose.bin"), Size: 1}})
	res := Execute(ctx, guard, plan.Valid())
	if res.Deleted != 0 || res.Failed != 1 {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(root, "loose.bin")); err != nil {
		t.Fatal("canceled delete must not remove files")
	}
}

func TestTypedThreshold(t *testing.T) {
	guard, root := fixtureGuard(t)
	var items []selection.Item
	for i := 0; i < 21; i++ {
		items = append(items, selection.Item{Path: filepath.Join(root, "loose.bin"), Size: 1})
	}
	plan := BuildPlan(guard, items)
	if !plan.RequireTyped {
		t.Fatal("21 targets should require typed confirmation")
	}
	huge := BuildPlan(guard, []selection.Item{{Path: filepath.Join(root, "dir"), Size: 600 << 20, IsDir: true}})
	if !huge.RequireTyped {
		t.Fatal("600 MiB deletion should require typed confirmation")
	}
}
