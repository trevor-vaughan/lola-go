#!/usr/bin/env bash
# Scenario A: the Python lola installs fixture modules from a folder, a git server and a zip
# into /work/proj (review for claude-code, gemini-cli, opencode, cursor, copilot-cli and
# copilot-vscode; kit for claude-code and, through --workspace, openclaw, which is not installed
# there, so neither of kit's records migrates) and at user scope, and one from a
# folder with content_dirname "/" beside a module/ directory. It registers the marketplace general
# from a git repository (git+ URL) whose catalog is the only .yml at its root (catalog.yml, which
# lola's own lookup does not try), and the same one again as off, disabled.
# The git server (gitserve.py on 127.0.0.1:8765) is the container's main process.
set -euo pipefail
fx=/e2e/fixtures
mkdir -p /work/proj /work/userdir /srv/git
git init -q /work/tools-src && cp -r "$fx/tools/." /work/tools-src/
git -C /work/tools-src add -A && git -C /work/tools-src commit -qm tools
git clone -q --bare /work/tools-src /srv/git/tools.git
git init -q /work/market-src && cp -r "$fx/market/." /work/market-src/
git -C /work/market-src add -A && git -C /work/market-src commit -qm market
git clone -q --bare /work/market-src /srv/git/market.git
for _ in $(seq 50); do
  python3 -c 'import socket; socket.create_connection(("127.0.0.1", 8765))' 2>/dev/null && break
  sleep 0.1
done
(cd "$fx" && zip -qr /work/kit.zip kit)
lola mod add "$fx/review"
lola mod add http://127.0.0.1:8765/tools.git
lola mod add /work/kit.zip
lola mod add "$fx/rooted" --module-content /
for a in claude-code gemini-cli opencode cursor copilot-cli copilot-vscode; do lola install review -a "$a" /work/proj; done
lola install kit -a claude-code /work/proj
# An absolute --workspace is the project openclaw installs into, here /work/proj.
lola install kit -a openclaw --workspace /work/proj
lola install rooted -a claude-code /work/proj
(cd /work/userdir && lola install tools -a claude-code --scope user)
lola market add general git+http://127.0.0.1:8765/market.git
lola market add off git+http://127.0.0.1:8765/market.git
lola market set off --disable
test -f "$HOME/.lola/market/general.yml" && grep -q 'enabled: false' "$HOME/.lola/market/off.yml"
echo "python lola installed"
