# Using lola

For lola users; back to the [README](../README.md).

<!-- Each command's reference lives in reference/<command>.md (`lola cache add` etc. are
     sections of reference/cache.md). This page keeps what the commands share. -->

This is the reference: one page per command under [reference/](reference/), indexed under
"Commands" below in the order `lola help` lists them, then the concepts the commands share.
`lola help` is the always-current summary (`lola help --all` prints the global flags once, then
every command with its aliases and own flags). This page describes this
build.

The guides walk through one workflow each:
[choosing what to install](guides/choosing-what-to-install.md), [target specs](guides/target-specs.md),
[authoring modules](guides/authoring-modules.md), [templating](guides/templating.md),
[sync and trust](guides/sync-and-trust.md), [profiles](guides/profiles.md),
[remote profiles](guides/remote-profiles.md), [bundles](guides/bundles.md),
[config and selections](guides/config-and-selections.md), [install scripts](guides/install-scripts.md),
[install trust kinds](guides/install-trust-kinds.md), [profile walkthroughs](guides/profile-walkthroughs.md),
[syncing lola between machines](guides/syncing-lola-between-machines.md),
[marketplaces](guides/marketplaces.md), [migrating from LobsterTrap/lola](guides/migrating.md) and
[tidying](guides/tidying.md).

## Commands

