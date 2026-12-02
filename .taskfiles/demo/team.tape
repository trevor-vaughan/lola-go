# lola - a teammate's first sync. Rendered by `task demo`; see scripts/demo.sh.
# The Output path here is a placeholder: the task overrides it with `vhs -o`.
# The sandbox is a fresh clone of a project whose .lola/project.yml lists one module, with a
# pre-answered theme question, an empty cache and no trust yet.
Output "team.gif"

Require lola

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set Theme "Catppuccin Mocha"
Set FontSize 20
# Wider than the tour: the trust listing prints a 96-column digest line, which wraps mid-word below 1400.
Set Width 1400
Set Height 640
Set Padding 20
Set WindowBar Colorful
Set TypingSpeed 34ms

# --- sandbox setup (hidden): land in the demo project with a clean prompt -----
# VHS sets NO_COLOR in its session: LOLA_COLOR=1 overrides it for lola itself, and
# unsetting NO_COLOR lets the pager chrome style too. The prompt glyph is spelled in octal
# (\342\200\272) because VHS's Type drops non-ASCII characters. PATH comes from demo.sh so
# lola sees no host assistants or paths; HOME and XDG_* stay as demo.sh set them.
Hide
Type `export LOLA_COLOR=1 PS1='\[\e[38;5;170m\]\342\200\272\[\e[0m\] '; unset NO_COLOR` Enter
Type `export PATH="$LOLA_DEMO_PATH"; cd "$LOLA_DEMO_DIR" && clear` Enter
Show

# --- scene 1: the first sync asks for trust ------------------------------------
Type "# a teammate clones the project and syncs" Enter
Sleep 1s
Type "lola sync --project" Enter
Sleep 4s
# The question lists its choices with Cancel preselected: two Ups reach "Trust all".
Up
Sleep 800ms
Up
Sleep 3s
Enter
Sleep 4s

# --- scene 2: what the sync installed ------------------------------------------
Hide
Type "clear" Enter
Show
Type "# pinned, trusted, installed" Enter
Sleep 600ms
Type "lola list --project" Enter
Sleep 3.5s

# --- scene 3: the next sync has nothing to do ----------------------------------
Type "# nothing to do next time" Enter
Sleep 600ms
Type "lola sync --project" Enter
Sleep 3.5s
