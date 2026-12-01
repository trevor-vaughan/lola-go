#!/usr/bin/env bash
# The release suite's host side: venom runs it on the host, not in the container, because a
# release build needs Go, git, Task and this checkout. It writes only under <host>, the runner's
# mktemp -d directory for the suite:
#   <host>/src    a git repository made from the checkout's files as they are on disk (tracked,
#                 and untracked but not ignored), so the suite builds the code under test even
#                 before it is committed; its one commit has a fixed date
#   <host>/mount  what the container sees read-only at /e2e-host; publish lays the release out
#                 there as GitHub serves downloads: releases/download/<tag>/<file>
#
# usage: host.sh <repo> <host> init|tag|lighttag|untag|dirty|clean|dist|list|sums|contents|stale|publish
#        host.sh <repo> <host> snap <name> | same <name> <name>
set -euo pipefail
if [[ $# -lt 3 || ! -d "$1" || ! -d "$2" ]]; then
  echo "usage: host.sh <repo> <host> <step> [<name>...]" >&2
  exit 2
fi
repo="$1" host="$2" step="$3"
src="$host/src"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME=lola-test GIT_AUTHOR_EMAIL=lola-test@invalid GIT_COMMITTER_NAME=lola-test GIT_COMMITTER_EMAIL=lola-test@invalid
export GIT_AUTHOR_DATE=2026-01-01T00:00:00+00:00 GIT_COMMITTER_DATE=2026-01-01T00:00:00+00:00

case "$step" in
init)
  # A tracked file deleted on disk is left out, as a commit of the tree would leave it out.
  git -C "$repo" ls-files -z --cached --others --exclude-standard >"$host/ls-files"
  : >"$host/files"
  while IFS= read -r -d '' f; do
    if [[ -e "$repo/$f" || -L "$repo/$f" ]]; then printf '%s\0' "$f" >>"$host/files"; fi
  done <"$host/ls-files"
  mkdir "$src"
  tar -C "$repo" --null --no-recursion -T "$host/files" -cf - | tar -C "$src" -xf -
  git -C "$src" init -q -b main
  git -C "$src" add -A
  git -C "$src" commit -q -m "chore: release fixture"
  echo "repository ready"
  ;;
tag) git -C "$src" tag -a v0.0.0 -m "lola v0.0.0" && echo "tagged" ;;
lighttag) git -C "$src" tag v0.0.0 && echo "tagged" ;;
untag) git -C "$src" tag -d v0.0.0 >/dev/null && echo "untagged" ;;
dirty) echo dirty >"$src/DIRTY" && echo "dirty" ;;
clean) rm "$src/DIRTY" && echo "clean" ;;
dist) cd "$src" && task release:dist ;;
list) find "$src/dist" -mindepth 1 -maxdepth 1 -printf '%f\n' | LC_ALL=C sort | paste -sd ' ' ;;
sums)
  cd "$src/dist"
  sha256sum --quiet -c SHA256SUMS
  count=$(wc -l <SHA256SUMS)
  echo "$count files verified"
  ;;
contents)
  # Mode, owner and name of each entry; the time column is left out (cases never assert a time).
  tar --numeric-owner -tvzf "$src/dist/lola_0.0.0_linux_amd64.tar.gz" | awk '{print $1, $2, $6}' | paste -sd ' '
  ;;
snap) (cd "$src/dist" && sha256sum -- *) >"$host/$4.sums" && echo "recorded $4" ;;
same)
  if cmp -s "$host/$4.sums" "$host/$5.sums"; then
    echo "identical"
  else
    diff "$host/$4.sums" "$host/$5.sums" >&2 || :
    exit 1
  fi
  ;;
stale) echo stale >"$src/dist/stale.txt" && echo "planted" ;;
publish)
  rel="$host/mount/releases/download"
  mkdir -p "$rel/v0.0.0" "$rel/v9.9.9" "$rel/v9.9.8" "$rel/v9.9.7" "$rel/v9.9.6"
  cp "$src"/dist/* "$rel/v0.0.0/"
  : >"$rel/v9.9.9/SHA256SUMS"
  : >"$rel/v9.9.8/SHA256SUMS"
  : >"$rel/v9.9.7/SHA256SUMS"
  : >"$rel/v9.9.6/SHA256SUMS"
  for archive in "$src"/dist/lola_0.0.0_*; do
    name="$(basename "$archive")"
    sum="$(sha256sum "$archive" | cut -d ' ' -f 1)"
    # v9.9.9: each archive is one byte longer than the SHA256SUMS line recording it.
    cp "$archive" "$rel/v9.9.9/${name/0.0.0/9.9.9}"
    printf x >>"$rel/v9.9.9/${name/0.0.0/9.9.9}"
    printf '%s  %s\n' "$sum" "${name/0.0.0/9.9.9}" >>"$rel/v9.9.9/SHA256SUMS"
    # v9.9.8: SHA256SUMS names only a longer file whose name begins with the archive's.
    cp "$archive" "$rel/v9.9.8/${name/0.0.0/9.9.8}"
    printf '%s  %s.sig\n' "$sum" "${name/0.0.0/9.9.8}" >>"$rel/v9.9.8/SHA256SUMS"
    # v9.9.7: SHA256SUMS lists the archive twice. v9.9.6: its checksum is not 64 hex digits.
    cp "$archive" "$rel/v9.9.7/${name/0.0.0/9.9.7}"
    printf '%s  %s\n%s  %s\n' "$sum" "${name/0.0.0/9.9.7}" "$sum" "${name/0.0.0/9.9.7}" >>"$rel/v9.9.7/SHA256SUMS"
    cp "$archive" "$rel/v9.9.6/${name/0.0.0/9.9.6}"
    printf '%s  %s\n' "${sum:0:63}z" "${name/0.0.0/9.9.6}" >>"$rel/v9.9.6/SHA256SUMS"
  done
  echo "published"
  ;;
*)
  echo "error: unknown step $step" >&2
  exit 2
  ;;
esac
