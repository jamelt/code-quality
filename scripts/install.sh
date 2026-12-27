#!/usr/bin/env bash
# install.sh: build code-quality from this checkout and install it, add the
# jscpd fallback when npm is present, then report the optional tools each
# checker needs. Safe to run again.
#
#   scripts/install.sh                     # ~/.local/bin/code-quality
#   PREFIX=/usr/local scripts/install.sh   # /usr/local/bin, with sudo if needed
#   BIN=~/bin scripts/install.sh           # this directory exactly
set -euo pipefail

home="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/doctor.sh
. "$home/scripts/doctor.sh"

bin="${BIN:-${PREFIX:-$HOME/.local}/bin}"

# need_go: stop with an install hint unless Go is recent enough to build.
need_go() {
  local want have
  want="$(go_min)"
  if ! command -v go >/dev/null; then
    die "Go $want or newer is needed: brew install go (macOS), or https://go.dev/dl"
  fi
  have="$(go_have)"
  if ! version_ok "$have" "$want"; then
    die "Go $have is too old, $want or newer is needed: brew upgrade go (macOS), or https://go.dev/dl"
  fi
}

die() {
  printf 'install.sh: %s\n' "$*" >&2
  exit 1
}

install_binary() {
  make --no-print-directory -C "$home" build
  as_owner mkdir -p "$bin"
  as_owner install -m 0755 "$home/build/code-quality" "$bin/code-quality"
  "$bin/code-quality" --help >/dev/null
  echo "installed $bin/code-quality"
}

# as_owner CMD...: run CMD, with sudo when the install directory needs it.
# sudo only for a directory the user chose (BIN or PREFIX).
as_owner() {
  if mkdir -p "$bin" 2>/dev/null && [ -w "$bin" ]; then
    "$@"
  elif [ -n "${BIN:-}${PREFIX:-}" ]; then
    sudo "$@"
  else
    die "cannot write $bin; set BIN or PREFIX"
  fi
}

# install_jscpd: the duplication fallback for repositories without a jscpd of their own.
install_jscpd() {
  if ! command -v npm >/dev/null; then
    echo "npm not found: skipped jscpd (only bash duplication needs it; rerun after installing Node.js)"
  elif ! make --no-print-directory -C "$home" tools >/dev/null; then
    echo "npm install failed: skipped jscpd (rerun later, or: make tools)"
  fi
}

warn_path() {
  case ":$PATH:" in
    *":$bin:"*) ;;
    *) printf 'warning: %s is not on PATH; add to your shell profile:\n  export PATH="%s:%s"\n' "$bin" "$bin" "\$PATH" ;;
  esac
}

need_go
install_binary
install_jscpd
warn_path
echo
main
