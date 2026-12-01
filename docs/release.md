# Releasing lola

For maintainers; back to the [README](../README.md).

The checklist a maintainer works through before tagging a release. Every item has a pass
condition; any item that fails blocks the tag until it passes. Run the items on the commit you
mean to tag, with a clean work tree.

1. **The gates.** `task check` is green (lint, test, cross, vuln, flows; cross builds and vets for Windows
   and macOS).

2. **The end-to-end suites.** `task e2e MODE=llm` is green on Linux with podman or docker, and
   the summary marks no suite `slow` (each within 90 s with the image cached). `MODE=llm` prints
   one line per passing suite and the failures of a failing one; the summary it ends with has a
   line per suite and marks `slow` any suite over the 90 s budget. Keep each suite's
   `.test-output/e2e-<suite>/versions.txt` with the release's records: it says which runtime ran,
   whether rootless, and venom's version ([testing.md](testing.md#end-to-end-suites)). Docker
   is unverified ([testing.md](testing.md#untested-by-design)).

3. **The vendored liquid's advisories** (checked by hand before each release). `third_party/liquid`
   is `github.com/osteele/liquid`, at the version `go.mod` pins, with one patch, under a `replace` in `go.mod`.
   `govulncheck` reports the module as `./third_party/liquid` with no version, so it cannot match
   advisories for `github.com/osteele/liquid` to it, and `task vuln` passing says nothing about
   them. Read every advisory for `github.com/osteele/liquid` published since that version in:
   - the GitHub advisory database (GHSA),
     <https://github.com/advisories?query=osteele%2Fliquid>;
   - the Go vulnerability database, <https://pkg.go.dev/vuln/> (vuln.go.dev), searching for
     `github.com/osteele/liquid`;
   - the project's repository security advisories,
     <https://github.com/osteele/liquid/security/advisories>.

   Judge each against the vendored code and `third_party/liquid/PATCHES.md`. An advisory that
   applies to the vendored code and is not patched there blocks the tag. Record the date, every
   advisory ID read and each verdict (applies and patched, applies and blocks, or does not apply,
   with why) under "Vulnerability checks" in `PATCHES.md`, in the release commit. That commit
   changes only the record, so the other items are not run again on it.

4. **The Go toolchain.** `go.mod`'s `toolchain` line names the newest patch release of the pinned
   minor (`go1.26.x`), and `task vuln` is clean on it.

5. **The e2e image's base.** `BASE_DIGEST` in `e2e/image/pins.sh` is the digest of the
   multi-platform index the e2e image's base, `python:3.13-slim`, is pinned by. It still resolves
   (the runner pulls `docker.io/library/python:3.13-slim@<digest>`), and the Debian security tracker
   (<https://security-tracker.debian.org/tracker/>) shows no fixed security update for the
   image's Debian release newer than the digest. Otherwise bump `BASE_DIGEST` and run item 2
   again.

6. **The docs, by hand.** Compare:
   - the commands `lola help` lists with the command pages of [reference/](reference/): piped,
     `lola help --all` prints one `== lola … ==` heading per command and subcommand (for example
     `== lola cache add ==`). Every heading but `== lola ==` has a `` # `lola …` `` or
     `` ## `lola …` `` heading there (`lola cache add` is a section of `cache.md`), and every such
     heading names a command `lola help` lists;
   - README's "What works today" with what ships: nothing listed that does not work;
   - README's quickstart with the cases it is written from. Without the container wrapper and the
     suites' own paths and flags (`Q1`'s `/work/qs` is the quickstart's `mktemp -d`), the commands
     in the quickstart's steps after the `PATH` step are the commands of `Q1` in
     `e2e/install/install.venom.yml`, and the commands in its teammate
     steps are those of `T1` and `T4` in `e2e/team/team.venom.yml`.
   - the GIFs in `docs/demo/` still show current output; re-render with `task demo` when a command
     or its output changed.

7. **The known marketplaces.** `task release:known` exits 0 (needs network and `jq`): every entry
   of `internal/market/known.yaml` is still a reachable git repository and its pinned commit
   still enables. It prints each entry's upstream head and whether it moved; a moved head is
   yours to judge, and re-pinning, or dropping an entry that no longer meets the criteria, is
   described in [maintainers/known-markets.md](maintainers/known-markets.md). Not part of
   `task check`.

8. **Release.** On the commit every item above passed on, plus item 3's record committed as
   `chore(release): …` so it stays out of the notes, cut the release:

   ```sh
   task release:notes             # review the notes the release will carry
   task release:bump              # prompts for the version git-cliff suggests
   task release:bump -- 0.1.0     # or name it
   ```

   - **What it does:** regenerates `CHANGELOG.md`, commits it as `chore(release): vX.Y.Z`, and
     puts an annotated tag `vX.Y.Z` on that commit. [git-cliff](https://git-cliff.org) generates
     the changelog from the Conventional Commits since the last `vX.Y.Z` tag (`cliff.toml`);
     commits from before the convention are left out. Never edit `CHANGELOG.md` by hand.
   - **The version:** the prompt's default is git-cliff's suggestion. While the major version is
     0, a breaking change bumps the minor and anything else the patch; 1.0.0 is never suggested.
     The first release is suggested as 0.1.0.
   - **The tag's message:** `lola vX.Y.Z`, then the release's section of the changelog.
   - **Refusals:** a version that is not `X.Y.Z` or not after the last release, a tag that
     exists, a dirty work tree, and a release with no Conventional Commit to list. If writing or committing `CHANGELOG.md` fails, it is restored; if only the tag
     fails, the error says how to drop the release commit and run again.
   - **git-cliff:** both tasks first install the pinned git-cliff (`GIT_CLIFF_VERSION` in `.taskfiles/release.yml`) into `.tools/bin`
     (`task release:tools`, which checks the download's SHA-512). On a platform with no pinned
     download, install it there yourself:
     `cargo install --locked git-cliff --version <GIT_CLIFF_VERSION> --root .tools`.

   `release:bump` never pushes, and nothing above publishes anything.

9. **Publish.** Pushing the tag publishes the release, so push only after every item above
   passed. From `main`, push the release commit and the tag together:

   ```sh
   git push --atomic origin HEAD vX.Y.Z
   ```

   - **Before the first release,** add a tag ruleset to the GitHub repository (Settings, Rules,
     Rulesets; target tags, pattern `v*`) that restricts creating, updating and deleting those
     tags to maintainers. Without it, anyone who can push a branch could push a tag on a commit
     that is not on `main`, with an edited workflow, and still get valid attestations. Optionally
     also create a `release` environment with required reviewers and have the `publish` job use
     it; the workflow does not name one today.
   - **What runs:** `.github/workflows/release.yml`, on a pushed `vX.Y.Z` tag. Its `gate` job,
     which holds no write or signing permission, refuses a tag that is not `vX.Y.Z`, not
     annotated, or whose commit is not on `main`, and runs `task check`. Its `build` job then
     builds the release with `task release:dist`; attests the build provenance of every file in
     `dist/` (GitHub artifact attestations); and passes `dist/` and the tag message's body on.
     Its `publish` job, the only one that may write to the repository and one that runs none of
     the repository's code, creates a draft release titled `lola vX.Y.Z` with the tag message's
     body as its notes, uploads all of `dist/`, then publishes the draft.
   - **A failed run** leaves at most a draft release when it failed after the draft was created.
     Fix the cause, then finish or delete the draft by hand (`gh release delete vX.Y.Z` deletes
     the release and keeps the tag) and re-run the failed workflow run (Actions, Re-run jobs); it
     is tied to the tag.
   - **One release at a time.** The workflow runs one release at a time (concurrency group
     `release`), and GitHub keeps only one pending run in a group: tags pushed in quick
     succession can cancel a pending release run. Push one release, wait for it, then the next.
   - **What a release holds:** `lola_X.Y.Z_<os>_<arch>.tar.gz` for linux and darwin and
     `lola_X.Y.Z_windows_<arch>.zip`, each for amd64 and arm64, holding `lola` (`lola.exe`),
     `LICENSE`, `README.md` and `third_party/liquid/LICENSE` (the license of the vendored
     liquid); `install.sh`; and `SHA256SUMS` over the others.
   - **Building it yourself:** `task release:dist` writes the same files into `dist/`
     (gitignored). It refuses unless HEAD carries exactly one `vX.Y.Z` tag, annotated, and the
     work tree is clean. The same commit and Go toolchain give the same bytes on any OS (entries
     sorted, owned by 0:0, stamped with the tagged commit's time; gzip headers without a name or
     time), so a published archive can be compared with your own build. That holds for an LF
     checkout with no Go build variables set (`GOFLAGS`, `GOAMD64`, `GOARM64`, `GOEXPERIMENT`, or
     `go env -w` settings).
   - **Verifying a release:** download an archive and `SHA256SUMS`, then

     ```sh
     sha256sum -c --ignore-missing SHA256SUMS
     gh attestation verify lola_X.Y.Z_linux_amd64.tar.gz --repo trevor-vaughan/lola-go \
       --signer-workflow trevor-vaughan/lola-go/.github/workflows/release.yml \
       --source-ref refs/tags/vX.Y.Z
     ```

     Verify `install.sh` the same way before running it (`gh attestation verify install.sh` with
     the same `--repo`, `--signer-workflow` and `--source-ref`), or, without `gh`, check that its
     `sha256sum` matches the `install.sh` line of `SHA256SUMS`; both are in the release. After the
     first published release, verify one archive by hand with the command above: the end-to-end
     suite checks `install.sh`'s handling of `gh` with a stand-in, never a real attestation.

   - **`LOLA_RELEASE_BASE`** is a test hook: `install.sh` downloads from it instead of
     `https://github.com/trevor-vaughan/lola-go/releases`, and says so on stderr. The `release`
     end-to-end suite points it at its HTTPS server ([testing.md](testing.md#the-suites)). The
     script still requires HTTPS and checks `SHA256SUMS`, but both come from that base, so it
     proves nothing about a base you do not trust.
