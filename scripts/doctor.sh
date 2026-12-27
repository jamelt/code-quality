#!/usr/bin/env bash
# doctor.sh: report the tools each code-quality checker needs, which are
# found and how to install the missing ones. It installs nothing.
#
#   scripts/doctor.sh      (or: make doctor)
set -euo pipefail

home="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

main() {
  echo "code-quality prerequisites"
  report_go
  report_tool shellcheck bash || hint "brew install shellcheck" "sudo apt install shellcheck"
  report_jscpd
  report_tool node web || hint "brew install node" "sudo apt install nodejs npm"
  report_tool uv python || hint "brew install uv" "curl -LsSf https://astral.sh/uv/install.sh | sh (not in apt)"
  report_jdk
  report_pmd
  report_rust_helper
  cat <<'EOF'
Per project:
  web     npm install in each front-end project: eslint, typescript-eslint,
          eslint-plugin-vue, jscpd, knip
  python  uv add --dev ruff complexipy jscpd (and vulture for --deadcode)
  java    nothing: the JDK and PMD above check any layout without a build
  rust    nothing: the Rust helper parses source and jscpd 5 checks duplication
  go, i18n need nothing else.
EOF
}

# report_jscpd: the tool used for Rust and the Bash fallback.
report_jscpd() {
  local use="rust and bash duplication"
  local tools="${CODEQUALITY_TOOLS:-${XDG_DATA_HOME:-$HOME/.local/share}/code-quality/tools}"
  if [ -x "$tools/node_modules/.bin/jscpd" ]; then
    line jscpd ok "$tools ($use)"
  elif command -v jscpd >/dev/null; then
    line jscpd ok "$(command -v jscpd) ($use)"
  else
    line jscpd missing "($use)"
    printf '  %-20s make tools (needs npm), or: npm install -g jscpd\n' ''
  fi
}

# report_jdk: the Java checker parses with this JDK, the one JAVA_HOME names first.
report_jdk() {
  local javac="javac" version
  [ -z "${JAVA_HOME:-}" ] || javac="$JAVA_HOME/bin/javac"
  if version="$("$javac" -version 2>&1)" && version_ok "${version#javac }" 17; then
    line java ok "$version (java)"
    return
  fi
  line java missing "(java: a JDK 17 or newer)"
  hint "brew install openjdk" "sudo apt install openjdk-21-jdk"
}

# report_pmd: the PMD the Java checker runs, searched in the same order.
report_pmd() {
  local tools="${CODEQUALITY_TOOLS:-${XDG_DATA_HOME:-$HOME/.local/share}/code-quality/tools}"
  if [ -x "$tools/pmd-bin-7.30.0/bin/pmd" ]; then
    line pmd ok "$tools (java)"
  elif command -v pmd >/dev/null; then
    line pmd ok "$(command -v pmd) (java)"
  else
    line pmd missing "(java)"
    hint "make java-tools, or brew install pmd" "make java-tools"
  fi
}

report_rust_helper() {
  local helper="code-quality-rust-helper"
  local tools="${CODEQUALITY_TOOLS:-${XDG_DATA_HOME:-$HOME/.local/share}/code-quality/tools}"
  if [ -x "$tools/$helper" ]; then
    line rust-helper ok "$tools/$helper (rust)"
  elif ! report_tool "$helper" rust; then
    hint "make rust-tools (needs Cargo)" "make rust-tools (needs Cargo)"
  fi
}

# line NAME STATUS TEXT: one report row.
line() { printf '  %-11s %-8s %s\n' "$1" "$2" "$3"; }

# report_tool NAME USE: a tool found on PATH; fails when it is missing, so
# the caller can print the install hint.
report_tool() {
  local path
  if path="$(command -v "$1")"; then
    line "$1" ok "$path ($2)"
    return 0
  fi
  line "$1" missing "($2)"
  return 1
}

# hint BREW APT: install commands under a missing row.
hint() { printf '  %-20s macOS: %s\n  %-20s Debian/Ubuntu: %s\n' '' "$1" '' "$2"; }

# report_go: Go builds the tool from source; release binaries need none.
report_go() {
  local want have
  want="$(go_min)"
  if ! command -v go >/dev/null; then
    line go missing "to build from source (needs $want+)"
    hint "brew install go" "Go $want+ from https://go.dev/dl (apt's golang is older)"
    return
  fi
  have="$(go_have)"
  if version_ok "$have" "$want"; then
    line go ok "$have (build)"
  else
    line go old "$have, needs $want+ to build"
    hint "brew upgrade go" "Go $want+ from https://go.dev/dl"
  fi
}

# version_ok HAVE WANT: true when dotted version HAVE >= WANT.
version_ok() {
  awk -v a="$1" -v b="$2" 'BEGIN {
    n = split(a, x, "."); m = split(b, y, "."); if (m > n) n = m
    for (i = 1; i <= n; i++) if (x[i] + 0 != y[i] + 0) exit !(x[i] + 0 > y[i] + 0)
  }'
}

# go_min: the minimum Go version, from go.mod.
go_min() { awk '$1 == "go" { print $2; exit }' "$home/go.mod"; }

# go_have: the local Go version, without switching toolchains.
go_have() {
  local v
  v="$(GOTOOLCHAIN=local go env GOVERSION)"
  echo "${v#go}"
}

# Run when executed; install.sh sources this file for its functions.
[ "${BASH_SOURCE[0]}" != "$0" ] || main "$@"
