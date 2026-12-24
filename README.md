# Disky

**`dsc` — a fast, keyboard-first disk-space manager for Termux and Linux.**

Disky scans the storage your Termux process can actually read, shows you where
the bytes went, and lets you select several paths at once and delete them behind
a review-and-confirm gate. It is a single static Go binary with no runtime
dependencies, drawn with a hand-built Bubble Tea v2 interface tuned for narrow
phone terminals and wide desktop ones alike.

```
 ▚▞ DISKY  v1.1.0                    ✓ 13.5 GiB · 202,445 files · 26,991 dirs
 dashboard
  █▀▀▄ ▀█▀ ▄▀▀▀ █  █ █▄█      ╭─ OVERVIEW ─────────────────────────────────╮
  █  █  █  ▀▀▀▄ ██▀   █       │ TOTAL ON DISK                              │
  █▄▄▀ ▀█▀ ▄▄▄▀ █  █  █       │ 13.5 GiB                                   │
                              │ 202,445 files · 26,991 dirs                │
  all storage accessible to … │ 3 roots · 15.4s                            │
                              ╰────────────────────────────────────────────╯
```

## Install

On Termux (or any Linux/macOS machine with `curl`):

```sh
curl -fsSL https://raw.githubusercontent.com/AgentNex/Disky/main/scripts/install.sh | sh
```

The installer detects your platform, downloads the matching release binary,
verifies its SHA-256 against the published `SHA256SUMS`, and installs it to
`$PREFIX/bin/dsc` on Termux or `/usr/local/bin/dsc` elsewhere. Set
`DISKY_VERSION=v1.1.0` to pin a release and `DISKY_BIN=/some/dir` to choose the
destination.

### Upgrade or replace an existing install

To uninstall the previous version and install the new one in one step:

```sh
curl -fsSL https://raw.githubusercontent.com/AgentNex/Disky/main/scripts/uninstall.sh | sh && curl -fsSL https://raw.githubusercontent.com/AgentNex/Disky/main/scripts/install.sh | sh
```

The uninstaller removes `dsc` from `$PREFIX/bin` (Termux), `/usr/local/bin`
and `~/.local/bin`. The second command then installs the current release.
Set `DISKY_BIN=/some/dir` on both commands to target a custom directory.

Re-running the installer alone also overwrites the previous binary; the
explicit uninstall is only needed to clear a stale copy from another location.

Then just run:

```sh
dsc
```

### Build from source

```sh
git clone https://github.com/AgentNex/Disky
cd Disky
make build          # -> ./bin/dsc
make install        # -> $PREFIX/bin/dsc or /usr/local/bin/dsc
```

Requires Go 1.27 or newer. `CGO_ENABLED=0` is the default; the released Android
binary is built natively with `GOOS=android GOARCH=arm64`.

## What "all accessible Termux storage" means

Disky scans every root the Termux process can read:

| Root | What it is |
| --- | --- |
| `/data/data/com.termux` | Termux's own app data — home, prefix, caches |
| `/storage/emulated/0` | Android shared storage, if permission was granted |
| `/storage/XXXX-XXXX/Android/data/com.termux/files` | Termux's external files directory |

Smaller candidates (`~`, `$PREFIX`, `DCIM`, `Download`, …) are discovered too,
but shown as **covered** when a broader root already contains them, so nothing
is counted twice. Overlapping roots are de-duplicated with a maximal-set rule.

You can check what was found and why with:

```sh
dsc roots            # table
dsc roots --json     # machine readable
```

Disky **cannot** read other apps' private data, and it cannot bypass Android
scoped storage. Paths it cannot open are listed under **issues** (`e`) and are
excluded from the totals rather than silently ignored. To give Termux access to
shared storage, use Termux's normal Android permission flow:

```sh
termux-setup-storage
```

Then accept the Android prompt. Without it, only Termux-private storage is
scanned.

## Usage

```
dsc                       open the dashboard and scan all accessible storage
dsc scan [flags]          same as dsc
dsc roots [--json]        list discovered storage roots
dsc config [path]         print the configuration file location
dsc version               print version information
dsc --version             print version information
dsc --help                full usage
```

Scan flags:

| Flag | Meaning |
| --- | --- |
| `--root PATH` | limit the scan to PATH (repeatable) |
| `--exclude GLOB` | skip base names matching GLOB (repeatable) |
| `--no-tui` | print a scan summary instead of opening the UI |
| `--json` | emit JSON (implies `--no-tui`) |
| `--concurrency N` | directory workers, 1–32 (default: CPU count) |
| `--follow-mounts` | cross mounted filesystems |
| `--units iec\|si` | size units (default: iec) |
| `--reduced-motion` | disable animation |
| `--no-color` | disable colour |
| `--allow-protected-deletes` | permit deletions inside `$PREFIX` (hazardous) |

### Keyboard

