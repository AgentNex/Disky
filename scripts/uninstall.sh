#!/bin/sh
# Disky uninstaller: removes the `dsc` binary installed by scripts/install.sh.
#
#   curl -fsSL https://raw.githubusercontent.com/AgentNex/Disky/main/scripts/uninstall.sh | sh
#
# Environment:
#   DISKY_BIN   directory holding `dsc` (default: $PREFIX/bin on Termux,
#               /usr/local/bin elsewhere, plus ~/.local/bin)
set -eu

say() { printf '%s\n' "$*"; }

remove_from() {
	dir=$1
	target="${dir}/dsc"
	if [ -e "$target" ] || [ -L "$target" ]; then
		if rm -f "$target" 2>/dev/null; then
			say "disky: removed ${target}"
		elif command -v sudo >/dev/null 2>&1 && sudo rm -f "$target"; then
			say "disky: removed ${target}"
		else
			say "disky: could not remove ${target} (try sudo rm ${target})"
		fi
	fi
}

if [ -n "${DISKY_BIN:-}" ]; then
	remove_from "$DISKY_BIN"
else
	if [ -n "${PREFIX:-}" ]; then
		remove_from "${PREFIX}/bin"
	fi
	case "${PREFIX:-}" in
	*com.termux*) ;;
	*) remove_from /usr/local/bin ;;
	esac
	if [ -n "${HOME:-}" ]; then
		remove_from "${HOME}/.local/bin"
	fi
fi
