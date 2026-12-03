# Template examples

Modules the template documentation excerpts. Each example holds its source and what lola writes
for it, and `task e2e -- template-examples` installs every source and diffs the result against
the checked-in output, so the docs cannot drift from lola.

| Example | Shows |
| --- | --- |
| `first-template` | `target` and `json` in a command; a branch for one assistant |
| `attribute-files` | per-assistant attributes (`attrs.model`, `tools`) from a `.targets.yaml` beside an agent |
| `vars` | module `vars` in a command, and an entry's override in `.lola/project.yml` |
| `partials` | `_partials/` with a per-assistant variant (`header.claude-code.liquid`) |
| `frontmatter-json` | a value with `:` and `#` kept one YAML value by `json` |
| `claude-only-shell` | a `!` shell line for Claude Code only, a plain instruction elsewhere |
| `broken` | an undeclared var (`vars.langauge`); has no `rendered/`, the suite asserts its error |

## Layout

- `<example>/module/`: the module source.
- `<example>/rendered/<assistant>/`: the project tree (everything but `.lola/`) after installing
  the module for `claude-code`, `opencode` and `gemini-cli`.
- `vars/rendered-override/claude-code/`: the same after the entry's
  `vars: {language: python, test_command: pytest}` is added to `.lola/project.yml` and synced.

Never edit `rendered/` by hand; regenerate it.

## Regenerate

Copy each `module/` outside the checkout first: inside a git work tree lola lists a folder
source's files with `git ls-files --cached --others --exclude-standard`, so what git ignores
(a contributor's global ignore, say) is invisible to it and `lola install` can report "no module
found". Use an isolated home and a `PATH` with no assistant
binaries, so nothing real is probed:

```bash
t="$(mktemp -d)"; cp -R examples/templates/vars/module "$t/module"
env HOME="$t/home" XDG_CONFIG_HOME="$t/home/.config" XDG_DATA_HOME="$t/home/.local/share" \
    XDG_CACHE_HOME="$t/home/.cache" XDG_STATE_HOME="$t/home/.local/state" PATH=/usr/bin:/bin \
  bin/lola install "$t/module" -C "$t/claude-code" --scope project -t claude-code
rsync -a --delete --exclude=.lola "$t/claude-code/" examples/templates/vars/rendered/claude-code/
```

Use `-t opencode@2.0` for opencode (its output goes to `rendered/opencode`) and `-t gemini-cli`.
For `rendered-override`, append `    vars: {language: python, test_command: pytest}` to
`$t/claude-code/.lola/project.yml`, run `lola sync -C "$t/claude-code" --trust=entries` (same
environment), then copy as above. Run `task e2e -- template-examples` to confirm.