| Key | Action |
| --- | --- |
| `↑` `↓` / `k` `j` | move |
| `pgup` `pgdown` / `home` `end` | page / jump |
| `enter` / `l` | open folder, or details for a file |
| `backspace` / `h` | parent folder |
| `space` | toggle selection |
| `a` | select everything in view |
| `n` | clear selection |
| `v` | toggle select mode |
| `d` | review and delete the selection |
| `/` | search every scanned path by name |
| `f` | filter the current folder |
| `s` / `S` | cycle sort / reverse it |
| `g` | largest items (directories and files tabs) |
| `i` | details for the focused entry |
| `t` | storage roots |
| `e` | inaccessible paths |
| `r` / `R` | rescan current root / all roots |
| `tab` / `shift+tab` | cycle screens |
| `→` / `←` | next / previous screen |
| `?` | shortcut overlay |
| `esc` | back / cancel |
| `q` | quit |

Typed text takes precedence in input modes, so `/`, `q`, `j` and friends can be
typed into a search or a confirmation prompt.

## Selection and deletion

- Selection is a set of absolute paths. Selecting a folder and a file inside it
  is detected; the nested path is collapsed so the same bytes are not counted
  or deleted twice. The review screen says how many overlaps were collapsed.
- Pressing `d` opens a **review** of every target with its size and any safety
  block. `space` removes a target from the review, `enter` continues.
- The **confirm** screen repeats the permanent-deletion warning. Broad or large
  operations (more than 20 targets, more than 512 MiB, more than 500 items, or a
  folder holding more than 500 items) require typing `DELETE`. Tighter rules can
  be enabled with `"confirm_strict": true` in the config file.
- Every path is revalidated immediately before removal: it must still sit inside
  a scanned root, must not be a filesystem root, and must not be the running
  binary, the Termux prefix, or a system path. Paths are never passed through a
  shell, so spaces, quotes and unicode names are safe.
- A symlink is removed as a link. Disky never follows it and never deletes its
  target.
- There is no trash on Android. Deletions are permanent.

## Configuration

`dsc config path` prints the location (`$XDG_CONFIG_HOME/disky/config.json`,
usually `~/.config/disky/config.json`). Example:

```json
{
  "roots": ["/storage/emulated/0/Download"],
  "exclude": [".git", "node_modules"],
  "concurrency": 4,
  "reduced_motion": false,
  "follow_mounts": false,
  "units": "iec",
  "color_mode": "auto",
  "confirm_strict": false,
  "allow_protected_deletes": false
}
```

Flags override the file. A missing or malformed file falls back to defaults with
a warning; it never blocks the scan.

## How it works

- A compact node index (parent/child/sibling ids, not a tree of pointers) holds
  up to 2,000,000 nodes. Aggregates are computed once after the walk, so paging
  and sorting stay instant.
- Sizes are **allocated** blocks (`st_blocks * 512`) on Unix, which is what the
  filesystem really reserves; apparent size is tracked alongside and shown in
  details.
- The walk is parallel but deterministic in its totals: directories are queued
  to a worker pool, symlinks are recorded and not followed, and pseudo
  filesystems (`/proc`, `/sys`, `/dev`, `/acct`, `/apex`) are never entered.
- Scan progress, spinner and bar animation are driven by a tick message and can
  be disabled with `--reduced-motion` or in the config.

## Troubleshooting

**The scan finishes suspiciously fast and shows only a few gigabytes.**
Shared storage is probably unreadable — run `termux-setup-storage`, accept the
prompt, then `dsc roots` and check that `/storage/emulated/0` says *included*.

**Some paths are listed as issues.** Those are permission denials (usually other
apps' data or Android's `Android/data` on newer releases). They are excluded from
the totals. That is expected without root.

**The animation looks wrong / the terminal is slow.** Try `dsc --reduced-motion`,
or set `"reduced_motion": true`.

**Colours are misleading in a plain terminal or tmux.** Use `dsc --no-color`.

**`dsc: not found` after installing.** Ensure `$PREFIX/bin` is on `PATH`
(Termux does this by default) and re-open the shell.

## Limitations

- No root support: other apps' private storage stays invisible.
- Android scoped storage limits what `/storage/emulated/0/Android` exposes.
- The index is capped at 2,000,000 nodes; on enormous trees the smallest entries
  beyond the cap are not indexed.
- The Go race detector is not available for `GOOS=android GOARCH=arm64`, so the
  race-tested build is the Linux one (CI).
- Deletion is permanent; there is no trash and no undo.
- Windows builds are provided for convenience but are not tested on-device.

## Development

```sh
make check     # gofmt check, vet, tests, build
make test      # unit tests
make build     # native binary in ./bin/dsc
```

Tests never touch real user data: they build throwaway fixture trees under
`t.TempDir()`.

## License

MIT — see [LICENSE](LICENSE).
