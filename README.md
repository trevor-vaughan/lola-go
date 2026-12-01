# lola

lola is a package manager for AI-assistant context: skills, slash commands, subagents, MCP
servers and always-on rules. You install a module once; lola renders it into each
assistant's native layout and records exactly what it wrote, so it can render again or
uninstall cleanly: it removes only what it wrote, and the empty directories that leaves
inside an assistant's directory. The assistant's root (`.claude/`) and `.lola/` stay.

Already using [LobsterTrap/lola](https://github.com/LobsterTrap/lola)? `lola migrate` installs
what it installed and moves its files to a trash you can restore from with `lola trash`
([docs/guides/migrating.md](docs/guides/migrating.md)).

## What works today

- **Assistants:** Claude Code, Gemini CLI, OpenCode, Cursor, GitHub Copilot and Windsurf (now
  Devin Desktop), Codex, and through the `agents` target the skills of others, at project
  scope or user scope (`--user`). Cursor gets skills, agents, MCP servers and rules; Copilot
  skills, prompt files, agents, MCP servers and instructions; Windsurf skills, workflows, MCP
  servers and rules; Codex skills, prompts (user scope), TOML agents and MCP servers in
  `.codex/config.toml`, but no rules, as lola never edits `AGENTS.md`. A kind an assistant has no
  place for is reported, not written.
- **Modules:** in lola's native layout (with an optional `lola.yml`), Claude Code plugins and
  Agent Plugins packages, from a local folder, a git repository (`--ref` for a branch, tag or
  commit), or a zip or tar archive, local or downloaded.
- **Portability report:** `lola check ./my-module` shows what each assistant would drop,
  adapt or skip, without writing anything; `install` counts them in one line per module
  (`-v` prints them), and `--strict` makes them errors.
- **Safety:** lola only overwrites or deletes files it wrote and nobody has changed, unless
  you pass `--force`; an existing file identical to what lola would write is adopted, not
  rewritten. JSON files keep their comments; a file lola cannot parse is never rewritten.
  lola never edits your `CLAUDE.md`, `GEMINI.md` or `AGENTS.md`, and a module's install hooks
  run, and its Claude Code runtime hooks are installed, only with your consent.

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

- **Cleanup:** `lola tidy` moves what lola does not manage out of the assistants' directories
  and MCP server lists into a trash you can restore from with `lola trash`. It never moves an
  instruction file; what git tracks or your [keep-list](docs/guides/tidying.md#tidying) (the names
  you protect with `lola tidy --keep`) names moves only if you say so.
- **Sync and trust:** commit `.lola/project.yml`, and a teammate's `lola sync` installs every
  module at the version `project.yml` pins for it (its commit and content digest). A fresh clone,
  a changed pin or a removal is shown and waits until you trust it; `-y` never trusts it for you
  ([Sync, pins and trust](docs/guides/sync-and-trust.md#sync-pins-and-trust)).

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
stateDiagram-v2
  [*] --> Untrusted : fresh clone or moved project
  Untrusted --> Trusted : you accept it, or --trust=entries
  Untrusted --> Untrusted : declined, not installed, asked again next sync
  Trusted --> Changed : a pull changes or removes it, or sync would write a pin
  Changed --> Trusted : you accept the change, or --trust=entries
  Changed --> Changed : declined, left as installed, asked again next sync
```

- **Profiles:** each scope has a base that is always loaded (`default` at user scope, the
  project's `project.yml`) and at most one profile switched on over it; a bundle combines profiles. Every
  command that reads a scope names it first (`user scope: profile go-review over default`), and
  every write names the file it changed ([Profiles](docs/guides/profiles.md#profiles)).
- **Marketplaces:** `lola market add <source> [<name>]` registers a Claude Code `marketplace.json` or a catalog
  in lola's YAML format (the source goes first, then the name). `lola market` lists your marketplaces (on a terminal, in a picker that also offers the known ones and, on `u` or `U`, checks them for updates and offers to apply them), `lola market acme` lists one's entries,
  and `lola market acme formatter` shows an entry, as `lola info @acme/formatter` does;
  `lola install @acme/formatter` installs it and records its real source, so a teammate needs
  no marketplace ([Marketplaces](docs/guides/marketplaces.md#marketplaces)). `lola market known`
  lists the marketplaces this lola ships, each pinned to a commit, and `lola market enable <id>`
  registers one on request ([Known marketplaces](docs/guides/marketplaces.md#known-marketplaces)).
- **Templating:** a module's `.md.liquid` files render per assistant, with partials, attribute
  files and vars a manifest entry can override ([Templates](docs/guides/templating.md#templates)).
- **Search:** `lola search` finds modules in your cache and in every marketplace catalog you
  have fetched ([`lola search`](docs/reference/search.md#lola-search)).
- **Migration:** `lola migrate` installs what LobsterTrap/lola installed and moves its files to
  a trash you can restore from ([Migrating](docs/guides/migrating.md)).

## Install

On Linux or macOS, download the install script of a release and run it. Pick the version from
the [releases page](https://github.com/trevor-vaughan/lola-go/releases):

```sh
version=vX.Y.Z    # the release you picked
curl --proto '=https' --tlsv1.2 -fsSLO "https://github.com/trevor-vaughan/lola-go/releases/download/$version/install.sh"
gh attestation verify install.sh --repo trevor-vaughan/lola-go \
  --signer-workflow trevor-vaughan/lola-go/.github/workflows/release.yml \
  --source-ref "refs/tags/$version"    # when gh is available
LOLA_VERSION=$version sh install.sh
```

Without `gh`, download `SHA256SUMS` from the same release and check that `sha256sum install.sh`
matches its `install.sh` line before running the script.

The script downloads the archive for your OS and architecture (amd64 or arm64) and the
release's `SHA256SUMS`, refuses an archive whose checksum does not match, and installs only the
`lola` binary into `~/.local/bin` (`LOLA_INSTALL_DIR` picks another directory) without sudo. With
the [GitHub CLI](https://cli.github.com) installed and signed in, it also checks the archive's
build provenance: that this repository's release workflow built it. Without `LOLA_VERSION` it
installs the latest release.

To check a download by hand, fetch the archive and `SHA256SUMS` from the release, then:

```sh
sha256sum -c --ignore-missing SHA256SUMS         # macOS: shasum -a 256 -c --ignore-missing SHA256SUMS
gh attestation verify lola_X.Y.Z_linux_amd64.tar.gz --repo trevor-vaughan/lola-go \
  --signer-workflow trevor-vaughan/lola-go/.github/workflows/release.yml \
  --source-ref refs/tags/vX.Y.Z
```

**Windows** (built and vetted for Windows, not tested on Windows): download
`lola_X.Y.Z_windows_amd64.zip` (or `_arm64`) and `SHA256SUMS` from the release, then in
PowerShell compare the hash with the archive's line in `SHA256SUMS`, verify it, and unpack it:

```powershell
(Get-FileHash lola_X.Y.Z_windows_amd64.zip -Algorithm SHA256).Hash.ToLower()
gh attestation verify lola_X.Y.Z_windows_amd64.zip --repo trevor-vaughan/lola-go --signer-workflow trevor-vaughan/lola-go/.github/workflows/release.yml --source-ref refs/tags/vX.Y.Z
Expand-Archive lola_X.Y.Z_windows_amd64.zip -DestinationPath lola
```

### Build from source

You need Go 1.26 or later, [Task](https://taskfile.dev) (the task runner that builds lola;
its site lists ways to install it), and git. `go.mod` pins a toolchain
release that fixes a reachable standard-library vulnerability; Go fetches it automatically
unless `GOTOOLCHAIN=local` is set, as some distribution packages do (`go env -w
GOTOOLCHAIN=auto` re-enables it). `task lint` and `task vuln` build their pinned
golangci-lint and govulncheck into `.tools/bin` with the Go on your PATH the first time they
run (a minute or so). `task vuln` passes on Go 1.26.11, or 1.27.4 and later; an earlier 1.27
reports a standard-library vulnerability fixed in 1.27.4.

The clone lands in a `lola-go` directory:

```sh
git clone https://github.com/trevor-vaughan/lola-go && cd lola-go
task build          # writes bin/lola (bin/lola.exe on Windows)
```

`go install github.com/trevor-vaughan/lola-go/cmd/lola@latest` does not work: `go.mod` replaces
`github.com/osteele/liquid` with the patched copy in `third_party/liquid`, and `go install`
refuses a module with a `replace` directive.

## Quickstart

Run these once lola is [installed](#install). From step 2 on they run in a scratch directory
outside any git repository, where `my-project` and `my-module` sit side by side.

1. Put lola on your `PATH`, if the install script said it is not there:

   ```sh
   export PATH="$HOME/.local/bin:$PATH"  # or "$PWD/bin" in a lola-go checkout after task build
   ```

2. Make a scratch directory, a project directory in it, and scaffold a module. `lola init`
   writes an Agent Plugins module with a `hello` skill (`skills/hello/SKILL.md`) and a `hello`
   command:

   ```sh
   cd "$(mktemp -d)"                     # a scratch directory, outside any git repository
   mkdir my-project
   lola init my-module                   # plugin.json, one skill, one command (Agent Plugins)
   ```

3. Install the module into the project. `-t` names the target assistant: `claude-code`,
   `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex` or `agents` (skills only, for the assistants that read `.agents/skills`):

   ```sh
   cd my-project
   lola install ../my-module --scope project -t claude-code
   lola list
   ```

   `install` renders into `.claude/` and records `.lola/project.yml`. A run's report folds the
   per-file lines into one `▸` line per module; add `-v` to list the files. The output of both
   (the path in the context line is wherever you made `my-project`):

   ```text
   project /tmp/tmp.7PXo8mZbW4/my-project: project.yml
   Notices:
   → keep it to yourself: lola profile --project move my-module --to mine --switch
   → meant for every project? move it from this project into your user base: lola profile --user move my-module --to base
   Files:
   ✓ added my-module to project.yml (base)
   ▸ my-module: 2 changes (claude-code 2)
   ✓ installed my-module (claude-code)
   → ▸ lines are folded; -v prints them in full

   project /tmp/tmp.7PXo8mZbW4/my-project: project.yml
   user scope: default
   SCOPE    MODULE     TARGET       STATUS  RULES  SOURCE
   project  my-module  claude-code  ✓ ok    on     ../my-module
   nothing installed at user scope (try: lola install --user <source>)
   ```

   On a terminal, lola first asks once whether your background is dark or light, then shows the
   install review (`Apply these changes? [y/c/n]`); `-y` answers the review. The block above is
   what a script sees.

   In a project inside a git repository, the install that adds `../my-module` also warns, by
   design: `⚠ my-module comes from ../my-module, outside the project: a teammate's sync will
   refuse it; …`. A teammate who clones the project cannot sync a module from outside it; lola
   says so only when the entry is added or its source changes.

4. Edit the module and install it again, which renders the edited skill into `.claude/`:

   ```sh
   echo "Say hello twice." >> ../my-module/skills/hello/SKILL.md   # edit the module
   lola install ../my-module             # no --scope: a terminal asks; a script uses the .lola/ found
   ```

5. Uninstall it:

   ```sh
   lola uninstall my-module -y           # removes what lola wrote, and the directories that leaves empty
   ```

A teammate gets your modules from the `.lola/project.yml` you commit. A clone is not trusted
yet, so off a terminal the first sync shows what it would install and refuses with two hints
(on a terminal it asks):

1. Clone the project:

   ```sh
   git clone https://example.com/acme/api.git && cd api
   ```

2. Sync. Off a terminal it refuses and hints the next two commands:

   ```sh
   lola sync                   # error: lola sync needs your trust for .lola/project.yml, …
   ```

3. See the changes. `-n` (`--dry-run`) prints the plan and writes nothing:

   ```sh
   lola sync -n                # see them: the plan, nothing written
   ```

4. Accept them, which trusts the entries and installs them. The hint names each module at the
   version the plan showed, so the run installs only what you saw:

   ```sh
   lola sync --trust=entries --at <module>=<version>   # then accept them: trust and install
   ```

5. Check the result:

   ```sh
   lola sync                   # ✓ already in sync
   lola list
   ```

A teammate's sync refuses a local source outside the project, such as `../my-module` above:
share a module through a git repository or an `https://` archive.

## Shell completion

lola completes commands, flags, module and profile names for bash, zsh, fish and PowerShell.
For bash, add this to `~/.bashrc`:

```sh
source <(lola completion bash)
```

zsh needs the script on your `fpath` before `compinit` runs, and the other shells have their
own place for it: [docs/reference/completion.md](docs/reference/completion.md#setting-it-up).

## Learn more

- `lola <command> -h` prints short help and `lola help <command>` (or `--help`) long help with a
  link to the command's reference page; `lola help --all | less` prints the whole reference,
  including every alias.
- [docs/usage.md](docs/usage.md): every command, scopes, files and the output contract.
- [docs/guides/](docs/guides/): choosing what to install, authoring modules, templating, sync
  and trust, profiles, remote profiles, marketplaces, migrating from LobsterTrap/lola, tidying,
  and [adding or replacing an assistant with a target spec](docs/guides/target-specs.md).
- [Removing lola](docs/usage.md#removing-lola): uninstall your modules, then delete what lola
  keeps and the binary.
- [docs/architecture.md](docs/architecture.md): how lola works, for contributors.
- [docs/decisions.md](docs/decisions.md): where this build departs from the upstream ADRs.
- [docs/template_engine_analysis.md](docs/template_engine_analysis.md): why templates use
  Liquid, and the engines that were weighed against it.
- [CHANGELOG.md](CHANGELOG.md): what changed in each release.

## License

lola is licensed under the [Apache License 2.0](LICENSE). The vendored
[liquid](third_party/liquid) keeps its MIT license ([third_party/liquid/LICENSE](third_party/liquid/LICENSE)).