Every command takes the global flags: `--json` and `--plain` pick the
[output](#output-contract), `--no-pager` prints without lola's [viewer](#output-contract), and
`--project`, `--user`, `-C/--root <dir>` and `-s/--scope project|user|both` pick the
[scope](guides/choosing-what-to-install.md#choosing-a-scope). Under "Refusals" on each command's page, each quoted
message is what follows `error:`; a hint that runs a command repeats your run's output, scope,
`-C`, `-t` and `-n` flags (the command a dry run ends with, which applies it, drops `-n`).

A hint keeps your `-y` only where it runs what you asked at the one scope you asked it of: the command
your dry run ends with, or your command completed with the scope or assistant it lacked, or with
an ambiguous profile name qualified. A hint that changes or narrows a scope you chose, names
another profile or command, or is a dry run (`lola sync`'s `see them: … -n`, any of `lola
tidy`'s under `-n`) leaves `-y` out.

The exceptions to these rules are listed in the "Known limitations"
paragraph that ends the pages of [`lola sync`](reference/sync.md#lola-sync),
[`lola profile`](reference/profile.md#lola-profile) and [Sources and the cache](guides/sources-and-the-cache.md).

Each command has its own page, in the order `lola help` lists them:

- [`lola install`](reference/install.md#lola-install): Install modules into this project (or `--user`).
- [`lola sync`](reference/sync.md#lola-sync): Make this project (or `--user`) match its manifest.
- [`lola uninstall`](reference/uninstall.md#lola-uninstall): Remove modules from this project (or `--user`).
- [`lola list`](reference/list.md#lola-list): List installed modules and their status per target.
- [`lola update`](reference/update.md#lola-update): Update the installed modules from their sources.
- [`lola tidy`](reference/tidy.md#lola-tidy): Move what lola does not manage to the trash.
- [`lola profile`](reference/profile.md#lola-profile): List your profiles, show one, or turn them on and off.
- [`lola market`](reference/market.md#lola-market): List, add and update the marketplaces whose catalogs you browse, and the ones lola knows; on a terminal, a picker that also opens a marketplace's entries and installs or uninstalls one.
- [`lola check`](reference/check.md#lola-check): Report what each assistant would lose, change or skip from a module.
- [`lola info`](reference/info.md#lola-info): Show a module, the code it runs and what installing it here would do.
- [`lola search`](reference/search.md#lola-search): Search for modules by name, description or keyword.
- [`lola init`](reference/init.md#lola-init): Create a new module in a directory.
- [`lola cache`](reference/cache.md#lola-cache): Manage your module cache (`add`, `rm`, `clean`, `list`, `update`, `search`).
- [`lola migrate`](reference/migrate.md#lola-migrate): Move from the Python lola: install its modules with lola and clean up.
- [`lola repair`](reference/repair.md#lola-repair): Forget lock.json entries lola could not have written.
- [`lola trash`](reference/trash.md#lola-trash): List, restore and empty lola's trash.
- [`lola version`](reference/version.md#lola-version): Print lola's version.
- [`lola completion`](reference/completion.md#lola-completion): Print a shell completion script.
- [`lola help`](reference/help.md#lola-help): Show help for lola or a command.

## Sources and the cache

How lola reads sources and keeps them in its cache. It has its own page: [Sources and the cache](guides/sources-and-the-cache.md).

## Templates

How a module's `.md.liquid` files render per assistant. It has its own page: [Templates](reference/templates.md).

## Scopes and targets

- **Project scope** (`--project`, or `-C <dir>` for another directory): files go into the
  project; state lives in `.lola/`. `lola install` creates a `-C` or Other directory that does
  not exist yet, after asking on a terminal or under `-y`/`--force`, never in a dry run. Which scope a command acts on without a flag is in
  [Choosing a scope](guides/choosing-what-to-install.md#choosing-a-scope).
- **User scope** (`--user`): files go into your home directory (OpenCode's into
  `$XDG_CONFIG_HOME/opencode/`); state lives under `$XDG_CONFIG_HOME/lola/` (your default
  profile `profiles/default.yml`, the base) and `$XDG_STATE_HOME/lola/` (ledger `lock.json`). Rules installed at user scope
  apply in every project.

The targets are `claude-code` (Claude Code), `gemini-cli` (Gemini CLI), `opencode`
(OpenCode), `cursor` (Cursor), `copilot` (GitHub Copilot), `windsurf` (Windsurf, now Devin Desktop), `codex` (OpenAI Codex), `openclaw` (OpenClaw, skills only) and `agents` (skills only, into `.agents/skills`, which Codex, Cursor, Copilot, Amp,
Gemini CLI and OpenCode read; see [the agents target](guides/choosing-what-to-install.md#skills-for-every-tool-the-agents-target)).
`agents` has no command to look for: it is set up where `.agents/skills/` exists, lola offers it
only there, and off a terminal never beside an assistant that is set up.

When you do not pass `-t`, lola uses the manifest's targets. Otherwise it offers the assistants
installed on your machine (their command, `claude`, `gemini`, `opencode`, `cursor` or `cursor-agent`, `copilot`, `codex`, `openclaw`, or `devin-desktop` or `windsurf`, is on your `PATH`). lola never runs `cursor`, `copilot` or `devin-desktop`; it only looks them up, so it reads no version for those targets.

- On a terminal you pick from them. Those already set up in the project are preselected, or every
  installed assistant is preselected when none is set up. With only one installed, lola uses it
  without asking.
- Off a terminal lola uses the ones both installed and set up.

An assistant is set up in a project when it has `.claude/` or
`CLAUDE.md` (Claude Code), `.gemini/` or `GEMINI.md` (Gemini CLI), or `.opencode/`,
`opencode.json` or `opencode.jsonc` (OpenCode), `.cursor/` (Cursor), or Copilot's own files under `.github/` (`copilot-instructions.md`, `instructions/`, `prompts/`, `agents/` or `skills/`; `.github/` alone does not count), or `.devin/` or `.windsurf/` (Windsurf), or `.codex/` (Codex), or `SOUL.md` (OpenClaw, whose workspace setup writes it); at user scope, when `~/.claude/` or
`~/CLAUDE.md`, `~/.gemini/` or `~/GEMINI.md`, `$XDG_CONFIG_HOME/opencode/`, `~/.cursor/`, `~/.copilot/`, `~/.devin/`, `~/.config/devin/`, `~/.codeium/windsurf/`, `~/.codex/` or `~/.openclaw/` exists. A target
you name with `-t`, or that the manifest lists, is always rendered, installed or not, for
example in a container that only prepares files.

lola runs an installed assistant once, with `--version`, to learn which version you have, and
caches the answer in `$XDG_CACHE_HOME/lola/probes.json` until the binary changes. What lola writes
follows the version a scope declares, not this one (teammates on other versions get the same
files); `lola install` can record the installed version as that declaration
([Declaring assistant versions](#declaring-assistant-versions)), and otherwise lola warns
when your installed version is in a different era from the declared one, or none is declared.

What lands where for `claude-code`:

| Artifact      | Project scope                           | User scope                                |
|---------------|-----------------------------------------|-------------------------------------------|
| Skills        | `.claude/skills/<skill>/`               | `~/.claude/skills/<skill>/`               |
| Commands      | `.claude/commands/<command>.md`         | `~/.claude/commands/`                     |
| Agents        | `.claude/agents/<agent>.md`             | `~/.claude/agents/`                       |
| MCP servers   | `.mcp.json` → `mcpServers.<name>`       | `~/.claude.json` → `mcpServers.<name>`    |
| Rules         | `.claude/rules/lola/<module>/<rule>.md` | `~/.claude/rules/lola/<module>/<rule>.md` |
| Runtime hooks | `.claude/settings.local.json`           | `~/.claude/settings.json`                 |

For `gemini-cli` (user scope: the same paths under `~`):

| Artifact    | Project scope                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
|-------------|--------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Skills      | `.gemini/skills/<skill>/` (Gemini CLI loads skills from `.gemini/skills` from 0.26 and from `.agents/skills` from 0.28); `name` is added from the directory when missing; Gemini neither runs shell nor fills argument placeholders in skills, so lola warns when a skill has them                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| Commands    | `.gemini/commands/<command>.toml`: `description` and `prompt`, with `$ARGUMENTS` as `{{args}}`; Gemini has no single-argument placeholders, so `$ARGUMENTS[N]`, `$N` and the names listed in `arguments:` stay as written and the prompt starts with the whole argument string; Gemini has no escape, so a Claude-escaped `\$1` becomes `$1` (only a single backslash escapes; after `\\` the placeholder is still read as one); a `commands/<command>/` directory is copied alongside, and Gemini reads every `*.toml` file inside it as a namespaced command (`<command>:<file>`)                                                                    |
| Agents      | `.gemini/agents/<agent>.md`, keeping only `name`, `description`, `kind` (`local` or `remote`), `display_name`, `tools` (a list of Gemini tool names such as `read_file` or `mcp_<server>_<tool>`), `model` (`gemini-…`), `temperature`, `max_turns` and `timeout_mins` (positive integers). Gemini refuses to load an agent with any other key or value of another shape, so lola drops those instead. An agent whose `tools` uses other names, such as Claude's `Read` or `mcp__server__tool`, is skipped: Gemini gives an agent without `tools` every tool, so dropping the list would lift the restriction (`--force` installs it without the list) |
| MCP servers | `.gemini/settings.json` → `mcpServers.<name>`: `command`, `args`, `env`, `cwd`; `httpUrl` for http, `url` for sse                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| Rules       | `.gemini/lola/<module>/GEMINI.md` (the module's rules in name order), listed in `.gemini/settings.json` → `context.includeDirectories` (at user scope by absolute path, so every project's Gemini session can read that directory). Gemini loads these rules by default from 0.40 (0.27 to 0.39 read them only with `context.loadMemoryFromIncludeDirectories`, which lola does not set; lola warns when it finds an older Gemini installed). It loads them, and project MCP servers, only in a trusted folder, and project-scope ones only when `gemini` starts at the project root, not in a subdirectory                                                                                                                                                                                                                                           |

For `opencode` (user scope: the same paths under `$XDG_CONFIG_HOME/opencode/`, without
`.opencode/`):

| Artifact    | Project scope                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
|-------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Skills      | `.opencode/skills/<skill>/`; names are lowercase words joined by single hyphens, and a `name` in the frontmatter must equal the directory; OpenCode neither runs shell nor fills argument placeholders in skills, so lola warns when a skill has them                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Commands    | `.opencode/commands/<command>.md`, keeping only `description`, `agent`, `model` (`provider/model`) and `subtask`; Claude counts arguments from 0 and OpenCode from 1, so `$0`, `$ARGUMENTS[0]` and the first name listed in `arguments:` become `$1`, and so on (`$ARGUMENTS` stays); OpenCode has no escape, so a Claude-escaped `\$1` or `\$ARGUMENTS` is kept but OpenCode still fills it in; OpenCode runs ``!`…` `` anywhere in a command without Claude's permission checks and never runs a fenced block whose language is `!`; a `commands/<command>/` directory is not copied, as OpenCode would read its files as commands                                                                                                                                                                                                                                                                                                              |
| Agents      | `.opencode/agents/<agent>.md` with `mode: subagent` unless the agent sets a mode; `name` is dropped and `model` is kept only as `provider/model`. OpenCode cannot express a tool list and gives an agent without one every tool, so an agent with a non-empty `tools` is skipped (`--force` installs it without the list). OpenCode refuses to start on an invalid agent value, so lola drops a `color` other than `#rrggbb` (the 2.x era, which is the newest and is used when nothing is declared; with `target_versions` declaring `opencode` 1.x, the theme names `primary`, `secondary`, `accent`, `success`, `warning`, `error` and `info` are kept too), a `mode` other than `subagent`, `primary` or `all`, a non-numeric `temperature` or `top_p`, a `steps` or `maxSteps` that is not a positive integer, a non-boolean `hidden` or `disable`, a non-string `variant` and a non-map `options`. `permission` is passed through unchecked |
| MCP servers | `opencode.jsonc` if it exists, else `opencode.json` → `mcp.<name>`: `{"type": "local", "command": [...], "environment"}` or `{"type": "remote", "url", "headers"}`; `${VAR}` becomes `{env:VAR}`. OpenCode merges both files and `opencode.jsonc` wins, so a server of the same name in `opencode.json` is overridden by lola's                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| Rules       | `.opencode/lola/<module>/<rule>.md`, listed as `.opencode/lola/<module>/*.md` in the same file's `instructions` (at user scope by absolute path)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |

For `cursor` (user scope: the same paths under `~`):

| Artifact                | Project scope |
|-------------------------|---------------|
| Skills                  | `.cursor/skills/<skill>/`; `name` is added from the directory when missing and must equal it (lowercase words joined by hyphens); lola warns about shell and argument placeholders, which Cursor does not run in skills |
| Agents                  | `.cursor/agents/<agent>.md`, keeping `name`, `description`, `model`, `readonly` and `is_background`. Cursor gives a subagent every tool, so an agent with a non-empty `tools` is skipped (`--force` installs it without the list; restrict it with `readonly: true`) |
| MCP servers             | `.cursor/mcp.json` → `mcpServers.<name>`: `command`, `args`, `env`, or `url`, `headers`; `${VAR}` becomes `${env:VAR}`; `cwd` is dropped |
| Rules                   | `.cursor/rules/<module>/<rule>.mdc` with `alwaysApply: true`. At user scope: not written (`kind-unsupported`), as Cursor keeps user rules in its settings |
| Commands, runtime hooks | Not written: `kind-unsupported` (Cursor has moved commands to skills) |

For `copilot` (user scope: `.github/` becomes `~/.copilot/`, and MCP servers go to
`~/.copilot/mcp-config.json`; Copilot cloud agent takes MCP servers from repository settings on
GitHub.com, not from a file):

| Artifact      | Project scope |
|---------------|---------------|
| Skills        | `.github/skills/<skill>/`; `name` is added from the directory when missing; lola warns about shell and argument placeholders, which Copilot does not run in skills |
| Commands      | `.github/prompts/<command>.prompt.md` (VS Code prompt files), keeping `description`, `name`, `argument-hint`, `agent`, `model` and `tools`; Copilot neither runs ``!`…` `` nor fills `$ARGUMENTS` or `$N`, so lola warns. At user scope: not written (`kind-unsupported`), as VS Code keeps user prompt files in its profile |
| Agents        | `.github/agents/<agent>.agent.md`, as written (`tools` takes Claude's tool names); `mcp-servers` is dropped, as Copilot would start those servers without asking |
| MCP servers   | `.mcp.json` → `mcpServers.<name>`, in Claude Code's shape (`{"command", "args", "env"}` or `{"type": "http"/"sse", "url", "headers"}`; `cwd` is dropped), the file VS Code's Copilot and Copilot CLI read. With `claude-code` installed too, lola writes each server once and removes it only when neither target keeps it. At user scope: `~/.copilot/mcp-config.json`, which only Copilot CLI reads, in its shape (`{"type": "local", "command", "args", "env", "cwd", "tools": ["*"]}` or `{"type": "http"/"sse", "url", "headers", "tools": ["*"]}`) |
| Rules         | `.github/instructions/<module>-<rule>.instructions.md` with `applyTo: "**"` |
| Runtime hooks | Not written: `kind-unsupported` |

For `windsurf` (Devin Desktop, formerly Windsurf; user scope: skills and MCP servers under
`~/.config/devin/`, rules under `~/.devin/rules/`):

| Artifact              | Project scope |
|-----------------------|---------------|
| Skills                | `.devin/skills/<skill>/`; `name` is added from the directory when missing; lola warns about shell and argument placeholders, which Devin does not run in skills |
| Commands              | `.devin/workflows/<command>.md`, keeping `description`; workflows neither run ``!`…` `` nor fill `$ARGUMENTS`, so lola warns. At user scope: not written (`kind-unsupported`) |
| MCP servers           | `.devin/mcp_config.json` → `mcpServers.<name>`: `command`, `args`, `env`, or `url`, `transport`, `headers`; `${VAR}` becomes `${env:VAR}`; `cwd` is dropped |
| Rules                 | `.devin/rules/<module>-<rule>.md` with `trigger: always_on` (Devin reads only the top level of that directory) |
| Agents, runtime hooks | Not written: `kind-unsupported` |

For `codex` (OpenAI Codex; user scope: `.codex/` becomes `~/.codex/`, `.agents/skills` becomes `~/.agents/skills`):

| Artifact      | Project scope |
|---------------|---------------|
| Skills        | `.agents/skills/<skill>/`, the directory `agents` writes (so `agents` in the module's targets delivers them, `skill-via-agents`); without `agents`, codex's copy is the one the other targets that read `.agents/skills` leave their skills to; `hooks`, `mcpServers` and `mcp_servers` are dropped; lola warns about shell and argument placeholders, which Codex does not run in skills |
| Commands      | Not written (`kind-unsupported`): Codex reads prompts only from `~/.codex/prompts`. At user scope: custom prompts, `~/.codex/prompts/<command>.md`, keeping `description` and `argument-hint`, with Claude's 0-based `$N` renumbered to Codex's `$1`…`$9` (`codex/arguments-renumbered`) |
| Agents        | `.codex/agents/<agent>.toml`: `name` (from the file name), `description`, `developer_instructions` (the body), and `model_reasoning_effort` and `sandbox_mode` (`read-only`, `workspace-write` or `danger-full-access`) when set; `tools` is dropped, as Codex agents have no tool list. `model` is dropped too: Claude model names (`opus`, `sonnet`, `haiku`) are not Codex model ids, and passing them on would break the agent in Codex. An agent whose value TOML cannot hold is skipped (`codex/agent-value-unstorable`) |
| MCP servers   | `.codex/config.toml` → `[mcp_servers.<name>]`, edited in place (comments and other tables stay). Stdio: `command`, `args`, `env`, `cwd`; streamable HTTP: `url`, `http_headers`. Codex expands no `${VAR}`: an `env` value that is exactly `${VAR}` is forwarded by name (`env_vars`), a header that is exactly `${VAR}` or `Authorization: Bearer ${VAR}` becomes `env_http_headers` or `bearer_token_env_var`, and any other reference is written literally with a warning (`codex/env-reference-literal`). An SSE server is skipped (`codex/sse-unsupported`) |
| Rules, runtime hooks | Not written: `kind-unsupported` (Codex reads `AGENTS.md`, which lola never edits) |

For `openclaw` (OpenClaw), the project is an OpenClaw workspace. Install into a named agent's
workspace with `-C`, as the Python lola's `--workspace` did: `lola install <module> -C
~/.openclaw/workspace-<agent> -t openclaw`. At user scope (`--user`) lola writes to the default
workspace, `~/.openclaw/workspace`. lola does not follow `OPENCLAW_WORKSPACE_DIR`,
`OPENCLAW_STATE_DIR`, `OPENCLAW_PROFILE` or `agents.defaults.workspace` in `openclaw.json`: pass the
workspace with `-C` instead.

| Artifact                                            | Project scope (the workspace) |
|-----------------------------------------------------|-------------------------------|
| Skills                                              | `skills/<skill>/`, OpenClaw's first skill directory, as written: OpenClaw needs a `description` (a skill without one is skipped) and takes any name; `hooks` and `mcpServers` are dropped. At user scope: `~/.openclaw/workspace/skills/<skill>/` |
| Commands, agents, MCP servers, rules, runtime hooks | Not written: `kind-unsupported`. A skill's name is its slash command; agents and MCP servers live in `openclaw.json`, which lola does not edit; instructions are `AGENTS.md`, which lola never edits |

For `agents` (user scope: the same paths under `~`):

| Artifact                                            | Project scope                                                                                                                                                                                                                                                                                                                                                                                       |
|-----------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| Skills                                              | `.agents/skills/<skill>/`; agentskills.io rules: a name of lowercase words joined by single hyphens, at most 64 characters and equal to the directory (added from the directory when missing), and a description of at most 1024 characters (a skill without one is never written); `hooks`, `mcpServers` and `mcp_servers` are dropped; no shell or argument placeholders in skills, so lola warns |
| Commands, agents, MCP servers, rules, runtime hooks | Not written: `kind-unsupported` (`.agents` holds skills only)                                                                                                                                                                                                                                                                                                                                       |

When a module targets `agents`, `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex` and `openclaw` leave the skills `agents` writes to it
(`skill-via-agents`), so each tool loads a skill once. Without `agents`, `codex` writes `.agents/skills` and the others leave its skills to it the same way. Cursor and Copilot also read `.claude/skills` (Cursor `.claude/agents` too), so with `claude-code` installed beside them they may list a skill or agent twice; lola writes each target's own copy and reports nothing about it.

### Declaring assistant versions

Assistants read different files in different versions, so lola renders for the version you
declare, never the one installed: teammates on different versions get the same files. Declare it
under `target_versions`, a mapping of target id to version, in `.lola/project.yml` (project
scope) or `$XDG_CONFIG_HOME/lola/config.yaml` (user scope):

```yaml
target_versions:
  opencode: "2.0"
```

- A value is one version (`2.1`, `1.19.5`, a leading `v` allowed), not a range. lola keeps it as written, so
  `2.10` stays `2.10`.
- lola uses the era of the target's spec that starts at or below the version: the last one whose
  `since` is not above it. `opencode` has eras `1.0` and `2.0`; `1.x` accepts theme color names
  for an agent's `color`, `2.x` only hex colors.
- A target with nothing declared renders for its newest era, unless `lola install` records a
  version for it (below).
- A version below the first era renders the first era and warns (`version/before-first-era`).
- A target id lola does not know, or a value that is not a version, is an error naming the file
  and key. The hint lists the valid targets for an unknown id. `lola tidy` stops on the same
  error, and on a `.lola/project.yml` or `config.yaml` it cannot read, rather than tidy for the
  newest era and take files of the declared one for strays. `lola check` at user scope renders
  the newest era when `config.yaml` cannot be read, as it does at project scope when
  `.lola/project.yml` cannot be.
- lola probes the installed version (`probe/*`) and warns when its era differs from the declared
  one (`version/era-mismatch`) or when nothing is declared for an assistant not on the newest era
  (`version/undeclared`).
  - The probe never changes what lola writes.
  - These two warnings are raised only for the user scope and for the project lola runs in (the
    nearest parent with `.lola/`, else the working directory); this machine's assistant says
    nothing of the one that reads a project in another directory.
  - The install that records a version you chose raises no `version/era-mismatch` (it warns of
    the choice once, `version/chosen-era`), and a run that writes no files raises none.
- `lock.json` records the era each module's files were written for. After you change a declared
  version, `lola sync` rewrites the modules written for another era into the new era's paths,
  removes the old files and says so:
  - `<module>: rewrote opencode files from >=2.0 to >=1.0
    <2.0` (`would rewrite` under `-n`), ending `— no file changes` when the module's files are
    the same byte for byte for both (JSON `rewrites` still lists it).
  - A value the new version drops that another keeps is printed in full, as install prints it
    (below), its first hint the edit that keeps it: `keep it by writing for opencode >=1.0
    <2.0: set target_versions.opencode to "1.0" in .lola/project.yml, then: lola sync --project`.
  - The hint carries no `--trust`: that sync shows the edit before it applies it, asking on a
    terminal and, off one, refusing with the diff and its own `--trust=entries` run.
  - `lola check` prints the same for a module the scope installs; for any other, which a sync
    would not touch, the hint is the install for that version (`lola install ./mod --project
    -t opencode@1.0`).
  - A sync with nothing to write counts such values once per module instead (`mod: 1 value
    dropped — lola check --project mod`), and so does an install of a module already up to date,
    which says `✓ mod already up to date (opencode)`; `-v` prints them in full.

#### Picking a version at install

Only an assistant whose spec has more than one era (`opencode` today) is asked about, and only
in a scope that declares no version for it. A version already declared is never asked about again
(but for the review's "Change versions"). Once modules are installed in a scope, they hold its
version: no question asks it and "Change versions" is not offered for it, and an install for
another version is refused (below). To change it, edit `target_versions` and run `lola sync`, or
give `-t <id>@<version>` with `--force`. In a project, `target_versions` is trusted with the top-level
`targets`: lola trusts the versions it records, and the next `lola sync` shows a hand edit on rows
of its own, one per assistant, `~ target_versions opencode "1.0" → "2.0"` (`+`/`-` for one added
or removed), trusted as `entries: target_versions`; `targets` is untouched by a version edit.
`lola install` settles it before it writes:

- `-t <id>@<version>` names it: `lola install ./kit -t opencode@1.19`, or for a project in another
  directory `lola install ./kit -C /srv/app -t opencode@1.19`. It must be a version for a target
  lola knows, no older than its first era:
  - `-t opencode@next`, `-t opencode@0.5`, `-t opencode@` and two versions for one target are
    refused with your command for each version as hints (and, for `opencode@`, without one).
  - A second version after a comma (`-t opencode@2.0,1.0`) reads as an assistant and is refused
    with `one version per assistant: lola install ./kit -t opencode@2.0`.
  - A value with no id (`-t @1.0`, `-t @`) is refused with your command for each target it may
    mean, without another version given for it.
  - One version given twice, written two ways (`-t opencode@1.0 -t opencode@1.0.0`), is one.
  - A version above the newest era's major is taken, saying `opencode 99 is newer than any
    opencode lola knows; files are written for opencode >=2.0`.
  - A target with one era (`-t claude-code@1.0`) takes any version and records nothing:
    `claude-code's files are the same for every version lola knows; nothing recorded`.
- With `-n`, a `-C` directory that does not exist yet is refused as the run it previews would be
  (below), with the same hints, `-n` kept; otherwise lola says `would create <dir>` and plans for
  it as an empty directory. A dry run that would change something ends with the run that applies
  it, as `lola sync -n` does: `→ to apply: lola install ./kit --project -t opencode@2.0` (`-y`
  added for a directory it would create); under `--json` it is `equivalent_commands`.
- On a terminal, lola asks "Write `<id>` files for which version?" with one answer per era, newest
  first, each saying what it changes: `>=2.0 — agent colors must be hex (#rrggbb)`,
  `>=1.0 <2.0 — agent colors may also be theme names such as accent`.
  - In the user scope and the project lola runs in, the era of the installed assistant is
    preselected (`installed here: 2.2.5`, `installed: 2.2.5` at user scope).
  - For another directory nothing is preselected: `installed on this machine: 2.2.5 — not
    assumed for /srv/app; pick the version used there`; with the assistant not installed,
    nothing is either: `opencode is not installed here; pick the version you will use`.
  - The review's "Change versions" asks these questions again, unnumbered; Esc there returns to
    the review with the answers you had.
  - In accessible mode (`LOLA_ACCESSIBLE=1`) the number prompt says what Enter takes (`Type a
    number (Enter = 1, matches installed 2.2.5)`) and the answer, typed or taken by Enter, is
    echoed (`→ >=2.0`).
- Off a terminal, and under `-y` or `--force` (which count as not asking), the user scope and the
  project lola runs in record the installed version; with the assistant not installed, nothing is
  recorded, lola writes for the newest era and says so:
  `opencode is not installed here, so lola wrote for opencode >=2.0 and recorded nothing`,
  with your command for each version as hints: `to choose, for opencode >=1.0 <2.0: lola
  install ./kit --project -t opencode@1.0`.
- A project in another directory (`-C`, or "Other directory..." in the scope question) is not
  guessed for. Off a terminal the install stops and writes nothing. A `-C` directory it had just
  created is removed again, and it says
  `removed <dir> (lola created it; nothing was installed there)`. The error is
  `which opencode version will read /srv/app? lola assumes the installed opencode only for the project you run it in, and /srv/app declares none`,
  with one hint per version, your command with every assistant it installs for:
  `for opencode >=2.0: lola install ./kit -C /srv/app -t opencode@2.0`,
  `for opencode >=1.0 <2.0: lola install ./kit -C /srv/app -t opencode@1.0`.
  - A `-C` directory that does not exist yet is refused before it is created, each hint the run
    that creates it: `create it, for opencode >=2.0: lola install ./kit -C /srv/app -t opencode@2.0
    -y`.
  - A `-C` directory that does not exist with no `-t` (and no assistant the manifest fixes) is
    refused before it is created too, since no assistant is set up there, each hint the run that
    creates it for one: `create it, for opencode >=2.0: … -t opencode@2.0 -y`, `create it,
    for agents: … -t agents -y`.
  - Every hint that names an assistant for such a directory names its version, one hint per
    version, so none leads to this refusal.
  - An Other directory you created and then left (Esc, another pick) is removed when the install
    applies elsewhere.
  - The equivalent command of an install that created its directory ends with `-y`; the hints
    printed after a run that created its `-C` directory leave out the `-y` that created it.
- A frontmatter value the version written for drops and another version keeps is printed in full,
  never counted in the module's notices:
  `⚠ kit: opencode agent reviewer: color "accent" dropped — opencode >=2.0: agent colors must be hex (#rrggbb)`,
  hinting first `keep it by writing for opencode >=1.0 <2.0:` and your command with
  `-t opencode@1.0` (`choose "Change versions"` in the review), then the module's own fix.
  - Every such hint runs at the scope the finding is for (`--user`, `--project`, or `-C` as you
    typed it).
  - When the install warns that the version you chose is not the one the installed assistant
    reads (`version/chosen-era`, below), or that the assistant is not installed (above), the
    finding has no keep-it hint: the warning's or the notice's gives that run.
  - In a run of more than one scope (`--scope both`), each module finding names its scope:
    `⚠ kit (project): …`, `⚠ kit (user): …`.

The answer is saved in `target_versions` of `.lola/project.yml` (`config.yaml` at user scope) and
reported as `recorded <id> <version> in <file> (target_versions): files are written for <id> <era>`.
In the user scope and the project lola runs in it adds `(the installed version)` after the version
when it is, and `(matches the installed <version>)` at the end when the version is another of the
installed assistant's era (never for one newer than any lola knows). A version of another era there gets one warning (`version/chosen-era`):
`this machine's opencode 2.2.5 reads files written for >=2.0; these are written for >=1.0
<2.0 (agent colors may also be theme names such as accent)`, hinting your command that
records the installed version: `to write for what this machine's opencode 2.2.5 reads (2.0 or
later): lola install ./kit --project -t opencode@2.2.5`. Replacing a declared version says `changed <id> <old> → <new> in <file>
...`; `-n` says `would record ...` or `would change ...` instead. The value is the installed
version when you pick the installed assistant's era in the user scope or the project lola runs in,
otherwise the `since` of the era you pick. A version the file already declares is not written again.

The review says, for each destination and assistant with eras, which version its files are written
for and why:

- `→ opencode >=2.0 (installed 2.2.5; will be recorded in .lola/project.yml)`.
- `→ opencode >=2.0 (from .lola/project.yml)` when declared.
- `→ opencode >=2.0 (nothing recorded; opencode is not installed here)`.
- `(was 2.0 in .lola/project.yml; installed 2.2.5)` when the version replaces the declared one.

Each installed module counts the files rewritten for it. Files that come out the same byte for
byte count as unchanged: `kit: 1 rewritten for opencode >=1.0 <2.0, 1 unchanged`. The modules installed in a scope are always written for one
version of each assistant. The review says when they hold it: `→ opencode >=2.0 (from
.lola/project.yml; this scope's modules are written for it)`. An install that writes for another
version than the modules already there (other than those it installs again) is refused, under
`-n` too, nothing written: `this install writes opencode files for >=1.0 <2.0, but notes in this
project is written for >=2.0; lola keeps one opencode version in a scope`, hinting your command for
their version (`install for >=2.0, the version notes is written for: lola install ./kit --project
-t opencode@2.0`) and the same run with `--force`. Under `--force` the install rewrites them, in the
same run and at the versions they have, listed after it: `notes: rewrote opencode files from >=2.0
to >=1.0 <2.0` (`would rewrite` under `-n`). When the version it writes for comes from a hand edit
of `target_versions` you have not trusted, it says so: `→ .lola/project.yml's target_versions
changed since you last trusted it; lola sync --project shows the change` (`are not trusted yet;
lola sync --project shows them` when this machine never trusted the file, as in a fresh clone); if
that edit would also rewrite other modules, the install refuses even under `--force`, nothing
written: `rewriting notes for the version this install writes for needs your trust first`, hinting
`lola sync --project`, which shows the edit and asks. It offers "Change versions" whenever the
install has such an assistant that the scope's modules do not hold, a declared or `-t` version
too: the version you pick then is recorded. Each version's answer also names what of the modules installed it drops that another
version keeps: `>=2.0 — agent colors must be hex (#rrggbb); drops reviewer's color
"accent"` (two by name, then `and N more`). An interactive install with nothing to do prints the
same line, with your command for each other version as hints: `hint: to write for opencode >=1.0
<2.0: lola install ./kit --project -t opencode@1.0`.

## Choosing what to install

How lola decides the scope, assistants and components for an install is in [Choosing what to install](guides/choosing-what-to-install.md).

## Findings

When a target cannot express part of a module, lola tells you instead of failing the whole
module. Each **finding** has a severity:

- **info**: a lossless adaptation, or a choice you made. Shown by `lola check` and in `--json`
  output, and by `install`, `sync` and `update` (under `-v` for a detail finding) when it
  carries a hint.
- **warn**: something is dropped or changed, but the artifact works; it is installed.
- **skip**: that artifact is left out for that target, because the assistant could not use it
  (for example an agent without a `description`); everything else is installed.

`--force` also renders skipped artifacts that can be rendered (it never invents a place for
something the assistant has no place for). `--strict` turns every remaining warn or skip into an
error before anything is written; use it in CI. One warn is exempt: a version you choose that
differs from the installed one is warned of, not refused (`version/chosen-era`). A `--force` render is not remembered: a later
`lola sync` or `lola update` without `--force` skips (and removes) those artifacts again.

Each finding has a stable code, shown by `--plain` and `--json`. A forceable skip is one that
`--force` can render; a skip that `--force` rendered is reported as a warn.

A finding you can act on carries a hint (`hint:` under it, `hint` in `--json`). The hint names
the change to make to the module: usually an entry in the component's `.targets.yaml`
[attribute file](reference/templates.md#attribute-files), such as `gemini-cli: {hooks: null}`, or a template
branch on `target` in its `.md.liquid` file. Or the hint is a command. A forceable skip's hint
ends with your run plus `--force`, for example `or render it anyway: lola install ./kit --force`.
After `lola install`'s questions it is the one equivalent command the review lists plus `--force`
(none when the review lists several).

A hint that tells the module's author what to change in its files is printed by `lola check`
and kept in `--json`; `install`, `sync`, `update` and `lola profile` print only the rest (the
`render it anyway:` run), since you may not be able to edit the module.

A safety finding whose fix belongs to the module's author names first the `lola check` that
prints that fix, for example `the module's own fix: lola check --project kit -t gemini-cli; or
render it anyway: lola install kit --force`, whenever a `lola check` can name the module
version installed.

Each finding and notice has a **class**, `class` in `--json`. **safety** is what you need to
know about your own machine and data: runtime hooks skipped or awaiting consent, native
executables, unowned or hand-edited files, refusals, what a run did to your picks, and what an
agent may do without asking (`claude-code/allowed-tools`, `claude-code/permission-mode`,
`agent-tools-unenforceable`). **detail** is what an assistant loses or adapts from a module, and
the components your picks mention but leave out ([Mentions](guides/choosing-what-to-install.md#mentions)).
Anything lola does not class is safety. `install`, `sync`, `update` and `lola profile` print
safety in full and detail as one line per module ([Output contract](#output-contract)).
Some findings have no hint, because there is nothing to do:
- `kind-unsupported`, `mcp-cwd-dropped` and `command-sidecar-dropped`: no change gives the
  assistant a place for the item;
- lossless adaptations (`gemini-cli/arguments`, `opencode/env-reference`, `cursor/env-reference`, `windsurf/env-reference`, an info
  `frontmatter-key-dropped`);
- the review notices `claude-code/allowed-tools` and `claude-code/permission-mode`;
- the `probe/*` notes;
- `module-warning`, `module-note` and template errors, whose text already says what to change.

`lola check` reports each [template](reference/templates.md#templates) error as a `skip` finding of its component for
each assistant, with the error's code: `template-too-large`, `template-invalid-utf8`,
`template-tag-unavailable`, `template-range-unavailable`, `template-too-many-assigns`,
`template-too-deep`, `template-include-name`, `template-include-missing`,
`template-include-cycle`, `template-include-too-deep`, `template-include-limit`,
`template-undeclared-var`, `template-syntax`, `template-undefined-variable`,
`template-undefined-filter`, `template-value-too-large`, `template-value-type`,
`template-output-too-large`, `template-panic`, `template-frontmatter`,
`template-frontmatter-fence`, `template-frontmatter-value`, `template-name-mismatch` and
`template-rendered-check`. Install, sync, update and profile
switches refuse on the first one instead. `template-timeout` and `template-run-budget` refuse
the run, `lola check` included: they are never skip findings.

| Code                                                         | Severity      | Forceable                                                 | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
|--------------------------------------------------------------|---------------|-----------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `kind-unsupported`                                           | skip          | no                                                        | The target has no place for this kind of artifact (in this build, `gemini-cli` and `opencode` for a module's runtime hooks, and `agents` for commands, agents, MCP servers, rules and runtime hooks; `cursor`, `copilot`, `windsurf` and `codex` for runtime hooks; `cursor` for commands; `windsurf` for agents; `codex` for rules); a kind a target places at one scope only, at the other (`cursor` rules, `copilot` prompt files and `windsurf` workflows at user scope; `codex` prompts at project scope), with `at user scope` in the text.                                                                                                                                                                                                                                                                                                                                                                   |
| `name-rejected`                                              | skip          | yes                                                       | The target rejects the artifact's name (for `opencode`, also a skill whose `name` differs from its directory).                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `description-too-long`                                       | skip          | yes                                                       | The skill's description is over the character limit of the agentskills.io rules (1024).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `required-key-missing`                                       | skip          | yes                                                       | A frontmatter key the target needs is absent, empty, or was dropped for having the wrong type.                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `agent-tools-unenforceable`                                  | skip          | yes                                                       | The agent restricts its tools in a way the target cannot enforce (`gemini-cli`: names that are not Gemini's; `opencode` and `cursor`: any non-blank `tools` value, list or string; Cursor subagents have no tool list). The assistant would give the agent every tool, so it is left out unless `--force`, which installs it without the list.                                                                                                                                                                                                                                                                           |
| `frontmatter-invalid`                                        | skip          | no                                                        | The frontmatter parses but lola cannot re-encode it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `frontmatter-key-dropped`                                    | warn or info  | no                                                        | The target does not support a frontmatter key, so it is left out.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `frontmatter-value-dropped`                                  | warn          | no                                                        | A frontmatter key has a value of the wrong type or form for the target (for example an OpenCode agent `color: red`, or a Gemini agent `max_turns: 1.5`), so it is left out. When another version of the assistant keeps the value, the finding names the value and the version written for, and its first hint keeps it: `lola install`'s command with `-t <id>@<version>` (`choose "Change versions"` in its review); `lola sync`'s and `lola check`'s, the edit of `target_versions` and the sync that applies it.                                                    |
| `frontmatter/yaml-ambiguous`                                 | warn          | no                                                        | An unquoted frontmatter value that YAML parsers read differently; quote it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `<id>/metadata-not-string`                                   | warn          | no                                                        | A skill's `metadata` is not a map of string keys to string values.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `vars-override`                                              | skip          | no                                                        | `lola check`: the scope's entry for the module checked sets a var the module does not declare, or one of another type; the module is checked with its defaults.                                                                                                                                                                                                                                                                                                                                                                                                         |
| `vars-defaults`                                              | info          | no                                                        | `lola check` could not read the scope's manifest or a profile, so every module is checked with its default vars.                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `picks-keyed-by-path`                                        | warn          | no                                                        | `lola check`: git could not read the project's clone, so its picks in `selections.yaml` are read under its path, not its repository; the hint is the `git config --global --add safe.directory` that trusts a repository git refuses as someone else's.                                                                                                                                                                                                                                                                                                                 |
| `attrs-undefined`                                            | warn          | no                                                        | `lola check`: a template or partial reads a literal `attrs` path that no attribute file of the module defines for any assistant, so it always reads as nil; usually a typo.                                                                                                                                                                                                                                                                                                                                                                                             |
| `module-warning`                                             | warn          | no                                                        | The module itself has a problem, such as a skipped rule entry or skill, an ignored manifest, or a plugin key lola does not install.                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `module-note`                                                | info          | no                                                        | Something about the module that is no problem: a module-root `AGENTS.md` or `INSTRUCTIONS.md`, which lola does not install (move it to `rules/` to deliver it). `--strict` does not fail on it.                                                                                                                                                                                                                                                                                                                                                                         |
| `module/native-executable`                                   | warn          | no                                                        | The module installs a native executable (ELF, Mach-O or PE) in a skill or command directory. The text names up to three, with their format and architecture, and counts the rest; the hint is `lola info <module>`, which lists each with the libraries it loads and its sha256. Module-level (no target), with no consent question; `--strict` fails it.                                                                                                                                                                                                               |
| `mcp-cwd-dropped`                                            | warn          | no                                                        | The target has no working-directory setting for an MCP server, so `cwd` is dropped.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `command-sidecar-dropped`                                    | warn          | no                                                        | `opencode` would read a command's `commands/<command>/` files as commands, so the directory is not copied.                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| `gemini-cli/shell-injection`                                 | skip          | yes                                                       | A command runs shell with Claude's ``!`…` `` (at a line start or after whitespace) or a fenced block whose language is `!`, which Gemini CLI would send to the model as text; Gemini's own syntax is `!{…}`.                                                                                                                                                                                                                                                                                                                                                            |
| `gemini-cli/arguments`                                       | info          | no                                                        | `$ARGUMENTS` becomes Gemini's `{{args}}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `gemini-cli/positional-arguments`                            | warn          | no                                                        | Gemini CLI has no positional or named arguments: `$ARGUMENTS[N]`, `$N` and names declared in `arguments:` stay as written and the prompt starts with the whole argument string.                                                                                                                                                                                                                                                                                                                                                                                         |
| `opencode/arguments-renumbered`                              | warn          | no                                                        | Claude's 0-based `$N`, `$ARGUMENTS[N]` and declared names became OpenCode's 1-based `$1`, `$2`, …; check the command with a few arguments, as OpenCode may split them differently.                                                                                                                                                                                                                                                                                                                                                                                      |
| `opencode/shell-unchecked`                                   | warn          | no                                                        | A command has ``!`…` ``, which OpenCode runs wherever it appears, without Claude's permission checks (`allowed-tools` is dropped); its hint wraps the shell in a template branch that keeps it from OpenCode.                                                                                                                                                                                                                                                                                                                                                           |
| `opencode/shell-fence`                                       | skip          | yes                                                       | A command runs shell in a fenced block whose language is `!`, which OpenCode does not run and would send to the model as text; use inline ``!`…` ``.                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `skill-via-agents`                                           | info (detail) | no                                                        | `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex` or `openclaw` did not write its own copy of a skill, because the `agents` target, or `codex` when `agents` is not a target, writes it to `.agents/skills`, which they read. Shown with `-v` and always by `lola check`.                                                                                                                                                                                                                                                                                                                                                                               |
| `skill-shell-dropped`                                        | warn          | no                                                        | A skill runs shell with ``!`…` `` or a fenced block whose language is `!`; `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex` and `agents` do not run shell in skills, so it reaches the model as text.                                                                                                                                                                                                                                                                                                                                                                                           |
| `skill-arguments-dropped`                                    | warn          | no                                                        | A skill uses `$ARGUMENTS`, `$ARGUMENTS[N]` or `$N`; `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex` and `agents` do not fill argument placeholders in skills, so they reach the model as written.                                                                                                                                                                                                                                                                                                                                                                                              |
| `command-shell-dropped`                                      | warn          | no                                                        | A command runs shell with ``!`…` `` or a fenced block whose language is `!`; `copilot` and `windsurf` do not run shell in commands, so it reaches the model as text.                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `command-arguments-dropped`                                  | warn          | no                                                        | A command uses `$ARGUMENTS`, `$ARGUMENTS[N]` or `$N`; `copilot` and `windsurf` do not fill argument placeholders in commands, so they reach the model as written.                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `cursor/env-reference`, `windsurf/env-reference`             | info          | no                                                        | `${VAR}` in an MCP server becomes `${env:VAR}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `cursor/env-default-dropped`, `windsurf/env-default-dropped` | warn          | no                                                        | Cursor and Devin have no defaults for environment references: `${VAR:-default}` becomes `${env:VAR}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `codex/env-reference-literal`                                | warn          | no                                                        | An MCP server value holds `${VAR}` that Codex cannot read from its environment (only a whole `env` value, or a whole header or Bearer token, is forwarded by name), so it is written as is.                                                                                                                                                                                                                                                                                                                                                                                                              |
| `codex/sse-unsupported`                                      | skip          | no                                                        | Codex runs stdio and streamable HTTP MCP servers only; an SSE server is not written.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `codex/agent-value-unstorable`                               | skip          | no                                                        | An agent holds a value TOML cannot store (a null, or a number that is not a 64-bit integer or a float); the agent is not written.                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `opencode/escaped-arguments`                                 | warn          | no                                                        | A command has a Claude-escaped `\$N` or `\$ARGUMENTS`; OpenCode has no escape and still replaces it with arguments, so reword the text.                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `opencode/env-reference`                                     | info          | no                                                        | `${VAR}` in an MCP server becomes OpenCode's `{env:VAR}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `opencode/env-default-dropped`                               | warn          | no                                                        | OpenCode has no defaults for environment references: `${VAR:-default}` becomes `{env:VAR}`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `claude-code/runtime-hooks-declined`                         | warn          | no                                                        | You did not consent to the module's runtime hooks, so they (or the skill, command or agent whose frontmatter has hooks, or the agent with inline MCP servers) are not installed and any installed earlier are removed; its hint is your run with `--trust=` the kinds you gave and `runtime-hooks` (without `-n`: a dry run's hint is the run that installs them), or answer the prompt on a terminal. For a target's settings hooks the report prints that hint under the declined hooks instead of the warning.                                                       |
| `claude-code/allowed-tools`                                  | warn          | no                                                        | A skill, command or agent pre-approves tools with `allowed-tools`; Claude Code runs them without asking. Installed as written.                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `claude-code/permission-mode`                                | warn          | no                                                        | An agent sets the permission mode Claude Code runs it in with `permissionMode`; the finding names the mode. Claude Code v2.1.267+ ignores `bypassPermissions` in a subagent's frontmatter. Installed as written.                                                                                                                                                                                                                                                                                                                                                        |
| `claude-code/runtime-hook-path-unsafe`                       | skip          | yes, unless a path holds a quote, `$`, a backquote or `\` | A shell-form hook needs the paths of the module copy and of the plugin data to hold only letters, digits and `/ . _ + -`, or an exec-form command contains `=` or starts with `-`.                                                                                                                                                                                                                                                                                                                                                                                      |
| `claude-code/runtime-hook-shell-unsupported`                 | skip          | yes                                                       | A shell-form hook runs in PowerShell, which cannot take the `export` lola adds; give it `args`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `claude-code/settings-local-not-ignored`                     | skip          | yes                                                       | Git could commit `.claude/settings.local.json` (tracked, not ignored, or git missing or failing); add it to `.gitignore`.                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `claude-code/runtime-hook-event-invalid`                     | skip          | no                                                        | A hooks event name is not an identifier, so it is no event Claude Code fires.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `claude-code/runtime-hook-drift`                             | info          | no                                                        | A hook group lola installed was edited or removed. On install, sync and update lola leaves it out until `--force` writes it again, and prints the finding with the hint `restore it:` and your run with `--force`; for `lola profile` (whose own `--force` run would find the profile as asked and change nothing) and for `lola update` and `lola sync --update` (whose own `--force` run would also upgrade) the hint is `lola sync <modules> --force`, naming the drifted modules; on uninstall lola leaves your edited group alone. `--strict` does not fail on it. |
| `target/user-spec`                                           | info          | no                                                        | The assistant's spec is yours, in `$XDG_CONFIG_HOME/lola/targets`, in place of lola's built-in; the text names the file ([Target specs](guides/target-specs.md)).                                                                                                                                                                                                                                                                                                                                                                                                       |
| `probe/not-found`                                            | info          | no                                                        | No probe found the assistant: the text is `<binary> is not on PATH` or `<path> does not exist`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `probe/unknown-version`                                      | info          | no                                                        | The assistant's version could not be read: its binary failed or printed no version, or its version file is not a regular file of at most 1 MiB holding one.                                                                                                                                                                                                                                                                                                                                                                                                             |
| `probe/cache`                                                | info          | no                                                        | The version was read but could not be cached.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `version/installed-before-first-era`                         | warn          | no                                                        | The installed assistant is older than the first era lola knows for it, so lola writes for that era anyway (`gemini-cli` before 0.28 does not load skills from `.agents/skills`, and before 0.40 does not load rules from included directories by default). It never refuses or asks. Hint: upgrade the assistant. `--strict` does not fail on it: it describes your assistant, not the module.                                                                                                                                                                                                                                                                                                                                      |
| `version/undeclared`                                         | warn          | no                                                        | The installed assistant is of another era than the newest one lola writes for, and the scope declares no version for it. Hint: the `target_versions` line to add ([Declaring assistant versions](#declaring-assistant-versions)).                                                                                                                                                                                                                                                                                                                                       |
| `version/era-mismatch`                                       | warn          | no                                                        | The scope declares a version, but the installed assistant is of another era; lola writes for the declared one. Raised only by a run that writes files there, and not in the install that records the version. Hint: set `target_versions` to the installed version, then `lola sync` (it shows a change to `project.yml`'s `target_versions`, which is trusted content, before applying it; `lola sync --user` for `config.yaml`); or install a release of the declared era. `--strict` fails it.                                                                       |
| `version/chosen-era`                                         | warn          | no                                                        | The install records a version of another era than the installed assistant's, in the user scope or the project lola runs in. Hint: your command that records the installed version. `--strict` does not fail on it: the choice is yours.                                                                                                                                                                                                                                                                                                                                 |
| `version/before-first-era`                                   | warn          | no                                                        | The declared version is older than any era lola knows, so lola writes for the oldest one. Hint: upgrade the assistant, then set `target_versions` to match.                                                                                                                                                                                                                                                                                                                                                                                                             |

lola only reports what its own rendering loses. For general advice on writing skills, commands
and agents, use a dedicated linter such as [skillsaw](https://github.com/stbenjam/skillsaw).

### Reading a run's report

`install`, `sync`, `update`, `uninstall` and the `lola profile` actions that apply end with a
report. Its sections come in this order, each under a header and left out when empty:

1. **Runtime hooks — new**, **Warnings** and **Skipped**: runtime hooks and safety findings you
   have not been shown for that module before, in full. What a module is (its pre-approved tools,
   permission modes, load warnings, native executables and skipped artifacts) is shown once until it
   changes; what a run finds, and what concerns your assistant (`version/*`), on every run. After the install review's Apply
   (or its summary printed under `-y` or `--force`), those the review showed are one fold instead,
   first in the report: `▸ 2 warnings, 2 runtime hooks shown in the review above`.
2. **Hooks and scripts** and **MCP servers**: the install hooks and scripts that ran or would run,
   and the servers a module declares, except those the trust diff above the report already listed.
3. **Notices**: notices, and the detail findings counted per module with the `lola check` that
   lists them.
4. **Unchanged since last run**: what you were shown before, in one fold.
5. **Files**: what the run writes, a fold per module.
6. **Removed** (**To remove** in a dry run or before a question): the files the run deletes,
   among them the hooks and components lola installed under a consent the run declined
   (`✗ kit: claude-code (runtime hooks declined)`): a module's new version needs your consent
   again, and without it lola removes what it installed. A dry run asks nothing, so it lists
   them as `(unless you consent to its runtime hooks)`: the real run on a terminal asks first.
7. The outcome (`✓ installed kit`, `✓ already in sync`).

A dry run of `lola install`, `lola sync` or `lola update` that would change nothing prints only
its outcome: `→ already in sync` (`→ already up to date` for `lola update` that checked every source, `✓ up to date with your cache (fetched …)` for one that served modules from it), or for an install `→ kit already up to date (claude-code)`, as
the real run words it. A runtime hook waiting for your consent that you have not seen declined
before, a warning or skip you have not seen, or a warning notice (a module from outside the project, other modules out of sync) is
something to show: that dry run prints its full report. So, under `-v`, is any finding, notice or
runtime hook, which `-v` prints in full.

**New** means lola has not shown it for that module before. lola remembers in `lock.json` what a
module is rather than what a run did: a component's pre-approved tools and permission mode, a load
warning, a native executable, a skipped artifact or one `--force` rendered anyway, runtime hooks
you declined or installed. The next run counts those, and the runtime hooks you consented to
earlier, under "Unchanged since last run", with the `lola check` or `lola info` that lists them.
Change a module's tool list, or a hook, and it is new again; a hook you declined or granted stays
seen when only the rest of its module changes, though lola asks for your consent again. Every
other warning or skip is new every run; an info finding (such as `probe/unknown-version`) is
neither new nor seen. The record is written on every
run that is not a dry run, whatever its output mode.

Lines marked `▸` are folded. In the viewer, `tab` and `shift+tab` move a highlight between them
and `space` opens or closes the highlighted one; Esc clears the highlight. Printed output, and a
pipe, keeps them closed and ends with `→ ▸ lines are folded; -v prints them in full`. `-v`
prints everything open, and so does a question, such as `Uninstall kit? [y/N]`, that prints its
text above the prompt rather than in the viewer. `--plain` and `--json` are always complete; `--json` marks a finding `"new": true|false`, and
`--plain` has a `seen` column ([Output contract](reference/output-contract.md)).

### Native executables

`lola install`, `sync`, `update` and `lola check` warn with `module/native-executable` when a
module installs a compiled program: an ELF (Linux), Mach-O (macOS, thin or fat) or PE (Windows)
file. It can run outside your assistant's sandbox, so lola says so before you trust the module. The
finding is one per module, and `--force` and the consent questions do not touch it; `--strict`
fails it. `lola info <module>` lists each executable with the libraries it loads and its sha256.

- **What is scanned** is what the targets copy: for each skill its whole directory (minus
  excluded files and `SKILL.md`) and for each command its `commands/<command>/` directory. The
  rest of the source repository is not scanned, nor are agents, rules or MCP servers. A module
  whose root is itself a skill (a `SKILL.md` at the root) installs the whole module directory,
  so a binary under its `tests/` is installed and warned about.
- **How it is found**: by the file's header, confirmed by Go's own ELF, Mach-O and PE readers. A
  file with the header of one of these but that does not parse is reported as malformed. A file
  over 1 GiB is reported without being parsed. A Java class file, and text that starts with
  `MZ`, are not reported.
- **What it does not find**: scripts (a shebang is not looked at), WebAssembly, JAR files and
  other archives. A packed binary can hide the libraries it loads. No warning is not proof that a
  module runs no code, since a script runs too, and a warning is not a verdict that the program is
  malicious: lola reads headers and never runs the file. `lola info` computes the libraries and the
  sha256 when you ask, not when it caches the module.

## Files lola keeps

| File                                         | Purpose                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Commit it?                                                                                                                  |
|----------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------------|
| `.lola/project.yml`                          | The manifest: which modules and targets you want, the assistant versions it renders for (`target_versions`), and for git and archive modules the version (pin) installed. lola edits only the entries it changes and keeps your comments and order, but it writes the whole file again, so blank lines between entries are dropped and indentation becomes two spaces.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Yes                                                                                                                         |
| `.lola/lock.json`                            | The ledger: every file and JSON key lola wrote, with hashes, the targets each module is installed on (`targets`, including one that rendered none of its files), (`hooks_pending`) a post-install hook you have not let run yet, (`scripts_pending`) the project's post-install script you have not let run on the module yet, the active [profile](guides/profiles.md#profiles) (`profile`; a `lock.json` with a pre-release `profiles` list is refused, naming the way out), the profile each module came from (`from`) and, for a module with [templates](reference/templates.md#templates), what they rendered with (`rendered_with`: `default` and the active profile when a template reads them, and `vars`), and the era of each target's assistant its files were written for (`eras`, target to the era's `since`; a target it does not name was written for its newest era). Every command that plans from it refuses a path in it outside a target's root, or a target lola does not know, hinting [`lola repair`](reference/repair.md#lola-repair), which forgets such entries. | No (gitignored for you)                                                                                                     |
| `.lola/modules/`                             | Module copies that `${PLUGIN_ROOT}` points into.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | No (gitignored)                                                                                                             |
| `.lola/plugin-data/`                         | `${PLUGIN_DATA}` directories.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | No (gitignored)                                                                                                             |
| `.claude/`                                   | Claude Code's skills, commands, agents and rules, as lola renders them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.gemini/`                                   | Gemini CLI's files, as lola renders them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.opencode/`                                 | OpenCode's files, as lola renders them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.agents/`                                   | The shared `.agents/skills` directory that Codex, Gemini CLI, OpenCode and other assistants read, as lola renders it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.codex/`                                    | Codex's agents and `config.toml` MCP server tables, as lola renders them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.mcp.json`                                  | Claude Code's MCP servers. A stdio server from an Agent Plugins module renders with absolute paths of this machine.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `opencode.json`                              | OpenCode's MCP servers. A server from an Agent Plugins module can render with absolute paths of this machine.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.gemini/settings.json`                      | Gemini CLI's MCP servers. A server from an Agent Plugins module can render with absolute paths of this machine.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Your choice: a teammate's `lola sync` adopts identical files; not one holding this machine's paths, which lola warns about. |
| `.claude/settings.local.json`                | Claude Code's per-user settings, where lola puts runtime hooks you consented to.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | No: add it to `.gitignore`                                                                                                  |
| `$XDG_CONFIG_HOME/lola/config.yaml`          | Your settings: `default_scope`, `pager`, `market_picker`, your install scripts `pre_install` and `post_install`, `cache_unused_for`, `cache_fresh_for`, `theme`, and `target_versions` ([Declaring assistant versions](#declaring-assistant-versions)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/selections.yaml`      | Components you chose not to install, globally and per project (no `user:` section: a file with one is refused, and a user-scope module's picks live in its profile entry). A project in a git clone whose `origin` is on another host is keyed by its repository (`git:<host>/<path>#<dir>`, no credential), so a re-clone keeps its picks (a project in a subdirectory of an unrelated clone, such as a home directory kept in git, is keyed by that clone and its subdirectory); any other by its absolute path ([`config.yaml` and `selections.yaml`](guides/choosing-what-to-install.md#configyaml-and-selectionsyaml)). Your teammates do not get these picks; a project profile shares picks.                                                                                                                                                                                                                                                                                                                                                                                       | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/targets/*.yaml`       | Your target specs: assistants lola has no built-in for, or built-ins you replace ([Target specs](guides/target-specs.md)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/profiles/`            | Your [profiles](guides/profiles.md#profiles). lola writes one only on `lola install` or `lola uninstall`, never with a pin; comments and order stay.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/profiles/default.yml` | User scope's base, always on: written by `lola install` and `lola uninstall` at user scope (no pins).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/pins.yaml`            | The versions installed from your profiles at user scope (`modules:`: source, ref, path, commit, digest) and a record of each remote profile you have (`remotes:`). Written by lola in every user-scope apply and by `lola profile add`, `--update` and `rm`, only when its bytes change; a header comment is kept and a link followed. [Synced with your config](guides/sync-and-trust.md#syncing-lola-between-machines); a run that needs a recorded remote profile this machine lacks restores it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Yes, with your config                                                                                                       |
| `$XDG_STATE_HOME/lola/locks/pins.lock`       | The lock around reading, checking and writing `pins.yaml`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | No                                                                                                                          |
| `$XDG_CONFIG_HOME/lola/keep.yaml`            | Your [keep-list](guides/tidying.md#tidying): per scope, what `lola tidy` never offers. Written by `--keep` and `--unkeep`; safe to edit by hand.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Yours to keep                                                                                                               |
| `$XDG_CONFIG_HOME/lola/markets.yaml`         | Your [marketplaces](guides/marketplaces.md#marketplaces): name, source, ref, the catalog file found and, optionally, the `ssh_hosts` you allowed (sorted host names, e.g. `ssh_hosts: [git.example.com]`; a value that is not a host name is refused). Written by `lola market add`; safe to edit by hand.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Yours to keep                                                                                                               |
| `$XDG_CACHE_HOME/lola/markets/`              | Each marketplace's fetched catalog, byte for byte, with `source.json`, its pin. `lola market update` writes it again.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | No: it is cache                                                                                                             |
| `$XDG_DATA_HOME/lola/profiles/`              | [Remote profiles](guides/remote-profiles.md), one directory each with `profile.yml` and `source.json`. Only `lola profile` writes them.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | Yours to keep                                                                                                               |
| `$XDG_STATE_HOME/lola/trust.json`            | Per project, the `project.yml` entries lola wrote or you trusted in `lola sync` (see **Trust** in [Sources and the cache](#sources-and-the-cache)). lola stops, and changes nothing, when it or its directory is a symbolic link or writable by others, or when it does not parse (a file a newer lola wrote asks you to upgrade lola; one from before bundles, whose records hold the field `extends`, is refused, naming the records to remove; on Windows, a directory that is a junction is refused as not a directory). Records of moved or deleted projects stay; lola refuses to grow the file past the 4 MiB it reads, and the hint says how to start over.                                                                                                                                                                                                                                                                                                                                                                                                                       | Never: it is yours alone                                                                                                    |
| `$XDG_STATE_HOME/lola/consent.json`          | The consents you gave, by digest: each module's install hooks, its runtime hooks per settings file, and each project's install scripts per event (`project-scripts/<sha256 of the project directory>/<event>`). A changed digest asks again.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Never: it is yours alone                                                                                                    |
| `$XDG_STATE_HOME/lola/trash/`                | What `lola migrate` backed up or moved and what `lola tidy` moved, one directory per run with `manifest.txt`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Yours; [`lola trash`](reference/trash.md#lola-trash) lists, restores and empties it                                         |

lola owns `.lola/.gitignore` and rewrites it if it changes. The lock lola holds while it
changes a project lives outside the project, in `$XDG_STATE_HOME/lola/locks/`. Lock files
there are safe to delete when no lola command is running.

## Removing lola

lola has no uninstaller of its own; you remove your modules, then what lola keeps, then the
binary. Each step below was run against a throwaway `HOME`.

1. Uninstall every module in each project and at user scope.
   - `lola uninstall --all` removes every module `lola list` shows for the scope; `--scope both`
     does it at each scope in one run.
   - It removes the entries from `project.yml` (or your default profile) and the files lola
     wrote, then the directories that leaves empty, whoever made them (a `~/.claude/commands/`
     that held only lola's files goes, even one you made).
   - It never removes the assistant's root or a directory directly in it, such as `~/.claude/`,
     which stays even when empty.

   ```sh
   cd my-project && lola uninstall --all --scope both -y
   ```

2. Optionally move what lola does not manage out of the assistants' directories
   (`lola tidy --all -y`); it goes to the trash, not away ([Tidying](guides/tidying.md#tidying)).
3. Empty the cache: `lola cache clean --all -y`. Uninstalling leaves every module in the
   cache; this removes them (the `modules/` directory stays, empty).
4. Delete what is left. Uninstall, tidy and `cache clean` remove none of it:

   | Where (default)                                  | What stays                                                                                                                                                                                                                                                                                        |
   |--------------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
   | `.lola/` in each project                         | `project.yml`, `lock.json` (empty of modules), `.gitignore`, an empty `modules/`, and `plugin-data/` with each module's data if a module used `${PLUGIN_DATA}` (uninstall keeps it and says where). `project.yml` is yours and may be committed; remove `.lola/` if you no longer want it.        |
   | `$XDG_CONFIG_HOME/lola/` (`~/.config/lola/`)     | Your settings (`config.yaml`), keep-list, marketplaces, target specs (`targets/`) and profiles, including `profiles/default.yml` (no modules left in it), `selections.yaml` with your component picks, and `pins.yaml` with its record of your remote profiles.                                   |
   | `$XDG_DATA_HOME/lola/` (`~/.local/share/lola/`)  | An empty `user-modules/`; remote profiles (`profiles/`), if you added any; `plugin-data/` with each user-scope module's data, if one used `${PLUGIN_DATA}`.                                                                                                                                       |
   | `$XDG_STATE_HOME/lola/` (`~/.local/state/lola/`) | `lock.json` (the user-scope ledger), `trust.json`, `consent.json` once you have consented to a hook, `shown.json`, `locks/`, and `trash/` with every run of `lola tidy` and `lola migrate`. Look in `trash/` (`lola trash`) before deleting it: it is the only copy of what those commands moved. |
   | `$XDG_CACHE_HOME/lola/` (`~/.cache/lola/`)       | Empty `modules/` and `.staging/`, a `.lock` file, and probe results.                                                                                                                                                                                                                              |

   lola honours an `XDG_*` value only when it is an absolute path; an unset, empty or relative
   one means the default under `$HOME` ([Environment](#environment)). The snippet below works
   the paths out the same way, so a relative value such as `XDG_DATA_HOME=.` never points it at
   the current directory. Look at the four paths it prints before you delete them:

   ```sh
   rm -rf .lola                                  # in each project you no longer manage
   xdg() { case $1 in /*) printf '%s/lola\n' "$1" ;; *) printf '%s/lola\n' "$HOME/$2" ;; esac; }
   set -- "$(xdg "${XDG_CONFIG_HOME-}" .config)" "$(xdg "${XDG_DATA_HOME-}" .local/share)" \
          "$(xdg "${XDG_STATE_HOME-}" .local/state)" "$(xdg "${XDG_CACHE_HOME-}" .cache)"
   printf '%s\n' "$@"                            # check these four, then:
   rm -rf -- "$@"
   ```

   The same locations apply on every platform; lola reads the `XDG_*` variables everywhere, so
   run this with them set or unset as they were when you used lola.

5. Delete the binary: `~/.local/bin/lola` (or `lola` in your `LOLA_INSTALL_DIR`) if the install
   script put it there, `bin/lola` in your clone of lola-go if you built it (`task build` writes
   it there), or wherever you copied it. Nothing else is installed outside the directories above.

## Safety rules

The flowchart shows how lola decides, for each file it would write, whether to write it.

```mermaid
%%{init: {'theme': 'base', 'themeVariables': {
  'primaryColor': '#2f6dab',
  'primaryTextColor': '#1e1e1e',
  'primaryBorderColor': '#7c8ba1',
  'lineColor': '#7c8ba1',
  'edgeLabelBackground': '#eef2f8',
  'tertiaryColor': 'transparent',
  'tertiaryTextColor': '#7c8ba1',
  'tertiaryBorderColor': '#7c8ba1',
  'clusterBkg': 'transparent',
  'clusterBorder': '#7c8ba1',
  'titleColor': '#7c8ba1',
  'noteBkgColor': '#eef2f8',
  'noteTextColor': '#1e1e1e',
  'fontFamily': 'system-ui, sans-serif'
}, 'themeCSS': '.node .nodeLabel{color:#ffffff!important;fill:#ffffff!important;}'}}%%
flowchart TD
  file["A file lola would write"] --> exists{"Does it exist?"}
  exists -->|no| write["Write it"]
  exists -->|yes| same{"Identical to what lola would write?"}
  same -->|yes| adopt["Adopt it, not rewritten"]
  same -->|no| owned{"Did lola write it, unedited since?"}
  owned -->|yes| write
  owned -->|no| force{"--force?"}
  force -->|yes| write
  force -->|no| conflict["Conflict: change nothing"]
  classDef sysA fill:#2f6dab,color:#ffffff,stroke:#7c8ba1
  classDef sysB fill:#1d7848,color:#ffffff,stroke:#7c8ba1
  classDef sysC fill:#7457b8,color:#ffffff,stroke:#7c8ba1
  class exists,same,owned,force sysA
  class write,adopt sysB
  class conflict sysC
```

- lola writes a file only if it is new, already identical, or one lola wrote and nobody edited.
  Anything else is a **conflict**: lola lists every conflict and changes nothing.
  - The refusal lists each conflicting file, by assistant and path, one per line, and why.
  - `--force` overrides conflicts and lists each overridden file in the summary; the refusal's
    hint is your run with `--force` added, keeping its other flags but `-y` and `--trust`; for
    `lola sync` and `lola update` it completes your own run, so it keeps the `--trust`, `--at`
    and `-y` you gave, and runs as printed.
  - What `--force` replaces or deletes (an unowned or hand-edited file, or the whole file holding a
    JSON member it writes over or removes) is first copied into a new trash run, one per scope,
    and the run says `→ 1 file --force replaced or deleted is in the trash: <run>`; `lola trash restore <run>
    --force` brings it back ([`lola trash`](reference/trash.md)). A copied settings or
    MCP file may hold credentials: the run warns `the trash run holds a copy of .mcp.json, which
    may contain credentials`. `-n` copies nothing.
  - `--force` also answers the destructive question itself, on a terminal or off one, so the hint
    runs as it is. That covers `install`'s review and the files a pick change deletes, `sync`'s and
    `update`'s removals, `uninstall`, `lola profile rm`, `on`, `off`, `switch` and
    `edit`, `lola migrate`, and `lola tidy`. A `lola sync` refusal whose run also removes modules
    says which (`with --force it also removes, without asking: other (whole module)`).
  - `--force` never answers a consent question: a forced run that needs your trust for a pulled
    `project.yml`, or consent to a module's hooks, still asks, or off a terminal refuses with
    the hint that adds the `--trust=` kinds missing.
  - Every other hint that repeats your run for another reason (another scope, `-t`, `--force`) drops
    `-y` and `--trust` the same way, and a flag you gave as false is never repeated as true.
  - A refusal for want of a terminal to confirm on hints your run with `-y`, which answers that
    question.
  - An install or `lola profile edit` whose pick change (`--skip`, `--only`, a ticked-off
    component) deletes files asks first on a terminal, as `uninstall` does:
    - Off a terminal it prints the files and refuses, hinting the same run with `-y`.
    - `-n` prints the plan and writes nothing.
    - A change that only adds components asks nothing.
    - An install whose `-t` leaves out an assistant the module is installed on in that scope does
      the same: it writes the narrower targets and removes that assistant's files in the same run
      (`✗ my-module: gemini-cli (target dropped by -t)`), so `lola list` and the next `lola sync`
      agree with it.
  - A hand-edited file lola would delete (an uninstall, or a component dropped at update or
    sync) refuses the whole run in the same way: nothing is removed, and `--force` deletes it
    with the rest.
  - Two kinds of deletion are **not confirmed**. Both are deleted, not moved to the trash, and
    both are in the run's plan (`→ delete …`) and in `-n`:
    - A JSON member (an MCP server, or a runtime hook entry in a settings file) that a module's new
      version stops shipping is removed by `sync` and `update` unasked, and off a terminal `-y` is
      unnecessary: lola cannot yet tell a member the version dropped from one it moved or re-keyed.
      When the run shows a trust diff, it lists a dropped MCP server as `removed`.
    - Files dropped by your own edit, a pick you changed by hand in `selections.yaml` or a
      module's rules turned off (`rules: false`), are removed by the next `sync` without asking:
      the edit is your decision. In a project's `project.yml`, `rules: false` is still a trust
      change, asked about or answered by `--trust` like any other field.
- A destination owned by another installed module is never overridden, even with `--force`:
  - The refusal names both modules (`wanted by module "evil", owned by module "deploy-tools"`).
  - When you named the module that wants it (`lola install <source>`), it hints the owner's
    `lola uninstall`, at the scope and with the output flags of your run.
  - When `project.yml`, `default.yml` or a profile lists it, it hints nothing and says to remove it
    from that file, so a file you did not write never steers you into removing a module you
    installed.
  - Two modules of one run providing one destination, or one module providing it twice, are
    refused with what to do in the message and no hint, as no command resolves them.
- A group of runtime hooks already in your settings, identical to one a module renders, is a
  conflict: owning it would remove your hook on uninstall. `--force` takes it over.
- A JSON file that does not parse is never rewritten, even with `--force`.
- Comments and formatting in JSON files survive lola's edits; only lola's own keys change.
- lola writes through symlinked directories and shows `(via symlink → /real/path)` when a write
  leaves the project. Two destinations that resolve to the same real file are refused.
- lola refuses a project whose `.lola/`, `.lola/modules/`, `.lola/plugin-data/` or
  `.lola/project.yml` is a symlink, and replaces a module copy that is not a real directory. At
  user scope a symlinked profile of yours (`default.yml` included) is followed and edited at its
  target; a symlinked project profile is refused. A profile whose bytes changed since the run read
  it is never written: the run refuses, naming the file.
- Changes are transactional: if anything fails, every file is restored.
- `--dry-run` (`-n`) prints the plan and writes nothing (`lola sync -n` may still fetch the
  versions you trusted into your cache).
- lola never rewrites a `project.yml` entry someone else changed, never installs one by name, and
  never updates one (see **Trust** in [Sources and the cache](#sources-and-the-cache)); `lola sync` shows such changes and asks
  first, entry by entry ([Sync, pins and trust](guides/sync-and-trust.md#sync-pins-and-trust)). `sync`, `update`, `install`
  and `uninstall` refuse a `.lola/lock.json` that git tracks.
- Each command that fetches keeps its temporary files in one private directory,
  `$XDG_CACHE_HOME/lola/.staging/run-*`, removed when it ends, also when Ctrl+C or SIGTERM
  stops it.
  - These commands also remove the directories a killed lola left behind, once they are a minute
    old, with their `run-*.lock` files. They remove a `run-*.lock` left without its directory on
    the same terms, and they warn when they cannot remove one. The commands are `install`, `sync`,
    `update`, `cache update`, `info`, `lola market add` and `update`, `lola profile add` and
    `update`, and each `lola profile` change that applies with a sync (such as `on`, `switch`
    or `move`).
  - A dry run (`-n`) still does this: the directories are lola's own temporaries.
  - A command waiting at a prompt keeps its directory however long it waits: the sweep skips the
    directory of a lola that is still running.

## Output contract

The output formats lola's commands share. It has its own page: [Output contract](reference/output-contract.md).
On a terminal, a long `update`, `sync`, `install` or `cache update` shows what it is doing on one line it redraws;
scripts, `--json` and `--plain` get nothing of it.
`install --json` lists the versions it records in `target_versions` (`{scope, target, version,
previous, source, file, era}`, `source` `installed`, `chosen` or `flag`); `sync --json` lists the
modules it rewrites for another era in `rewrites` (`{module, target, from, to}`).

## Environment

| Variable                                | Used for                                                                                                                                                                                                                                                                                                                                                                                                                  |
|-----------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `HOME`                                  | User-scope root; base of the XDG defaults                                                                                                                                                                                                                                                                                                                                                                                 |
| `USERPROFILE`                           | Used in place of `HOME` when `HOME` is unset, as on stock Windows; must be absolute                                                                                                                                                                                                                                                                                                                                       |
| `PATH`                                  | Where lola looks for installed assistants; relative entries are ignored                                                                                                                                                                                                                                                                                                                                                   |
| `XDG_CONFIG_HOME`                       | User-scope manifest, `config.yaml`, `selections.yaml`, `markets.yaml`, `keep.yaml`, and OpenCode's user-scope directory (default `~/.config`)                                                                                                                                                                                                                                                                             |
| `LOLA_HOME`                             | The directory `lola migrate` reads (default `~/.lola`; must be absolute)                                                                                                                                                                                                                                                                                                                                                  |
| `LOLA_ACCESSIBLE`                       | `1` asks every question as numbered line prompts (screen readers), each prompt's description printed before it, yes/no questions as `[y/N]` line prompts that take `y`, `n`, `yes` or `no`, and prints output without the viewer; a menu with no default (the review's "Apply these changes?") asks again on a blank line; Ctrl+C cancels (`✗ cancelled — nothing was changed`, exit 4) and end of input refuses (exit 3) |
| `TERM`                                  | `dumb` does the same as `LOLA_ACCESSIBLE=1`                                                                                                                                                                                                                                                                                                                                                                               |
| `LOLA_COLOR`, `NO_COLOR`                | Color of output and of the install flow's forms (see the output contract)                                                                                                                                                                                                                                                                                                                                                 |
| `LOLA_PAGER`                            | A pager to use instead of lola's viewer, for all human output and help, split on whitespace and run without a shell; `cat` prints ([Output contract](#output-contract))                                                                                                                                                                                                                                                   |
| `NO_PAGER`                              | Set to a non-empty value, prints without the viewer or a pager, as `--no-pager` does                                                                                                                                                                                                                                                                                                                                      |
| `COLUMNS`                               | The width `lola market <name>` fits its lines to when stdout is not a terminal; unset, nothing is cut or wrapped                                                                                                                                                                                                                                                                                                          |
| `LINES`                                 | The height the viewer takes the terminal to have when it cannot ask the terminal                                                                                                                                                                                                                                                                                                                                          |
| `LESS`                                  | Passed to `$LOLA_PAGER`; set to `FRX` when unset                                                                                                                                                                                                                                                                                                                                                                          |
| `XDG_DATA_HOME`                         | User-scope module copies, plugin data and [remote profiles](guides/profiles.md#remote-profiles) (default `~/.local/share`)                                                                                                                                                                                                                                                                                                |
| `XDG_STATE_HOME`                        | The ledger at user scope, your consent to hooks and runtime hooks, the trust record, lock files and the trash of `lola migrate` and `lola tidy` (default `~/.local/state`)                                                                                                                                                                                                                                                |
| `XDG_CACHE_HOME`                        | The cache, [marketplace](guides/marketplaces.md#marketplaces) catalogs, scratch space for downloads and the cache of assistant versions (default `~/.cache`)                                                                                                                                                                                                                                                              |
| `HTTPS_PROXY`, `HTTP_PROXY`, `NO_PROXY` | Archive and catalog downloads (git reads them itself)                                                                                                                                                                                                                                                                                                                                                                     |
| `GIT_*`, `SSH_AUTH_SOCK`                | Passed to git, except the variables that pick a repository or add config behind lola's back (`GIT_DIR`, `GIT_WORK_TREE`, `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_COUNT`, …)                                                                                                                                                                                                                                                  |

Relative XDG values are ignored, as the XDG specification requires.
