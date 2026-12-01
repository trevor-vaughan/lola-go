#!/usr/bin/env bash
#
# Render a lola VHS demo tape into a GIF.
#
# Each demo runs against a throwaway home and git project under $(mktemp -d), never the real
# HOME or working tree: lola state from the real machine would make the recording wrong and
# unreproducible. The sandbox also lets the recording run a freshly built lola on hosts where the
# repository lives on a noexec mount.
#
# Usage: demo.sh <root_dir> <scenario> <tape> <output_gif>
#   root_dir    repository root (locates ./cmd/lola and .tools/bin/vhs)
#   scenario    tour | team  selects how the sandbox project is seeded
#   tape        path to the .tape file to render
#   output_gif  path to write the finished GIF to
#
# Requires on PATH: go, vhs (task go:demo-tools), ttyd and ffmpeg (your package manager), and the
# DejaVu Sans Mono font (dejavu-sans-mono-fonts / fonts-dejavu-core), which has lola's glyphs.
set -euo pipefail

if [[ $# -ne 4 ]]; then
  echo "usage: demo.sh <root_dir> <scenario> <tape> <output_gif>" >&2
  exit 2
fi

ROOT_DIR=$1
SCENARIO=$2
TAPE=$3
OUTPUT_GIF=$4

export PATH="$ROOT_DIR/.tools/bin:$PATH"

case "$SCENARIO" in
  tour) seed=seed_tour ;;
  team) seed=seed_team ;;
  *)
    echo "demo.sh: unknown scenario '$SCENARIO' (want tour or team)" >&2
    exit 2
    ;;
esac

missing_hint() {
  case "$1" in
    vhs) echo "run 'task go:demo-tools'" ;;
    *) echo "install it with your package manager" ;;
  esac
}
for tool in go vhs ttyd ffmpeg fc-list; do
  command -v "$tool" >/dev/null 2>&1 || {
    hint=$(missing_hint "$tool")
    echo "demo.sh: '$tool' not found on PATH: $hint" >&2
    exit 1
  }
done

# The default font lacks the check, warning, cross and arrow glyphs lola prints; they would
# render as solid blocks.
fc-list ':charset=2713 26a0 2717 2192 25b8' family | grep -q 'DejaVu Sans Mono' || {
  echo "demo.sh: font 'DejaVu Sans Mono' not found: install dejavu-sans-mono-fonts (fonts-dejavu-core on Debian)" >&2
  exit 1
}

[[ -f "$TAPE" ]] || {
  echo "demo.sh: tape not found: $TAPE" >&2
  exit 1
}

WORK=$(mktemp -d "${TMPDIR:-/tmp}/lola-demo.XXXXXX")
trap 'rm -rf "$WORK"' EXIT

# The binary lives outside the project ($WORK/bin vs $WORK/my-project) so the tour's closing
# `git status` stays honest.
mkdir -p "$WORK/bin"
# Built before HOME is exported below, on purpose: the build reuses the real Go module and build cache.
(cd "$ROOT_DIR" && go build -trimpath -ldflags "-X github.com/trevor-vaughan/lola-go/internal/cli.version=demo" -o "$WORK/bin/lola" ./cmd/lola)
export PATH="$WORK/bin:$PATH"

export HOME="$WORK/home"
export XDG_CONFIG_HOME="$HOME/.config"
export XDG_DATA_HOME="$HOME/.local/share"
export XDG_CACHE_HOME="$HOME/.cache"
export XDG_STATE_HOME="$HOME/.local/state"
export GIT_CONFIG_GLOBAL=/dev/null
export GIT_CONFIG_SYSTEM=/dev/null
export GIT_AUTHOR_NAME="Ada Lovelace" GIT_AUTHOR_EMAIL="ada@example.com"
export GIT_COMMITTER_NAME="Ada Lovelace" GIT_COMMITTER_EMAIL="ada@example.com"

# lola asks once whether the terminal background is dark; the answer is config.yaml's `theme:`.
# Pre-answer it so the recording does not open on the question.
mkdir -p "$XDG_CONFIG_HOME/lola"
printf 'version: 1\ntheme: dark\n' >"$XDG_CONFIG_HOME/lola/config.yaml"

seed_tour() {
  mkdir -p "$WORK/my-project"
  git -C "$WORK/my-project" init -q -b main
  printf '# Demo project\n' >"$WORK/my-project/README.md"
  git -C "$WORK/my-project" add README.md
  git -C "$WORK/my-project" commit -qm "docs: add a README"
  DEMO_DIR="$WORK/my-project"
}

# A teammate's fresh clone of a project that shares a module through .lola/project.yml.
# lola reads a module source that is a local path as a folder, never as a git repository, so the
# module is served from bare repositories under $WORK/remote that a git `insteadOf` rule maps
# behind a made-up https URL; the rule and protocol.file.allow live in $WORK/gitconfig, which
# the recording's git (and so lola) reads. The author installs from their own home; the
# teammate's home starts with an empty cache and no trust.
seed_team() {
  local remote_url=https://git.example.com/acme
  mkdir -p "$WORK/remote"
  printf '[url "file://%s/remote/"]\n\tinsteadOf = %s/\n[protocol "file"]\n\tallow = always\n' \
    "$WORK" "$remote_url" >"$WORK/gitconfig"
  export GIT_CONFIG_GLOBAL="$WORK/gitconfig"

  lola init "$WORK/review-kit" >/dev/null
  git -C "$WORK/review-kit" init -q -b main
  git -C "$WORK/review-kit" add -A
  git -C "$WORK/review-kit" commit -qm "feat: add review-kit"
  git clone -q --bare "$WORK/review-kit" "$WORK/remote/review-kit.git"

  mkdir -p "$WORK/api"
  git -C "$WORK/api" init -q -b main
  printf '# API\n' >"$WORK/api/README.md"
  git -C "$WORK/api" add README.md
  git -C "$WORK/api" commit -qm "docs: add a README"
  (
    export HOME="$WORK/author-home" XDG_CONFIG_HOME="$WORK/author-home/.config" \
      XDG_DATA_HOME="$WORK/author-home/.local/share" XDG_CACHE_HOME="$WORK/author-home/.cache" \
      XDG_STATE_HOME="$WORK/author-home/.local/state"
    lola install "$remote_url/review-kit.git" --scope project -t claude-code -C "$WORK/api" -y >/dev/null
  )
  git -C "$WORK/api" add .lola
  git -C "$WORK/api" commit -qm "chore: share review-kit with lola"
  git clone -q --bare "$WORK/api" "$WORK/remote/api.git"
  git clone -q "$WORK/remote/api.git" "$WORK/project"
  DEMO_DIR="$WORK/project"
}

"$seed"

# `lola check` probes the assistants on PATH; the recorded shell gets a PATH without the
# host's own installs, so the recording shows no host paths or versions.
# The tape's hidden preamble reads $LOLA_DEMO_DIR to cd into the project and $LOLA_DEMO_PATH to
# set PATH; -o overrides the tape's placeholder Output path.
mkdir -p "$(dirname "$OUTPUT_GIF")"
LOLA_DEMO_PATH="$WORK/bin:/usr/bin:/bin" LOLA_DEMO_DIR="$DEMO_DIR" vhs -o "$OUTPUT_GIF" "$TAPE"

echo "demo.sh: wrote $OUTPUT_GIF"
