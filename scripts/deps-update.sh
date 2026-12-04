#!/usr/bin/env bash
# Updates every Go dependency to its latest version, except the modules listed in go.pins, then
# tidies. Usage: deps-update.sh <pins file>. The file holds one module path per line; blank lines
# and #-comments are ignored. Each pinned module is restored to the version go.mod had before the
# update, so it stays put even when another module's update would raise it.
set -euo pipefail

declare -A pinned_version
while read -r mod _; do
  if [[ -z $mod || $mod == '#'* ]]; then continue; fi
  pinned_version[$mod]="$(go list -m -f '{{.Version}}' "$mod")"
done <"$1"

go get -u -t ./...
for mod in "${!pinned_version[@]}"; do
  go get "$mod@${pinned_version[$mod]}"
done
go mod tidy
