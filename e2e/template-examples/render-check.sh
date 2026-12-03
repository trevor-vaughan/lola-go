#!/bin/sh
# Installs examples/templates/<example>/module into a fresh project per assistant and diffs the
# tree it writes (all but .lola/) against rendered/<assistant>/, then requires lola check to
# report no finding for the module.
set -eu
ex="/examples/templates/$1"
for t in claude-code opencode@2.0 gemini-cli; do
  a="${t%@*}"
  p="/work/$1-$a"
  mkdir "$p"
  /opt/lola-go/lola-go install "$ex/module" -C "$p" --scope project -t "$t" >"$p.log" 2>&1 || { cat "$p.log"; exit 1; }
  diff -r --exclude=.lola "$p" "$ex/rendered/$a"
done
/opt/lola-go/lola-go check "$ex/module" -t claude-code -t opencode@2.0 -t gemini-cli --json >"/tmp/$1-check.json"
python3 -c '
import json, sys
doc = json.load(open(sys.argv[1]))
found = [f for m in doc["modules"] for f in m["findings"]]
assert found == [], found
' "/tmp/$1-check.json"
echo "ok $1"
