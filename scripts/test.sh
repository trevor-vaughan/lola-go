#!/usr/bin/env bash
# Runs the Go specs of PKGS (default ./...). MODE=human (default) streams full output; MODE=llm prints only
# failure lines, or a single ok line. Log and coverage are written to $TEST_DIR.
set -euo pipefail
MODE="${MODE:-human}"
TEST_DIR="${TEST_DIR:-.test-output}"
mkdir -p "$TEST_DIR"
# Specs build projects in temp dirs, and lola finds a project by walking up to the nearest .lola/.
# A TMPDIR below the developer's home would find the Python lola's ~/.lola, so use a private
# temp dir outside home: the CI runner's RUNNER_TEMP (Windows has no system /tmp), unless it lies
# below home, as it does on GitHub's Linux and macOS runners; /tmp otherwise. The path is resolved,
# since lola prints resolved paths and specs compare them with the ones they built (macOS's /tmp
# is a link to /private/tmp).
base="$(cd "${RUNNER_TEMP:-/tmp}" && pwd -P)"
home="$(cd "$HOME" && pwd -P)"
case "$base/" in "$home"/*) base="$(cd /tmp && pwd -P)" ;; *) ;; esac
TMPDIR="$(mktemp -d "$base/lola-test.XXXXXX")"
# Go on Windows takes its temp dir from TMP/TEMP, not TMPDIR (Git Bash converts all three to
# Windows paths for a native go.exe); on Linux and macOS the two extra names are inert.
TMP="$TMPDIR" TEMP="$TMPDIR"
export TMP TEMP
export TMPDIR
trap 'rm -rf "$TMPDIR"' EXIT
# PKGS: space-separated package patterns (task go:test:portable passes the Windows subset).
read -r -a pkgs <<<"${PKGS:-./...}"
args=("${pkgs[@]}" -count=1 -coverprofile="$TEST_DIR/coverage.out")
if [[ "$MODE" == "llm" ]]; then
  if go test "${args[@]}" -args -ginkgo.no-color >"$TEST_DIR/unit.log" 2>&1; then
    echo "ok: all specs passed (log: $TEST_DIR/unit.log)"
  else
    grep -E '^(FAIL|--- FAIL|panic:|# )|\[FAILED\]|\[PANICKED\]|_test\.go:[0-9]+|\.go:[0-9]+:[0-9]+:|^\s+(Expected|to |not to )' \
      "$TEST_DIR/unit.log" | head -200
    exit 1
  fi
else
  go test "${args[@]}" 2>&1 | tee "$TEST_DIR/unit.log"
fi
