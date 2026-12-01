#!/usr/bin/env bash
# The release suite's container side. It runs e2e/common/tls.sh (the test CA and a leaf for
# git.lola.test, mapped to loopback), then serves /e2e-host, the releases the H cases published,
# with releaseserve.py on git.lola.test:9443, logging to /run/e2e-tls/releaseserve.log, and waits
# until it answers. Everything the cases write goes under /opt/release on the container's own
# file system, not a tmpfs, so the shims and installed binaries can run under any runtime's tmpfs
# options:
#   tmp/           the TMPDIR of the cases that check install.sh removes its temp directory
#   shim/uname/    a uname whose -m says riscv64, an architecture no release is built for, and whose
#                  -s says $UNAME_S when that is set
#   shim/gh/       a gh whose `auth status` exits $GH_AUTH and `attestation verify` $GH_VERIFY
#                  (default 0 each); it appends its arguments to /opt/release/gh.log
#   shim/shasum/   a shasum -a 256 that runs sha256sum, for a system that has only shasum
#   shim/min/      links to only the tools install.sh runs, without sha256sum or shasum
set -euo pipefail
bash /e2e-common/tls.sh >/dev/null
setsid python3 /e2e/scripts/releaseserve.py /e2e-host 9443 /run/e2e-tls/leaf.pem /run/e2e-tls/leaf.key v0.0.0 \
  </dev/null >/run/e2e-tls/releaseserve.log 2>&1 &
ready=false
for _ in $(seq 50); do
  if curl --proto '=https' -fsS --cacert /run/e2e-tls/ca.pem -o /dev/null https://git.lola.test:9443/releases/tag/v0.0.0 2>/dev/null; then
    ready=true
    break
  fi
  sleep 0.1
done
if ! "$ready"; then
  sed 's/^/releaseserve: /' /run/e2e-tls/releaseserve.log >&2
  echo "error: the release server on git.lola.test:9443 did not answer within 5 s" >&2
  exit 1
fi

mkdir -p /opt/release/tmp /opt/release/shim/uname /opt/release/shim/gh /opt/release/shim/shasum /opt/release/shim/min
cat >/opt/release/shim/uname/uname <<'SHIM'
#!/bin/sh
case "${1:-}" in
-m) echo riscv64 ;;
-s) if [ -n "${UNAME_S:-}" ]; then echo "$UNAME_S"; else exec /usr/bin/uname -s; fi ;;
*) exec /usr/bin/uname "$@" ;;
esac
SHIM
cat >/opt/release/shim/gh/gh <<'SHIM'
#!/bin/sh
echo "$*" >>/opt/release/gh.log
case "$1 $2" in
"auth status") exit "${GH_AUTH:-0}" ;;
"attestation verify") exit "${GH_VERIFY:-0}" ;;
esac
exit 2
SHIM
cat >/opt/release/shim/shasum/shasum <<'SHIM'
#!/bin/sh
[ "$1 $2" = "-a 256" ] || exit 2
shift 2
exec /usr/bin/sha256sum "$@"
SHIM
chmod 0755 /opt/release/shim/uname/uname /opt/release/shim/gh/gh /opt/release/shim/shasum/shasum
for tool in curl uname mktemp rm awk cut tr tar gzip mkdir install; do
  bin=$(command -v "$tool")
  ln -s "$bin" "/opt/release/shim/min/$tool"
done
echo "release server ready"
