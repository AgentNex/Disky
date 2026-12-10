# Contributing to Disky

Thanks for taking the time to help. Disky is a small, dependency-light Go
project; the bar for changes is "does this make disk cleanup faster or safer,
without making the binary heavier or the UI noisier?"

## Getting set up

```sh
git clone https://github.com/AgentNex/Disky
cd Disky
go build ./cmd/dsc
go test ./...
```

Go 1.27+ is required. No other tooling is needed: formatting, vetting and tests
all use the standard toolchain. On Termux, `pkg install golang` is enough.

## Before you send a change

```sh
gofmt -w .        # or: make fmt
go vet ./...      # or: make vet
go test ./...     # or: make test
```

CI runs exactly these on Linux, plus a native `GOOS=android GOARCH=arm64` build.
`-race` is run on Linux only, because the Go race detector does not support
android/arm64.

## Design rules

- **Never touch real user data in tests.** Build fixture trees under
  `t.TempDir()`. Tests that delete must only delete inside their own fixture.
- **Safety is not a UI concern.** Any new deletion path must go through
  `fsinfo.Guard.ValidateDelete` and be revalidated in `delete.Execute`.
- **Never shell out.** Paths contain spaces, quotes, newlines and unicode; build
  arguments, never command strings.
- **Keep the frame exact.** A rendered screen must be exactly `width × height`,
  with no tabs and no wrapped lines, at every size from 20×8 upwards. The
  existing test (`TestRenderAllScreensAllSizes`) enforces this; add your screen
  to it.
- **Measure width conservatively.** Use `theme.CellWidth` / `TruncateCells` for
  table cells rather than `lipgloss.Width`, which under-counts some scripts.
- **No new dependencies without a reason.** The binary should stay a single
  static file; pure-Go only.

## Commit messages

Short imperative subject, blank line, then what changed and why. Example:

```
Fix duplicated rows in largest directories

Directories nested inside a bigger listed directory described the same
bytes twice. Keep the ancestor and drop the descendant; drilling in still
shows it.
```

## Reporting bugs

Include:

- `dsc --version`
- your OS/architecture and, on Termux, the output of `dsc roots`
- what you did, what you expected, what happened
- a screen capture or the exact error text

Please do not paste a full scan of your home directory; root names and
`--no-tui` totals are enough.

## License

By contributing you agree that your work is released under the MIT license in
[LICENSE](LICENSE).
