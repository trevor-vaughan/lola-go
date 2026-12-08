#!/bin/sh
# Installs lola from a GitHub release on Linux or macOS. It downloads the release's archive for
# this OS and architecture and the release's SHA256SUMS over HTTPS, checks the archive against
# its line in SHA256SUMS, verifies the archive's build provenance with `gh attestation verify`
# when gh is installed and signed in, and installs the binary alone, mode 0755. It never uses
# sudo.
#
#   LOLA_VERSION       the release to install: X.Y.Z or vX.Y.Z (default: the latest release)
#   LOLA_INSTALL_DIR   the directory to install lola into (default: ~/.local/bin)
#   LOLA_RELEASE_BASE  the releases URL to download from, a test hook (default: GitHub's)
#
# usage: sh install.sh
# The functions called as `f || die` (is_version, fetch) are each one predicate or one
# command, so the set -e they run without changes nothing.
# shellcheck disable=SC2310
set -eu

repo=trevor-vaughan/lola-go
workflow=$repo/.github/workflows/release.yml

die() {
  printf 'error: %s\n' "$1" >&2
  shift
  for hint in "$@"; do
    printf '  hint: %s\n' "$hint" >&2
  done
  exit 1
}

# fetch downloads over HTTPS only, TLS 1.2 or later, failing on an HTTP error.
fetch() {
  curl --proto '=https' --tlsv1.2 -fsSL "$@" # DevSkim: ignore DS440001,DS440016 - a TLS 1.2 floor, not a pin to an old protocol
}

# is_version accepts X.Y.Z or vX.Y.Z: three runs of digits joined by two dots, nothing else (a
# newline is neither a digit nor a dot).
is_version() {
  v=${1#v}
  case $v in
    '' | *[!0-9.]* | .* | *. | *..* | *.*.*.*) return 1 ;;
    *.*.*) return 0 ;;
    *) return 1 ;;
  esac
}

main() {
  if [ -n "${LOLA_VERSION:-}" ]; then
    is_version "$LOLA_VERSION" ||
      die "LOLA_VERSION=$LOLA_VERSION is not a version (X.Y.Z or vX.Y.Z)" "LOLA_VERSION=0.1.0 sh install.sh"
  fi
  base=https://github.com/$repo/releases
  if [ -n "${LOLA_RELEASE_BASE:-}" ]; then
    base=$LOLA_RELEASE_BASE
    printf 'note: downloading from %s (LOLA_RELEASE_BASE)\n' "$base" >&2
  fi

  for tool in curl tar; do
    command -v "$tool" >/dev/null 2>&1 || die "$tool is not installed; this script needs it"
  done
  # No pipefail: a failing hash command leaves an empty hash, which never matches.
  if command -v sha256sum >/dev/null 2>&1; then
    sha256() { sha256sum "$1" | cut -d ' ' -f 1; }
  elif command -v shasum >/dev/null 2>&1; then
    sha256() { shasum -a 256 "$1" | cut -d ' ' -f 1; }
  else
    die "neither sha256sum nor shasum is installed; the download could not be checked"
  fi

  kernel=$(uname -s)
  case $kernel in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) die "this script installs lola on Linux and macOS, not $kernel" \
      "on Windows, follow the README's Install steps for Windows" ;;
  esac
  machine=$(uname -m)
  case $machine in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) die "no lola release is built for $machine; releases are built for amd64 and arm64" \
      "build it from source: https://github.com/$repo#build-from-source" ;;
  esac

  if [ -n "${LOLA_VERSION:-}" ]; then
    tag=v${LOLA_VERSION#v}
  else
    latest=$(fetch -o /dev/null -w '%{url_effective}' "$base/latest") ||
      die "could not look up the latest release at $base/latest" "name the release: LOLA_VERSION=X.Y.Z sh install.sh"
    tag=${latest##*/}
    is_version "$tag" || die "the latest release's URL does not end in a version" "name the release: LOLA_VERSION=X.Y.Z sh install.sh"
    tag=v${tag#v}
  fi
  archive=lola_${tag#v}_${os}_${arch}.tar.gz
  url=$base/download/$tag

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' HUP INT TERM

  printf 'Downloading lola %s for %s/%s\n' "$tag" "$os" "$arch"
  fetch -o "$tmp/$archive" "$url/$archive" ||
    die "could not download $url/$archive" "is $tag a lola release? https://github.com/$repo/releases"
  fetch -o "$tmp/SHA256SUMS" "$url/SHA256SUMS" || die "could not download $url/SHA256SUMS"
  want=$(awk -v name="$archive" '$2 == name { n++; sum = $1 } END { if (n == 1) print sum }' "$tmp/SHA256SUMS")
  [ -n "$want" ] || die "SHA256SUMS of $tag does not list $archive exactly once; nothing was installed"
  case $want in
    *[!0-9a-f]*) want= ;;
    *) ;;
  esac
  [ "${#want}" -eq 64 ] || die "SHA256SUMS of $tag is malformed: the checksum of $archive is not 64 hex digits; nothing was installed"
  got=$(sha256 "$tmp/$archive")
  [ "$got" = "$want" ] ||
    die "checksum mismatch for $archive: SHA256SUMS has $want, the download is $got; nothing was installed" \
      "download again; if it still differs, report it at https://github.com/$repo/issues"
  echo "✓ checksum matches SHA256SUMS"

  if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
    gh attestation verify "$tmp/$archive" --repo "$repo" --signer-workflow "$workflow" \
      --source-ref "refs/tags/$tag" >/dev/null ||
      die "gh attestation verify rejected $archive: no attestation says $workflow built it from $tag; nothing was installed" \
        "update gh, or run this yourself to see why: gh attestation verify $archive --repo $repo --signer-workflow $workflow --source-ref refs/tags/$tag"
    echo "✓ provenance verified: $workflow built $archive"
  else
    echo "⚠ checked against SHA256SUMS only; with gh signed in, this also checks who built it:"
    echo "    gh attestation verify $archive --repo $repo --signer-workflow $workflow --source-ref refs/tags/$tag"
  fi

  mkdir "$tmp/x"
  tar -xzf "$tmp/$archive" -C "$tmp/x" lola || die "could not extract lola from $archive"
  if [ ! -f "$tmp/x/lola" ] || [ -L "$tmp/x/lola" ]; then
    die "$archive holds no lola binary"
  fi
  if [ -n "${LOLA_INSTALL_DIR:-}" ]; then
    dir=$LOLA_INSTALL_DIR
  else
    [ -n "${HOME:-}" ] || die "HOME is not set" "LOLA_INSTALL_DIR=<directory> sh install.sh"
    dir=$HOME/.local/bin
  fi
  mkdir -p "$dir" || die "could not create $dir" "install elsewhere: LOLA_INSTALL_DIR=<directory> sh install.sh"
  install -m 0755 "$tmp/x/lola" "$dir/lola" ||
    die "could not install lola into $dir" "install elsewhere: LOLA_INSTALL_DIR=<directory> sh install.sh"
  echo "✓ installed lola $tag to $dir/lola"
  case :$PATH: in
    *:"$dir":*) ;;
    *)
      echo "→ $dir is not on your PATH; add it to your shell's profile:"
      echo "    export PATH=\"$dir:\$PATH\""
      ;;
  esac
}

main "$@"
