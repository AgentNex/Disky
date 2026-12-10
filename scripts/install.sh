#!/bin/sh
# Disky installer: downloads the matching release binary, verifies its SHA-256
# against the published SHA256SUMS, and installs it as `dsc`.
#
#   curl -fsSL https://raw.githubusercontent.com/AgentNex/Disky/main/scripts/install.sh | sh
#
# Environment:
#   DISKY_VERSION   tag to install (default: latest)
#   DISKY_BIN       destination directory (default: $PREFIX/bin on Termux,
#                   /usr/local/bin elsewhere, ~/.local/bin when not writable)
#   DISKY_REPO      override the repository (default: AgentNex/Disky)
set -eu

repo=${DISKY_REPO:-AgentNex/Disky}
version=${DISKY_VERSION:-latest}

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

# --- platform ---------------------------------------------------------------
os=$(uname -s)
case "$os" in
Linux)
	os=linux
	if [ -n "${TERMUX_VERSION:-}" ]; then
		os=android
	else
		case "${PREFIX:-}" in
		*com.termux*) os=android ;;
		esac
	fi
	;;
Darwin) os=darwin ;;
*)
	die "unsupported operating system: $os
Disky ships builds for Android/Termux, Linux, macOS and Windows."
	;;
esac

case "$(uname -m)" in
aarch64 | arm64) arch=arm64 ;;
x86_64 | amd64) arch=amd64 ;;
*)
	die "unsupported architecture: $(uname -m)
Disky ships arm64 and amd64 builds."
	;;
esac

if [ "$os" = android ] && [ "$arch" != arm64 ]; then
	die "Android builds exist for arm64 only (this device reports $arch)."
fi

asset="dsc-${os}-${arch}"

if command -v curl >/dev/null 2>&1; then
	fetch() { curl -fsSL --retry 3 -o "$2" "$1"; }
elif command -v wget >/dev/null 2>&1; then
	fetch() { wget -q -O "$2" "$1"; }
else
	die "curl or wget is required"
fi

if command -v sha256sum >/dev/null 2>&1; then
	checksum() { sha256sum "$1"; }
elif command -v shasum >/dev/null 2>&1; then
	checksum() { shasum -a 256 "$1"; }
elif command -v openssl >/dev/null 2>&1; then
	checksum() { openssl dgst -sha256 -r "$1"; }
else
	die "no SHA-256 tool found (need sha256sum, shasum or openssl)"
fi

# --- download ---------------------------------------------------------------
base="https://github.com/${repo}/releases"
if [ "$version" = latest ]; then
	url="${base}/latest/download"
else
	case "$version" in v*) ;; *) version="v${version}" ;; esac
	url="${base}/download/${version}"
fi

tmp=${TMPDIR:-/tmp}
[ -d "$tmp" ] || tmp=.
tmp=$(mktemp -d "${tmp%/}/disky.XXXXXX") || die "cannot create a temp directory"
trap 'rm -rf "$tmp"' EXIT INT TERM

say "disky: fetching ${asset} (${version})"
fetch "${url}/${asset}" "$tmp/$asset" || die "download failed: ${url}/${asset}"
fetch "${url}/SHA256SUMS" "$tmp/SHA256SUMS" || die "download failed: ${url}/SHA256SUMS"

# --- verify -----------------------------------------------------------------
want=$(grep " ${asset}\$" "$tmp/SHA256SUMS" | awk '{print $1}' | head -n 1)
[ -n "$want" ] || die "SHA256SUMS has no entry for ${asset}"
got=$(cd "$tmp" && checksum "$asset" | awk '{print $1}')
if [ "$want" != "$got" ]; then
	die "checksum mismatch for ${asset}
expected ${want}
got      ${got}
Refusing to install."
fi
say "disky: checksum verified"

# --- install ----------------------------------------------------------------
if [ "$os" = android ]; then
	dest=${DISKY_BIN:-${PREFIX:-/data/data/com.termux/files/usr}/bin}
else
	dest=${DISKY_BIN:-/usr/local/bin}
fi

install_bin() {
	mkdir -p "$1" 2>/dev/null || return 1
	install -m 0755 "$tmp/$asset" "$1/dsc" 2>/dev/null || return 1
}

if ! install_bin "$dest"; then
	if [ "$os" != android ] && [ "$(id -u)" != 0 ] && command -v sudo >/dev/null 2>&1; then
		say "disky: ${dest} is not writable, retrying with sudo"
		if sudo mkdir -p "$dest" && sudo install -m 0755 "$tmp/$asset" "$dest/dsc"; then
			:
		else
			dest="${HOME}/.local/bin"
			install_bin "$dest" || die "cannot install to ${dest}"
		fi
	else
		dest="${HOME}/.local/bin"
		install_bin "$dest" || die "cannot install to ${dest}"
	fi
fi

case ":${PATH}:" in
*":${dest}:"*) ;;
*) say "disky: add ${dest} to PATH to run dsc without a full path" ;;
esac

say "disky: installed ${dest}/dsc"
"${dest}/dsc" --version || true
say "run: dsc"
