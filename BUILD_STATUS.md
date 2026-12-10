# Build status

Last verified: 2026-12-10, on the device that built v1.0.0.

## Environment

| Item | Value |
| --- | --- |
| Device | Android (aarch64), Termux |
| Go | go1.27.4 android/arm64 |
| Terminal | tmux on Termux, xterm-256color |
| Shared storage | `/storage/emulated/0` readable (~8.3 GiB) |
| Termux app data | `/data/data/com.termux` readable (~5.1 GiB) |
| External files | `/storage/0403-0201/Android/data/com.termux/files` readable |
| Git remote | `github.com/AgentNex/Disky` (public) |

## Libraries

| Choice | Why |
| --- | --- |
| `charm.land/bubbletea/v2` v2.3.0 | Maintained successor of Bubble Tea; key handling and message loop; works on Termux without CGO. |
| `charm.land/lipgloss/v2` v2.1.1 | Style/palette primitives that respect `--no-color`. |

Bubbles was deliberately not used: the list/table it ships is optimised for tall
desktop panes and its filtering, paging and selection model fought the
multi-panel dashboard. The browser, ranking panels and overlays are rendered by
about 1,000 lines of layout code in `internal/tui/view.go`, which made exact
frame sizing (no wrapping, no stray tabs, fixed width) testable.

Everything else is the Go standard library.

## Architecture

```
cmd/dsc            tiny main
internal/cli       flags, commands, JSON/no-TUI output
internal/scan      root discovery, parallel walk, compact index
internal/fsinfo    allocated-size helpers, deletion guard
internal/selection set of paths, nesting/overlap collapse
internal/delete    plan, typed confirmation, execution
internal/config    JSON config with safe defaults
internal/tui       model, keys, renderers
internal/tui/theme palette, styles, wordmark, width helpers
internal/format    sizes, counts, durations, percentages
```

Key decisions:

- **Compact index, not a pointer tree.** `Node{Parent, FirstChild, NextSibling,
  Size, Apparent, Files, Dirs, Kind, Flags, Root}` in a slice capped at
  2,000,000 nodes. A 200k-file scan uses ~60–80 MiB of heap instead of several
  hundred.
- **Allocated sizes.** `st_blocks * 512` via a `//go:build unix` file, with
  apparent size kept alongside and shown in details. Falls back to apparent size
  where blocks are unavailable.
- **Maximal-set root de-duplication.** `/data/data/com.termux` covers home and
  prefix; `/storage/emulated/0` covers DCIM/Download/Movies/Music/Pictures. The
  covered roots are still listed with the reason, because "why isn't my home
  folder counted?" is otherwise confusing.
- **Deletion guard lives in `fsinfo`**, not in the UI, and is re-run immediately
  before every removal. It canonicalises the parent only, so a symlink leaf is
  deleted as a link instead of being resolved outside the roots.
- **Space is `"space"`** in Bubble Tea v2, not `" "`. All handlers use
  `k.String()`.
- **Width is measured conservatively.** Terminals disagree about zero-width
  combining marks (a Bengali filename can paint twice its measured width), so
  table cells use `theme.CellWidth`, which counts every rune as at least one
  cell. This removed the right-hand column tearing seen with unicode names.

## Verification

Run on the build device unless noted.

| Check | Command | Result |
| --- | --- | --- |
| Format | `gofmt -l .` | clean |
| Vet | `go vet ./...` | clean |
| Tests | `go test ./...` | pass (8 packages) |
| Build | `CGO_ENABLED=0 go build ./cmd/dsc` | ok |
| Native Android binary | `GOOS=android GOARCH=arm64` | runs on device |
| Real scan | `dsc scan --no-tui` | 13.5 GiB, 202,445 files, 26,991 dirs, 3 roots, ~15 s |
| Roots | `dsc roots --json` | 10 candidates, 3 included, 7 covered/unavailable |
| JSON | `dsc scan --json` | valid JSON |
| Deletion | TUI on a throwaway tree | review → confirm → removed; unrelated sibling kept |
| Typed confirm | 25 files | `DELETE` phrase enforced, then executed |
| Narrow frames | 20×8 … 132×40 | exact width/height, no tabs |

`-race` is **not** supported for `GOOS=android GOARCH=arm64`; the race-enabled
build runs in CI on linux/amd64.

## Known gaps

- No root mode, so other apps' data is not scannable.
- The 202,445-file index is a snapshot of this device; larger trees are fine but
  the node cap applies.
- Windows binaries are built but not smoke-tested.
- Screenshots in the README are plain text captures from the running binary; no
  fabricated images.
