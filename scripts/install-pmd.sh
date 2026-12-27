#!/usr/bin/env bash
# install-pmd.sh: put the pinned PMD release, which `code-quality java` runs,
# into code-quality's tools directory (about 135 MB). Its checksum is
# verified before anything is unpacked there. Safe to run again.
#
#   scripts/install-pmd.sh      (or: make java-tools)
#
# CODEQUALITY_TOOLS names the tools directory, as for the checker;
# PMD_URL and PMD_SHA256 override the release fetched.
set -euo pipefail

version=7.30.0
url="${PMD_URL:-https://github.com/pmd/pmd/releases/download/pmd_releases%2F$version/pmd-dist-$version-bin.zip}"
sha="${PMD_SHA256:-14fbf34dbcb51e895e27c33898cd6d7e9d028b1cc22ae23a5e8b100f7538446e}"

die() {
  printf 'install-pmd.sh: %s\n' "$*" >&2
  exit 1
}

# checksum FILE: its SHA-256, with whichever tool the machine has.
checksum() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1"
  else
    shasum -a 256 "$1"
  fi | awk '{ print $1 }'
}

main() {
  local tools="${CODEQUALITY_TOOLS:-${XDG_DATA_HOME:-$HOME/.local/share}/code-quality/tools}"
  local home="$tools/pmd-bin-$version"
  if [ -x "$home/bin/pmd" ]; then
    echo "PMD $version is already in $home"
    return
  fi
  command -v unzip >/dev/null || die "unzip is needed"
  mkdir -p "$tools"
  work="$(mktemp -d "$tools/pmd.XXXXXX")"
  trap 'rm -rf "$work"' EXIT
  curl -fsSL -o "$work/pmd.zip" "$url" || die "download failed: $url"
  [ "$(checksum "$work/pmd.zip")" = "$sha" ] || die "checksum mismatch for $url: nothing installed"
  unzip -q "$work/pmd.zip" -d "$work"
  mv "$work/pmd-bin-$version" "$home"
  echo "installed PMD $version in $home"
}

main "$@"
