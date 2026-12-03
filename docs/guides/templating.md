# Templates

A guide for lola users; back to the [README](../../README.md).

A template is one file that renders differently for each assistant lola installs to. Every example
is a module under [`examples/templates/`](../../examples/templates/README.md); the output shown is
what lola writes.

## Before you start

You need lola ([install it](../../README.md)) and a clone of this repository. Run every command
from the clone's root, after creating the scratch project once with `mkdir -p /tmp/try`; the steps
may share it. To see opencode's output, add it beside claude-code: `-t claude-code -t opencode@2.0`
(lola needs opencode's version for a new project). Swapping `-t claude-code` for `-t opencode@2.0`
in the shared directory would plan to remove the claude-code files.

## Your first template

A file named `<name>.md.liquid` is a template. Lola renders it once per assistant, frontmatter
included. `target` is the assistant being rendered for, and `{% if %}` chooses text by it.

In the example, `{{ … }}` prints a value, `{% … %}` is logic, and the frontmatter is the `---`
block at the top of the file. A filter after `|` changes a value: `append` adds text, and `json`
writes it as a quoted string, so a `:` or `#` cannot break the YAML (the
[cookbook recipe](template-cookbook.md#put-a-value-with--or--in-frontmatter) shows it).

A `{%-` drops the line break before its tag, so here the chosen line follows the first with no
blank line; `-%}` does the same after a tag.

[`commands/review.md.liquid`](../../examples/templates/first-template/module/commands/review.md.liquid):

```liquid
---
description: {{ "Review the current change for " | append: target | json }}
---
Review the staged change for bugs and unclear names.
{%- if target == "claude-code" %}
Use the Grep tool to find every caller of a function the change renames.
{%- else %}
Search the repository for every caller of a function the change renames.
{%- endif %}
```

claude-code writes [`.claude/commands/review.md`](../../examples/templates/first-template/rendered/claude-code/.claude/commands/review.md):

```markdown
---
description: "Review the current change for claude-code"
---
Review the staged change for bugs and unclear names.
Use the Grep tool to find every caller of a function the change renames.
```

opencode writes [`.opencode/commands/review.md`](../../examples/templates/first-template/rendered/opencode/.opencode/commands/review.md):

```markdown
---
description: "Review the current change for opencode"
---
Review the staged change for bugs and unclear names.
Search the repository for every caller of a function the change renames.
```

Try it: `lola install examples/templates/first-template/module -C /tmp/try -t claude-code`

## Per-assistant keys

When only the frontmatter differs, put the keys in a `<base>.targets.yaml` beside the component,
one block per assistant. For `agents/reviewer.md.liquid`, the keys go in
`agents/reviewer.targets.yaml`. A component is a command, agent or skill. Lola merges the block into
the frontmatter, for plain `.md` files too; a template also reads the block as `attrs`.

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

[`agents/reviewer.md.liquid`](../../examples/templates/attribute-files/module/agents/reviewer.md.liquid):

```liquid
---
description: Reviews a change and reports problems by file and line.
---
You review code changes.
{%- if attrs.model %} You run as {{ attrs.model }}.{% endif %}
Report each problem with its file and line.
```

claude-code writes [`.claude/agents/reviewer.md`](../../examples/templates/attribute-files/rendered/claude-code/.claude/agents/reviewer.md):

```markdown
---
name: reviewer
description: Reviews a change and reports problems by file and line.
model: sonnet
tools:
  - Read
  - Grep
  - Glob
---
You review code changes. You run as sonnet.
Report each problem with its file and line.
```

Lola adds `name: reviewer` from the path for claude-code and gemini-cli, and writes the `tools`
list in block form.

opencode writes [`.opencode/agents/reviewer.md`](../../examples/templates/attribute-files/rendered/opencode/.opencode/agents/reviewer.md):

```markdown
---
mode: subagent
description: Reviews a change and reports problems by file and line.
model: anthropic/claude-sonnet-4
---
You review code changes. You run as anthropic/claude-sonnet-4.
Report each problem with its file and line.
```

Lola adds `mode: subagent` itself, and no `name:`.

Try it: `lola install examples/templates/attribute-files/module -C /tmp/try -t claude-code`

## Values your users choose

A module declares defaults under `vars:` in `lola.yml`; templates read them as `vars.<name>`.

[`lola.yml`](../../examples/templates/vars/module/lola.yml):

```yaml
name: vars
vars:
  language: go
  test_command: go test ./...
```

[`commands/test.md.liquid`](../../examples/templates/vars/module/commands/test.md.liquid):

```liquid
---
description: {{ "Run the " | append: vars.language | append: " tests and fix failures" | json }}
---
Run `{{ vars.test_command }}`. For each failing test, read it, find the cause in the {{ vars.language }} code, and fix it.
```

`lola install` creates `/tmp/try/.lola/project.yml` with an entry for the module. A project
overrides a default by adding a `vars:` line under that entry (an excerpt, with the line added):

```yaml
modules:
  - name: vars
    source: …
    vars: {language: python, test_command: pytest}
```

Then `lola sync --trust=entries` renders again. Lola asks before it uses a changed `project.yml`
entry; the flag accepts the change, and with no terminal lola refuses without it. claude-code now
writes [`.claude/commands/test.md`](../../examples/templates/vars/rendered-override/claude-code/.claude/commands/test.md):

```markdown
---
description: "Run the python tests and fix failures"
---
Run `pytest`. For each failing test, read it, find the cause in the python code, and fix it.
```

Try it:

1. `lola install examples/templates/vars/module -C /tmp/try -t claude-code`
2. Add the `vars:` line under the module's entry in `/tmp/try/.lola/project.yml`.
3. `lola sync -C /tmp/try --trust=entries`

## Shared text

Text several components repeat belongs in a partial, a `.liquid` file under `_partials/`.
`{% include 'header' %}` reads `_partials/header.liquid`, or `_partials/header.<assistant>.liquid`
when that exists ([partials](../reference/templates.md#partials)).

[`_partials/header.liquid`](../../examples/templates/partials/module/_partials/header.liquid):

```liquid
Follow the team style guide in docs/style.md.
```

[`_partials/header.claude-code.liquid`](../../examples/templates/partials/module/_partials/header.claude-code.liquid):

```liquid
Follow the team style guide in docs/style.md; read it with the Read tool first.
```

[`commands/document.md.liquid`](../../examples/templates/partials/module/commands/document.md.liquid):

```liquid
---
description: Write documentation for the code you changed.
---
{% include 'header' -%}
Document every exported function the change adds.
```

For claude-code the claude-code variant takes the header's place, so it writes
[`.claude/commands/document.md`](../../examples/templates/partials/rendered/claude-code/.claude/commands/document.md):

```markdown
---
description: Write documentation for the code you changed.
---
Follow the team style guide in docs/style.md; read it with the Read tool first.
Document every exported function the change adds.
```

opencode has no variant, so it writes [`.opencode/commands/document.md`](../../examples/templates/partials/rendered/opencode/.opencode/commands/document.md)
with the plain header:

```markdown
---
description: Write documentation for the code you changed.
---
Follow the team style guide in docs/style.md.
Document every exported function the change adds.
```

Try it: `lola install examples/templates/partials/module -C /tmp/try -t claude-code`

## When it goes wrong

A template that cannot render refuses the install. `lola check <module> -t <assistant>` renders
every template without installing and lists every error; the cookbook recipe
[Reading a template error](template-cookbook.md#reading-a-template-error) walks through one.

## Next

The [templates reference](../reference/templates.md) states every rule; the [template cookbook](template-cookbook.md) has recipes.
