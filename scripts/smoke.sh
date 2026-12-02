#!/usr/bin/env bash
# Runs a built lola through a first project: version, init, check, install, list, uninstall.
# Usage: smoke.sh <lola binary>. Home, XDG dirs and the project live in a temp dir removed on
# exit. MODE=human (default) streams lola's output; MODE=llm prints only a failing step.
# The log is written to $TEST_DIR/smoke.log.
set -euo pipefail
MODE="${MODE:-human}"
TEST_DIR="${TEST_DIR:-.test-output}"
lola="$1"
mkdir -p "$TEST_DIR"
log="$TEST_DIR/smoke.log"
: >"$log"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# lola.exe is a native Windows program: it takes C:/… paths, not Git Bash's /tmp/….
native() {
  if command -v cygpath >/dev/null; then cygpath -m "$1"; else printf '%s\n' "$1"; fi
}

fail() {
  echo "FAIL: $*"
  [[ "$MODE" != "llm" ]] || tail -n 40 "$log"
  exit 1
}

step() {
  printf '$ lola %s\n' "$*" >>"$log"
  if [[ "$MODE" == "llm" ]]; then
    "$lola" "$@" >>"$log" 2>&1 || fail "lola $*"
  else
    "$lola" "$@" 2>&1 | tee -a "$log" || fail "lola $*"
  fi
}

mkdir -p "$work/home" "$work/project"
HOME="$(native "$work/home")"
XDG_CONFIG_HOME="$(native "$work/config")"
XDG_CACHE_HOME="$(native "$work/cache")"
XDG_STATE_HOME="$(native "$work/state")"
XDG_DATA_HOME="$(native "$work/data")"
export HOME XDG_CONFIG_HOME XDG_CACHE_HOME XDG_STATE_HOME XDG_DATA_HOME
export NO_COLOR=1

cd "$work"
step version
step init my-module
step check my-module
cd project
step install ../my-module --scope project -t claude-code -y
[[ -f .claude/skills/hello/SKILL.md ]] || fail "install wrote no .claude/skills/hello/SKILL.md"
"$lola" list --plain >"$work/list.txt" 2>>"$log" || fail "lola list --plain"
grep -q $'^my-module\tclaude-code\tok\t' "$work/list.txt" || fail "lola list shows no ok my-module row"
step uninstall my-module -y
[[ ! -e .claude/skills/hello/SKILL.md ]] || fail "uninstall left .claude/skills/hello/SKILL.md"
"$lola" list --plain >"$work/list.txt" 2>>"$log" || fail "lola list --plain after uninstall"
! grep -q '^my-module' "$work/list.txt" || fail "lola list still shows my-module after uninstall"
echo "ok: smoke passed (log: $log)"
