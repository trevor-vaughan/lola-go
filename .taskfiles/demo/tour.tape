# lola - the tour. Rendered by `task demo`; see scripts/demo.sh.
# The Output path here is a placeholder: the task overrides it with `vhs -o`.
# The sandbox is a throwaway git project with one commit and a pre-answered theme question;
# the module is scaffolded by the tape itself.
Output "tour.gif"

Require lola

Set Shell "bash"
Set FontFamily "DejaVu Sans Mono"
Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1200
Set Height 640
Set Padding 20
Set WindowBar Colorful
Set TypingSpeed 34ms

# --- sandbox setup (hidden): land in the demo project with a clean prompt -----
# VHS sets NO_COLOR in its session: LOLA_COLOR=1 overrides it for lola itself, and
# unsetting NO_COLOR lets the pager chrome style too. The prompt glyph is spelled in octal
# (\342\200\272) because VHS's Type drops non-ASCII characters. PATH comes from demo.sh so
# `lola check` does not probe the host's assistants; HOME and XDG_* stay as demo.sh set them.
Hide
Type `export LOLA_COLOR=1 PS1='\[\e[38;5;170m\]\342\200\272\[\e[0m\] '; unset NO_COLOR` Enter
Type `export PATH="$LOLA_DEMO_PATH"; cd "$LOLA_DEMO_DIR" && clear` Enter
Show

# --- scene 1: scaffold a module ------------------------------------------------
Type "# lola installs skills, commands, agents and MCP servers into each assistant" Enter
Sleep 1s
Type "lola init ../my-module" Enter
Sleep 3s

# --- scene 2: install once, rendered for two assistants ------------------------
Type "# install once, rendered for two assistants" Enter
Sleep 600ms
Type "lola install ../my-module --scope project -t claude-code -t gemini-cli" Enter
Sleep 2.5s
# The install form: Enter accepts the skills step, Enter the commands step, then the review.
Enter
Sleep 1.5s
Enter
Sleep 3s
Type "y" Enter
Sleep 5s

# --- scene 3: what is installed ------------------------------------------------
Hide
Type "clear" Enter
Show
Type "# what is installed, and where" Enter
Sleep 600ms
Type "lola list" Enter
Sleep 3.5s

# --- scene 4: what each assistant would drop or adapt --------------------------
Type "# what would each assistant drop or adapt?" Enter
Sleep 600ms
Type "lola check ../my-module -t claude-code,gemini-cli,cursor" Enter
Sleep 4s

# --- scene 5: remove exactly what lola wrote -----------------------------------
Hide
Type "clear" Enter
Show
Type "# remove exactly what lola wrote" Enter
Sleep 600ms
Type "lola uninstall my-module -y" Enter
Sleep 3s
Type "# only lola's own .lola/ project record is left (its targets and lock)" Enter
Sleep 600ms
Type "git status --short" Enter
Sleep 3.5s
