# Template cookbook

A guide for lola users; back to the [README](../../README.md).

Recipes for common template jobs, one each: the problem, the example, and what lola writes. New to
templates? Read the [templating tutorial](templating.md) first; each recipe links the
[reference](../reference/templates.md) section that owns its rule. Every example is a module under
[`examples/templates/`](../../examples/templates/README.md).

Run each `Try it` from a clone of this repository, into a scratch project made once with
`mkdir -p /tmp/try` (see the tutorial's [Before you start](templating.md#before-you-start); it
also says how to see OpenCode's output). Recipes 1 to 3 are short forms of the tutorial's steps.

- [A different model for each assistant](#a-different-model-for-each-assistant)
- [Let users pick a value](#let-users-pick-a-value)
- [Share boilerplate between components](#share-boilerplate-between-components)
- [Put a value with `:` or `#` in frontmatter](#put-a-value-with--or--in-frontmatter)
- [Run a shell line for Claude Code only](#run-a-shell-line-for-claude-code-only)
- [Reading a template error](#reading-a-template-error)

## A different model for each assistant

**Problem.** One agent should run as `sonnet` on Claude Code, but OpenCode and Gemini CLI name
models differently.

Put one block per assistant in a `.targets.yaml` beside the agent; no template is needed for the
frontmatter.

[`agents/reviewer.targets.yaml`](../../examples/templates/attribute-files/module/agents/reviewer.targets.yaml):

```yaml
claude-code:
  model: sonnet
  tools: [Read, Grep, Glob]
opencode:
  model: anthropic/claude-sonnet-4
gemini-cli:
  model: gemini-2.5-pro
```

To use the value in the body too, write `{{ attrs.model }}` in the template.

**Result.** The opencode agent file gets `model: anthropic/claude-sonnet-4`; claude-code gets
`model: sonnet` and its `tools:` list, gemini-cli `model: gemini-2.5-pro`. The full files are in the
tutorial's [per-assistant keys step](templating.md#per-assistant-keys).

Try it: `lola install examples/templates/attribute-files/module -C /tmp/try -t claude-code`

Rules: [attribute files](../reference/templates.md#attribute-files).

## Let users pick a value

**Problem.** The test command and language differ per project, and the module should not fork for
each.

Declare defaults under `vars:` in `lola.yml` and read them as `vars.<name>`.

[`lola.yml`](../../examples/templates/vars/module/lola.yml):

```yaml
name: vars
vars:
  language: go
  test_command: go test ./...
```

A template reads them as `{{ vars.language }}` and `{{ vars.test_command }}`. A project overrides a
default by adding a `vars:` line under the module's entry in `.lola/project.yml`:

```yaml
    vars: {language: python, test_command: pytest}
```

A vars-only edit to `project.yml` is shown and asked about like any change, so run
`lola sync --trust=entries` to accept it.

**Result.** claude-code's `.claude/commands/test.md` now says ``Run `pytest`.`` instead of
``Run `go test ./...`.`` The tutorial's [values step](templating.md#values-your-users-choose) shows
the whole walk-through.

Try it: `lola install examples/templates/vars/module -C /tmp/try -t claude-code`, add the `vars:`
line to the entry in `/tmp/try/.lola/project.yml`, then `lola sync -C /tmp/try --trust=entries`.

Rules: [vars](../reference/templates.md#vars).

## Share boilerplate between components

**Problem.** Two commands open with the same instruction, and Claude Code's copy should say a
little more.

Move the text to a partial under `_partials/` and include it with `{% include 'header' -%}`. A
variant named `header.claude-code.liquid` replaces `header.liquid` for Claude Code alone.

[`_partials/header.liquid`](../../examples/templates/partials/module/_partials/header.liquid):

```liquid
Follow the team style guide in docs/style.md.
```

[`_partials/header.claude-code.liquid`](../../examples/templates/partials/module/_partials/header.claude-code.liquid):

```liquid
Follow the team style guide in docs/style.md; read it with the Read tool first.
```

`commands/document.md.liquid` and `commands/rename.md.liquid` both include `header`, so changing
the text happens once.

**Result.** Claude Code's commands open with the longer line; OpenCode and Gemini CLI get the plain
line, `Follow the team style guide in docs/style.md.` The tutorial's
[shared text step](templating.md#shared-text) shows both outputs.

Try it: `lola install examples/templates/partials/module -C /tmp/try -t claude-code`

Rules: [partials](../reference/templates.md#partials).

## Put a value with `:` or `#` in frontmatter

**Problem.** A description such as `Triage: label the issue #fast` breaks YAML when pasted in
unquoted: the `:` makes a syntax error, and a `#` after a space starts a comment.

Keep the value in `lola.yml`, and add `| json` after it, inside the braces: `json` writes the value
as one quoted string.

[`lola.yml`](../../examples/templates/frontmatter-json/module/lola.yml):

```yaml
name: frontmatter-json
vars:
  summary: "Triage: label the issue #fast"
```

[`commands/triage.md.liquid`](../../examples/templates/frontmatter-json/module/commands/triage.md.liquid):

```liquid
---
description: {{ vars.summary | json }}
---
Read the issue, then label it.
```

**Result.** claude-code writes [`.claude/commands/triage.md`](../../examples/templates/frontmatter-json/rendered/claude-code/.claude/commands/triage.md):

```markdown
---
description: "Triage: label the issue #fast"
---
Read the issue, then label it.
```

Leave `| json` off and lola refuses the install instead of writing a description YAML would
change. To see it, copy the module and take `| json` off line 2 of the copy's template, so the line
reads `description: {{ vars.summary }}`:

```bash
cp -r examples/templates/frontmatter-json/module /tmp/fj
```

Then `lola install /tmp/fj -C /tmp/try -t claude-code` prints:

```text
project /tmp/try: project.yml
error: frontmatter-json: claude-code command triage: commands/triage.md.liquid:2: in frontmatter, YAML would read "Triage: label the issue #fast" as a syntax error; end that {{ }} with | json
  hint: lola check -C /tmp/try /tmp/fj --target claude-code
```

Other values are refused with the same advice:

- A value whose only problem is a `#` after a space is reported as a comment instead ("YAML would
  read ... as a comment").
- A line break in the value is refused too.

Try it: `lola install examples/templates/frontmatter-json/module -C /tmp/try -t claude-code`

Rules: [templates reference](../reference/templates.md#templates).

## Run a shell line for Claude Code only

**Problem.** `` !`git status --short` `` runs a shell command when you invoke the slash command
(Claude Code syntax). The three assistants differ:

- Claude Code checks it against its permissions.
- OpenCode runs it without those checks.
- Gemini CLI does not run it and sends it to the model as text.

Branch on `target` so Claude Code gets the shell line and the others get an instruction. The `-%}`
markers trim the line break after a tag, as the tutorial's
[whitespace note](templating.md#your-first-template) explains.

[`commands/status.md.liquid`](../../examples/templates/claude-only-shell/module/commands/status.md.liquid):

```liquid
---
description: Summarize the working tree's changes.
---
{% if target == "claude-code" -%}
The working tree: !`git status --short`
{%- else -%}
Run `git status --short` and read its output.
{%- endif %}
Summarize what changed and what is left to commit.
```

**Result.** claude-code writes [`.claude/commands/status.md`](../../examples/templates/claude-only-shell/rendered/claude-code/.claude/commands/status.md):

```markdown
---
description: Summarize the working tree's changes.
---
The working tree: !`git status --short`
Summarize what changed and what is left to commit.
```

opencode writes [`.opencode/commands/status.md`](../../examples/templates/claude-only-shell/rendered/opencode/.opencode/commands/status.md):

```markdown
---
description: Summarize the working tree's changes.
---
Run `git status --short` and read its output.
Summarize what changed and what is left to commit.
```

Without the branch, `lola check` flags the shell line for each assistant that cannot run it as
Claude Code does. To see it, copy the module and replace the template with the shell line alone:

```bash
cp -r examples/templates/claude-only-shell/module /tmp/cos
cat > /tmp/cos/commands/status.md.liquid <<'EOF'
---
description: Summarize the working tree's changes.
---
The working tree: !`git status --short`
Summarize what changed and what is left to commit.
EOF
```

Then `lola check /tmp/cos -t opencode@2.0` prints a warning (after a note, if opencode is not on
your `PATH`). The `…` in lola's hints is lola's own placeholder:

```text
⚠ claude-only-shell: opencode command status: opencode runs !`…` without Claude's permission checks (allowed-tools is dropped)
    hint: if the shell needs Claude's permission checks, wrap it in {% if target != "opencode" %}…{% endif %} in the command's .md.liquid template
```

and `lola check /tmp/cos -t gemini-cli` skips the command:

```text
✗ skipped claude-only-shell: gemini-cli command status: gemini-cli does not run !`…`; the command would send it to the model as text
    hint: rewrite !`…` as gemini-cli's !{…} in the command's .md.liquid template, inside {% if target == "gemini-cli" %}…{% else %}!`…`{% endif %}
```

The example itself is clean for every assistant, since the branch keeps the shell line out of the
other two; this reports `renders everything` for each:

```bash
lola check examples/templates/claude-only-shell/module -t claude-code -t opencode@2.0 -t gemini-cli
```

Try it: `lola install examples/templates/claude-only-shell/module -C /tmp/try -t claude-code`

Rules: [templates reference](../reference/templates.md#templates).

## Reading a template error

**Problem.** An install stops with an error naming a template, and you need to find the mistake.

A template that cannot render refuses the whole install, and nothing is written. Here the template
reads `vars.langauge`, a typo for the declared `language`:

[`commands/lint.md.liquid`](../../examples/templates/broken/module/commands/lint.md.liquid):

```liquid
---
description: Lint the code you changed.
---
Run the {{ vars.langauge }} linter on the files you changed.
```

**Result.** `lola install examples/templates/broken/module -C /tmp/try -t claude-code` prints,
with `~/lola` standing for where your clone is:

```text
project /tmp/try: project.yml
error: broken: claude-code command lint: commands/lint.md.liquid:4: vars.langauge is not declared; broken declares language
  hint: lola check -C /tmp/try ~/lola/examples/templates/broken/module --target claude-code
```

Read the error left to right: the module (`broken`), the assistant it was rendering for
(`claude-code`), the component (`command lint`), then the file, the line (`:4`) and what is wrong.
`broken declares language` lists the names it does declare, which is the fix.

The hint is a command to run. `lola check` renders every template for that assistant and lists one
line per error, not just the first. Install refuses the whole run; check reports the component as
skipped and goes on:

```text
✗ skipped broken: claude-code command lint: commands/lint.md.liquid:4: vars.langauge is not declared; broken declares language
```

To fix it, copy the module to `/tmp` first (`cp -r examples/templates/broken/module /tmp/br`),
correct `langauge` to `language` on line 4 of `/tmp/br/commands/lint.md.liquid`, and install the
copy again: `lola install /tmp/br -C /tmp/try -t claude-code`. The command is written with
`Run the go linter on the files you changed.`

Rules: [templates reference](../reference/templates.md#templates).
