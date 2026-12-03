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
# PKGS: space-separated package patterns (CI passes the packages that touch the operating system on macOS and Windows pull requests).
read -r -a pkgs <<<"${PKGS:-./...}"
# -timeout: go test's 10m default killed internal/engine on macOS, where its git-heavy specs run several
# times slower than on Linux; the CI job's own limit (45m) stays the outer bound.
# poll-progress-after: a spec still running after 60s dumps where it is, so a hang shows its location.
args=("${pkgs[@]}" -count=1 -timeout=30m -coverprofile="$TEST_DIR/coverage.out")
gargs=(-ginkgo.poll-progress-after=60s)
if [[ "$MODE" == "llm" ]]; then
  status=0
  # A relative json-report path lands in each package's directory; the loop below collects them, so the
  # artifact shows which specs are slow on the runner (a spec's RunTime, in nanoseconds).
  go test "${args[@]}" -args "${gargs[@]}" -ginkgo.no-color -ginkgo.json-report=ginkgo-report.json \
    >"$TEST_DIR/unit.log" 2>&1 || status=$?
  mkdir -p "$TEST_DIR/spec-reports"
  find . -name ginkgo-report.json -not -path './.git/*' >"$TMPDIR/reports"
  while IFS= read -r report; do
    name="${report#./}"
    name="${name%/*}"
    mv "$report" "$TEST_DIR/spec-reports/${name//\//_}.json"
  done <"$TMPDIR/reports"
  # The five slowest packages, to see how close a run came to the timeout (FAIL lines carry the time too).
  awk '/^(ok|FAIL)[ \t]/ && $3 ~ /^[0-9.]+s$/ { print $3, $2 }' "$TEST_DIR/unit.log" | sort -rn | head -5 |
    sed 's/^/slowest: /'
  if [[ $status -eq 0 ]]; then
    echo "ok: all specs passed (log: $TEST_DIR/unit.log)"
  else
    grep -E '^(FAIL|--- FAIL|panic:|# )|\[FAILED\]|\[PANICKED\]|_test\.go:[0-9]+|\.go:[0-9]+:[0-9]+:|^\s+(Expected|to |not to )' \
      "$TEST_DIR/unit.log" | head -200
    exit 1
  fi
else
  go test "${args[@]}" -args "${gargs[@]}" 2>&1 | tee "$TEST_DIR/unit.log"
fi
