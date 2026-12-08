# lola

lola is a package manager for AI-assistant context: skills, slash commands, subagents, MCP
servers and always-on rules. You install a module once; lola renders it into each
assistant's native layout and records exactly what it wrote, so it can render again or
uninstall cleanly: it removes only what it wrote, and the empty directories that leaves
inside an assistant's directory. The assistant's root (`.claude/`) and `.lola/` stay.

![A terminal recording. lola scaffolds a module with lola init, installs it for Claude Code and Gemini CLI, lists it, checks its portability across three assistants, and uninstalls it cleanly.](docs/demo/tour.gif)

Scaffold a module, install it for two assistants, list it, check what each assistant would drop or adapt, and uninstall it leaving only `.lola/` behind.

![A terminal recording. A teammate on a fresh clone runs lola sync and sees an untrusted entry with its source, commit, digest and files. They trust all changes in the picker, run lola list, and a second sync reports already in sync.](docs/demo/team.gif)

A teammate's first `lola sync` on a fresh clone: lola shows what the project pins, waits for your trust, then installs it.

<sub>The GIFs are rendered with [VHS](https://github.com/charmbracelet/vhs) from `.taskfiles/demo/` by `task demo`.</sub>

Already using [LobsterTrap/lola](https://github.com/LobsterTrap/lola)? `lola migrate` installs
what it installed and moves its files to a trash you can restore from with `lola trash`
([docs/guides/migrating.md](docs/guides/migrating.md)).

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
   `gemini-cli`, `opencode`, `cursor`, `copilot`, `windsurf`, `codex`, `openclaw` (skills only, into an OpenClaw workspace) or `agents` (skills only, for the assistants that read `.agents/skills`):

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

## What works today

- **Assistants:** Claude Code, Gemini CLI, OpenCode, Cursor, GitHub Copilot, Windsurf (Devin Desktop), Codex and OpenClaw (skills only), plus the `agents` target for the skills of others, at project or user scope; a kind an assistant has no place for is reported, not written ([Scopes and targets](docs/usage.md#scopes-and-targets)).
- **Modules:** lola's native layout, Claude Code plugins and Agent Plugins packages, from a folder, a git repository (`--ref`) or a zip or tar archive ([Sources](docs/guides/sources-and-the-cache.md), [Authoring modules](docs/guides/authoring-modules.md)).
- **Portability report:** `lola check ./my-module` shows what each assistant would drop, adapt or skip, writing nothing ([Findings](docs/usage.md#findings)).
- **Safety:** lola overwrites or deletes only files it wrote and nobody has changed, unless you pass `--force`; it never edits your `CLAUDE.md`, `GEMINI.md` or `AGENTS.md`, runs a module's install hooks, and installs its Claude Code runtime hooks, only with your consent ([Safety rules](docs/usage.md#safety-rules)).
- **Cleanup:** `lola tidy` moves what lola does not manage into a trash you can restore from with `lola trash` ([Tidying](docs/guides/tidying.md#tidying)).
- **Sync and trust:** a teammate's `lola sync` installs the versions `.lola/project.yml` pins, and waits for your trust on a fresh clone, a changed pin or a removal; `-y` never trusts for you ([Sync, pins and trust](docs/guides/sync-and-trust.md#sync-pins-and-trust)).
- **Profiles:** an always-loaded base per scope, at most one profile over it, and bundles that combine profiles ([Profiles](docs/guides/profiles.md#profiles)).
- **Marketplaces:** register Claude Code or lola-format catalogs and install their entries, or enable one of the known marketplaces this lola ships, each pinned to a commit ([Marketplaces](docs/guides/marketplaces.md#marketplaces), [Known marketplaces](docs/guides/marketplaces.md#known-marketplaces)).
- **Templating:** a module's `.md.liquid` files render per assistant ([Templating tutorial](docs/guides/templating.md)).
- **Search:** `lola search` finds modules in your cache and in the marketplace catalogs you have fetched ([`lola search`](docs/reference/search.md#lola-search)).
- **Migration:** `lola migrate` installs what LobsterTrap/lola installed and moves its files to a trash you can restore from ([Migrating](docs/guides/migrating.md)).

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
- [docs/guides/](docs/guides/): choosing what to install, authoring modules, sync
  and trust, profiles, remote profiles, marketplaces, migrating from LobsterTrap/lola, tidying,
  [adding or replacing an assistant with a target spec](docs/guides/target-specs.md), and
  templating: the [tutorial](docs/guides/templating.md), the
  [cookbook](docs/guides/template-cookbook.md) and the [reference](docs/reference/templates.md).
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
