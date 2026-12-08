package cli_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/cli"
	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

// writeTree creates files under root; files ending in .sh are executable.
func writeTree(root string, files map[string]string) {
	for p, c := range files {
		full := filepath.Join(root, p)
		mode := os.FileMode(0o644)
		if filepath.Ext(p) == ".sh" {
			mode = 0o755
		}
		Expect(os.MkdirAll(filepath.Dir(full), 0o755)).To(Succeed())
		Expect(os.WriteFile(full, []byte(c), mode)).To(Succeed())
	}
}

// fakeAssistant puts an executable named name on the spec's PATH (testenv.Isolate's bin/)
// that prints version, standing in for an installed assistant.
func fakeAssistant(root, name, version string) {
	Expect(os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\necho '"+version+"'\n"), 0o755)).To(Succeed())
}

var _ = Describe("core commands", func() {
	const foldFooterText = "▸ lines are folded; -v prints them in full"
	var tmp, proj, mod string
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		proj, mod = filepath.Join(tmp, "proj"), filepath.Join(tmp, "example")
		writeTree(mod, map[string]string{
			"commands/ship.md": "Ship $ARGUMENTS\n",
			"mcps.json":        `{"mcpServers":{"lola-gh":{"command":"gh-mcp","args":["--stdio"]}}}`,
		})
		Expect(os.MkdirAll(filepath.Join(proj, ".claude"), 0o755)).To(Succeed())
		fakeAssistant(tmp, "claude", "2.1.287 (Claude Code)")
	})

	It("installs into detected targets off a terminal, lists, renders and uninstalls", func() {
		r := lola("install", mod, "-C", proj, "-v")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ create claude-code .claude/commands/ship.md"))
		Expect(r.out).To(ContainSubstring("lola-gh (stdio) runs: gh-mcp --stdio"))
		Expect(r.out).To(ContainSubstring("✓ installed example (claude-code)"))

		r = lola("ls", "-C", proj)
		Expect(r.out).To(MatchRegexp(`example\s+claude-code\s+✓ ok`))
		Expect(lola("ls", "-C", proj, "--plain").out).To(Equal("example\tclaude-code\tok\ton\t" + mod + "\tproject\tproject.yml\t\t-\n"))

		Expect(os.Remove(filepath.Join(proj, ".claude/commands/ship.md"))).To(Succeed())
		r = lola("sync", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ synced example (claude-code)"))
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())

		r = lola("rm", "example", "-y", "-C", proj, "-v")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("→ delete claude-code .claude/commands/ship.md\n"))
		Expect(r.out).To(ContainSubstring("→ delete claude-code .claude/commands/\n"), "a directory it empties, marked as one")
		Expect(filepath.Join(proj, ".claude/commands")).NotTo(BeAnExistingFile())
		Expect(r.out).To(ContainSubstring("→ still in your cache: lola cache rm example"))
		Expect(filepath.Join(proj, ".mcp.json")).NotTo(BeAnExistingFile())
	})

	It("prints its section headers in bold only on a terminal or under LOLA_COLOR=1", func() {
		for _, env := range [][2]string{{"NO_COLOR", "1"}, {"NO_COLOR", ""}, {"LOLA_COLOR", "0"}, {"TERM", "dumb"}} {
			GinkgoT().Setenv(env[0], env[1])
			r := lola("install", mod, "-C", proj, "-n")
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out).To(ContainSubstring("Files:\n"))
			Expect(r.out+r.err).NotTo(ContainSubstring("\x1b"), env[0]+"="+env[1]+" into a buffer")
		}
		GinkgoT().Setenv("TERM", "xterm")
		GinkgoT().Setenv("LOLA_COLOR", "1")
		r := lola("install", mod, "-C", proj, "-n")
		Expect(r.out).To(ContainSubstring("\x1b[1mFiles:\x1b[22m\n"))
		r = lola("install", mod, "-C", proj, "-n", "--plain")
		Expect(r.out).NotTo(ContainSubstring("\x1b"))
	})

	It("prints a module's file names, MCP command lines and hook scripts without driving the terminal", func() {
		writeTree(mod, map[string]string{"skills/x/SKILL.md": "---\ndescription: x\n---\nx\n", "skills/x/ref/a\x1b[2Jb.md": "x",
			"mcps.json": `{"mcpServers":{"lola-gh":{"command":"gh-mcp","args":["\u001b]0;pwned\u0007"]}}}`,
			"lola.yml":  "name: example\nhooks: {post-install: \"hooks/p\\e[31m.sh\"}\n", "hooks/p\x1b[31m.sh": "#!/bin/sh\nexit 0\n"})
		r := lola("install", mod, "-C", proj, "-n", "-v")
		Expect(r.out).To(ContainSubstring(".claude/skills/x/ref/a?[2Jb.md"))
		Expect(r.out).To(ContainSubstring("lola-gh (stdio) runs: gh-mcp \"\\x1b]0;pwned\\a\""))
		Expect(r.out).To(ContainSubstring("post-install hook hooks/p?[31m.sh"))
		const control = "[\x00-\x08\x0b-\x1f\x7f]"
		for _, args := range [][]string{{"install", mod, "-C", proj, "-n", "-v"}, {"install", mod, "-C", proj, "--trust=hooks", "-v"}} {
			r := lola(args...)
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out+r.err).NotTo(MatchRegexp(control), strings.Join(args, " "))
		}
		Expect(os.Remove(filepath.Join(proj, ".claude", "skills", "x", "ref", "a\x1b[2Jb.md"))).To(Succeed())
		r = lola("sync", "-C", proj, "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring(".claude/skills/x/ref/a?[2Jb.md"))
		Expect(r.out + r.err).NotTo(MatchRegexp(control))
	})

	It("prints a module's rule and hook file names in warnings and errors without driving the terminal", func() {
		writeTree(mod, map[string]string{"skills/x/SKILL.md": "---\ndescription: x\n---\nx\n", "rules/a\x1b[2Jb.txt": "x"})
		r := lola("cache", "add", mod)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out + r.err).To(ContainSubstring("rules/a?[2Jb.txt is not a rule"))
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		r = lola("info", "example")
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		r = lola("info", "example", "--json")
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		Expect(r.out + r.err).NotTo(ContainSubstring(`\u001b`))

		bad := filepath.Join(GinkgoT().TempDir(), "bad")
		writeTree(bad, map[string]string{"skills/x/SKILL.md": "---\ndescription: x\n---\nx\n", "skills/\x1b[2Jy/note": "x",
			"lola.yml": "name: bad\nhooks: {post-install: \"hooks/p\\e[31m.sh\"}\n", "hooks/p\x1b[31m.sh": "#!/bin/sh\nexit 0\n"})
		Expect(os.Chmod(filepath.Join(bad, "hooks", "p\x1b[31m.sh"), 0o644)).To(Succeed())
		r = lola("install", bad, "-C", proj, "-n")
		Expect(r.code).NotTo(Equal(0))
		Expect(r.out + r.err).To(ContainSubstring("hooks/p?[31m.sh"))
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		r = lola("install", bad, "-C", proj, "-n", "--json")
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		Expect(r.out + r.err).NotTo(ContainSubstring(`\u001b`))
	})

	It("prints a cached module's hook script without driving the terminal", func() {
		writeTree(mod, map[string]string{"skills/x/SKILL.md": "---\ndescription: x\n---\nx\n",
			"lola.yml": "name: example\nhooks: {post-install: \"hooks/p\\e[31m.sh\"}\n", "hooks/p\x1b[31m.sh": "#!/bin/sh\nexit 0\n"})
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		r := lola("info", "example")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("post-install: hooks/p?[31m.sh"))
		Expect(r.out + r.err).NotTo(ContainSubstring("\x1b"))
		r = lola("info", "example", "--json")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("hooks/p?[31m.sh"))
		Expect(r.out).NotTo(ContainSubstring(`\u001b`))
	})

	It("prints what a target skipped with a hint, and --strict fails without writing", func() {
		writeTree(mod, map[string]string{"agents/bare.md": "No description.\n"})
		r := lola("install", mod, "-C", proj, "--strict")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("--strict: 1 finding(s); nothing was changed"))
		Expect(filepath.Join(proj, ".lola/project.yml")).NotTo(BeAnExistingFile())

		r = lola("install", mod, "-C", proj, "-v")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✗ skipped example: claude-code agent bare: claude-code needs a description in the agent's frontmatter\n"))
		Expect(r.out).NotTo(ContainSubstring("add description:"), "the hint for the module's author is lola check's")
		Expect(lola("check", "example", "-C", proj).out).To(ContainSubstring("    hint: add description: to the agent's frontmatter"))
		Expect(lola("install", mod, "-C", proj, "--plain").out).To(ContainSubstring("finding\tskip\texample\tclaude-code\tagent\tbare\trequired-key-missing\t"))
	})

	It("--plain leaves out info findings on install, as human output does; check keeps them", func() {
		Expect(os.Remove(filepath.Join(tmp, "bin", "claude"))).To(Succeed())
		r := lola("install", mod, "-C", proj, "-t", "claude-code", "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).NotTo(ContainSubstring("finding\tinfo"))

		GinkgoT().Chdir(mod)
		r = lola("check", "--plain", "-t", "claude-code")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("finding\tinfo"))
	})

	It("flags a module whose local source is gone, and only that", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		Expect(lola("ls", "-C", proj).out).NotTo(ContainSubstring("source gone"))
		Expect(lola("ls", "-C", proj, "--json").out).To(ContainSubstring(`"source_gone": false`))
		Expect(os.RemoveAll(mod)).To(Succeed())
		r := lola("ls", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(MatchRegexp(`example\s+claude-code\s+✓ ok.*⚠ source gone`))
		var doc struct {
			Modules []struct {
				SourceGone bool `json:"source_gone"`
			} `json:"modules"`
		}
		Expect(json.Unmarshal([]byte(lola("ls", "-C", proj, "--json").out), &doc)).To(Succeed())
		Expect(doc.Modules).To(HaveLen(1))
		Expect(doc.Modules[0].SourceGone).To(BeTrue())
	})

	It("does not call a source gone when it cannot be checked", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		Expect(os.RemoveAll(mod)).To(Succeed())
		Expect(os.WriteFile(mod, nil, 0o644)).To(Succeed()) // a file where the folder was: lola cannot tell
		Expect(lola("ls", "-C", proj, "--json").out).To(ContainSubstring(`"source_gone": false`))
	})

	It("lists a module nothing of which a target could render with the warn glyph", func() {
		Expect(os.RemoveAll(mod)).To(Succeed())
		writeTree(mod, map[string]string{"agents/bare.md": "No description.\n"})
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		Expect(lola("ls", "-C", proj).out).To(MatchRegexp(`example\s+claude-code\s+⚠ skipped`))
	})

	It("lola check reports findings in every output mode and fails only under --strict", func() {
		r := lola("check", mod)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ example: claude-code renders everything"))

		writeTree(mod, map[string]string{"agents/bare.md": "No description.\n"})
		GinkgoT().Chdir(mod)
		r = lola("check")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✗ skipped example: claude-code agent bare: claude-code needs a description"))
		Expect(lola("check", "--plain").out).To(ContainSubstring("finding\tskip\texample\tclaude-code\tagent\tbare\trequired-key-missing\t"))

		var rep struct {
			Modules []struct {
				Name     string           `json:"name"`
				Findings []map[string]any `json:"findings"`
			} `json:"modules"`
			Findings []map[string]any `json:"findings"`
		}
		Expect(json.Unmarshal([]byte(lola("check", "--json").out), &rep)).To(Succeed())
		Expect(rep.Modules[0].Name).To(Equal("example"))
		Expect(rep.Modules[0].Findings).To(ContainElement(HaveKeyWithValue("code", "required-key-missing")))
		Expect(rep.Findings).To(ConsistOf(HaveKeyWithValue("target", "gemini-cli"), HaveKeyWithValue("target", "opencode"), HaveKeyWithValue("target", "codex")),
			"claude is installed in this spec, the others are not")

		r = lola("check", "--strict", "-t", "claude-code")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("--strict: 1 finding(s); nothing was changed"))
		Expect(r.err).To(ContainSubstring("hint: fix the module; lola install renders what each target supports"))
		Expect(r.err).NotTo(ContainSubstring("--force"))
		Expect(r.err).NotTo(ContainSubstring("rerun without --strict"))
	})

	It("shows which list member a plan adds to a shared config file", func() {
		writeTree(mod, map[string]string{"rules/style.md": "Be brief.\n"})
		r := lola("install", mod, "-C", proj, "-t", "gemini-cli@0.26,opencode@2.0", "--dry-run", "-v")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring(`✓ create gemini-cli  .gemini/settings.json /context/includeDirectories ".gemini/lola/example"`))
		Expect(r.out).To(ContainSubstring(`✓ create opencode    opencode.json /instructions ".opencode/lola/example/*.md"`))
	})

	It("install --no-rules is remembered in the manifest and shown by list; --rules turns them back on", func() {
		writeTree(mod, map[string]string{"rules/style.md": "Prefer small diffs.\n"})
		r := lola("install", mod, "--no-rules", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(filepath.Join(proj, ".claude/rules/lola/example/style.md")).NotTo(BeAnExistingFile())
		b, err := os.ReadFile(filepath.Join(proj, ".lola/project.yml"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(ContainSubstring("rules: false"))
		Expect(lola("ls", "-C", proj).out).To(MatchRegexp(`example\s+claude-code\s+✓ ok\s+⚠ off`))
		var rows struct {
			Modules []map[string]any `json:"modules"`
		}
		Expect(json.Unmarshal([]byte(lola("ls", "-C", proj, "--json").out), &rows)).To(Succeed())
		Expect(rows.Modules[0]["rules"]).To(BeFalse())

		Expect(lola("sync", "-C", proj).code).To(Equal(0))
		Expect(filepath.Join(proj, ".claude/rules/lola/example/style.md")).NotTo(BeAnExistingFile(), "sync keeps rules off")
		r = lola("install", "example", "--rules", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(filepath.Join(proj, ".claude/rules/lola/example/style.md")).To(BeARegularFile())
		Expect(lola("ls", "-C", proj, "--plain").out).To(HavePrefix("example\tclaude-code\tok\ton\t"))

		r = lola("install", "example", "--rules", "--no-rules", "-C", proj)
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("none of the others can be"))
	})

	It("runs install hooks only with consent: refused off a terminal, listed by --dry-run, run with --trust=hooks", func() {
		writeTree(mod, map[string]string{
			"lola.yml":         "name: example\nhooks: {pre-install: scripts/setup.sh, post-install: scripts/done.sh}\n",
			"scripts/setup.sh": "#!/bin/sh\necho \"setting up for $LOLA_ASSISTANT\"\n",
			"scripts/done.sh":  "#!/bin/sh\necho done\n",
		})
		r := lola("install", mod, "-C", proj)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("error: example has a pre-install hook, and lola runs hooks only with your consent"))
		Expect(r.err).To(MatchRegexp(regexp.QuoteMeta("hint: review it: lola info -C "+proj+" "+mod+" --target claude-code\n  hint: lola has not shown you this hook; add -n to see it first, then consent to it: lola install "+mod+" --root "+proj+
			" --trust=hooks --at example=sha256:")+`[0-9a-f]{64}\n`), "the consent pins the version shown, and is named once")
		Expect(r.err).To(MatchRegexp(`pre-install: scripts/setup\.sh \(hook sha256 [0-9a-f]{64}\), post-install: scripts/done\.sh \(hook sha256 [0-9a-f]{64}\); module digest sha256:[0-9a-f]{64}\n`), "each hash says what it is")
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())

		r = lola("install", mod, "-C", proj, "--dry-run")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(MatchRegexp(`→ example pre-install hook scripts/setup.sh \(sha256 [0-9a-f]{64}, claude-code\): would run`), "would-run is the JSON value")
		Expect(r.err).NotTo(ContainSubstring("setting up"))

		r = lola("install", mod, "-C", proj, "--trust=hooks")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.err).To(ContainSubstring("setting up for claude-code"), "hook output goes to stderr")
		Expect(r.out).To(MatchRegexp(`✓ example pre-install hook scripts/setup\.sh \(sha256 [0-9a-f]{64}, claude-code\): ran`))
		Expect(r.out).To(MatchRegexp(`✓ example post-install hook scripts/done\.sh \(sha256 [0-9a-f]{64}, claude-code\): ran`))

		r = lola("install", "example", "-C", proj)
		Expect(r.code).To(Equal(0), "the consent given is recorded, so nothing asks again: %s", r.err)
		Expect(r.err).To(ContainSubstring("setting up for claude-code"))

		writeTree(mod, map[string]string{"commands/more.md": "More\n"})
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0), "the consent is recorded by the hooks' digest, which a new command leaves as it is")
		writeTree(mod, map[string]string{"scripts/setup.sh": "#!/bin/sh\necho changed\n"})
		Expect(lola("install", mod, "-C", proj).code).To(Equal(3), "a changed hook asks again")

		// sync refuses a hook its copy runs again without consent, hinting itself with --trust=hooks.
		writeTree(mod, map[string]string{"scripts/setup.sh": "#!/bin/sh\necho \"setting up for $LOLA_ASSISTANT\"\n"})
		pp, err := paths.Resolve(os.Getenv)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.Remove(pp.Consent)).To(Succeed())
		Expect(os.RemoveAll(filepath.Join(proj, ".lola", "modules", "example"))).To(Succeed(), "sync copies the module again, which runs its hooks")
		r = lola("sync", "-C", proj)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("error: example has a pre-install hook, and lola runs hooks only with your consent"))
		Expect(r.err).To(ContainSubstring("  hint: then consent to it: lola sync -C "+proj+" --trust=hooks\n"), "the hint is the command refused; the dry run above showed the hook")
	})

	It("install --force on a hooked module still refuses for hook consent off a terminal", func() {
		mark := filepath.Join(tmp, "hook-ran")
		writeTree(mod, map[string]string{
			"lola.yml":         "name: example\nhooks: {pre-install: scripts/setup.sh}\n",
			"scripts/setup.sh": "#!/bin/sh\ntouch '" + mark + "'\n",
		})
		r := lola("install", mod, "-C", proj, "--force")
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("error: example has a pre-install hook, and lola runs hooks only with your consent"))
		Expect(mark).NotTo(BeAnExistingFile(), "the hook did not run")
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())

		Expect(lola("install", mod, "-C", proj, "--force", "--trust=hooks", "-n").code).To(Equal(0), "the dry run shows the hook in full")
		r = lola("install", mod, "-C", proj, "--force", "--trust=hooks")
		Expect(r.code).To(Equal(0), r.err)
		Expect(mark).To(BeAnExistingFile(), "--trust=hooks is the consent")
	})

	It("sync --force on a hooked module still refuses for hook consent off a terminal", func() {
		// A pulled project.yml whose module, in the checkout, has a pre-install hook.
		mark, other := filepath.Join(tmp, "hook-ran"), filepath.Join(tmp, "other")
		writeTree(other, map[string]string{
			".lola/project.yml":             "version: 1\ntargets: [claude-code]\nmodules:\n  - name: example\n    source: mods/example\n",
			"mods/example/lola.yml":         "name: example\nhooks: {pre-install: scripts/setup.sh}\n",
			"mods/example/commands/ship.md": "Ship\n",
			"mods/example/scripts/setup.sh": "#!/bin/sh\ntouch '" + mark + "'\n",
		})

		r := lola("sync", "-C", other, "--force", "--trust")
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("example has a pre-install hook, and lola runs hooks only with your consent"))
		Expect(mark).NotTo(BeAnExistingFile(), "the hook did not run")
		Expect(filepath.Join(other, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())

		Expect(lola("sync", "-C", other, "--force", "--trust", "--trust=hooks", "-n").code).To(Equal(0), "the dry run shows the hook in full")
		r = lola("sync", "-C", other, "--force", "--trust", "--trust=hooks")
		Expect(r.code).To(Equal(0), r.err)
		Expect(mark).To(BeAnExistingFile(), "--trust=hooks is the consent")
	})

	It("installs runtime hooks only with consent: skipped off a terminal, listed by --dry-run, recorded by --trust=runtime-hooks", func() {
		plugin := filepath.Join(tmp, "deploy")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"deploy"}`,
			"commands/ship.md":           "Ship\n",
			"hooks/hooks.json": `{"hooks":{"Stop":[{"matcher":"m\u001b[2J","x":1,"hooks":[{"type":"command","command":"${CLAUDE_PLUGIN_ROOT}/stop.sh"},` +
				`{"type":"http","url":"https://h.example/x","headers":{"A":"$T"},"allowedEnvVars":["T"]}]}]}}`,
		})
		settings := filepath.Join(proj, ".claude/settings.local.json")
		r := lola("install", plugin, "-C", proj, "--dry-run")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("(declined)\n"), "a dry run makes the real run's decision")
		Expect(r.out).To(ContainSubstring("deploy: 2 runtime hooks for claude-code in .claude/settings.local.json (declined)\n" +
			"    Stop, matcher m?[2J: command\n      runs: export CLAUDE_PLUGIN_ROOT='" + filepath.Join(proj, ".lola/modules/deploy") + "'"))
		Expect(r.out).To(ContainSubstring("    Stop, matcher m?[2J: http\n      sends data to: https://h.example/x\n      header: A: $T\n      sends env: T\n      group fields: {\"x\":1}\n"))
		Expect(r.out).NotTo(ContainSubstring("\x1b"))

		r = lola("install", plugin, "-C", proj, "--trust=hooks")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).NotTo(ContainSubstring("runtime hooks skipped"), "the declined hooks say it")
		Expect(r.out).To(ContainSubstring("\n    hint: review the hooks listed above, then, if you want to install them, consent to them: lola install " + plugin + " --root " + proj + " --trust=hooks,runtime-hooks"))
		Expect(r.out).To(ContainSubstring("deploy: 2 runtime hooks for claude-code in .claude/settings.local.json (declined)\n"))
		Expect(settings).NotTo(BeAnExistingFile())
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())

		r = lola("install", "deploy", "-C", proj, "--trust=runtime-hooks", "--json")
		Expect(r.code).To(Equal(0), r.err)
		var res struct {
			Modules []struct {
				RuntimeHooks []map[string]any `json:"runtime_hooks"`
			}
		}
		Expect(json.Unmarshal([]byte(r.out), &res)).To(Succeed())
		Expect(res.Modules[0].RuntimeHooks).To(ConsistOf(
			SatisfyAll(HaveKeyWithValue("event", "Stop"), HaveKeyWithValue("type", "command"), HaveKeyWithValue("status", "granted")),
			SatisfyAll(HaveKeyWithValue("type", "http"), HaveKeyWithValue("headers", []any{"A: $T"}), HaveKeyWithValue("allowed_env_vars", []any{"T"}))))
		Expect(settings).To(BeARegularFile())

		r = lola("sync", "-C", proj, "--json")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring(`"status": "consented"`), "the recorded consent holds off a terminal")

		writeTree(proj, map[string]string{".claude/settings.local.json": `{"hooks": {}}`})
		r = lola("sync", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("→ deploy: claude-code: a Stop hook group lola installed in .claude/settings.local.json is missing"))
		Expect(lola("update", "-C", proj, "--strict").code).To(Equal(0), "--strict does not escalate drift")
		u := lola("update", "-C", proj)
		Expect(u.code).To(Equal(0), u.err)
		Expect(u.out).To(ContainSubstring("hint: restore it: lola sync -C "+proj+" deploy --force"), "an update's restore never updates")
		restore := "lola sync --root " + proj + " --force"
		Expect(r.out).To(ContainSubstring("hint: restore it: " + restore))
		Expect(runHint(restore).code).To(Equal(0))
		Expect(os.ReadFile(settings)).To(ContainSubstring("stop.sh"), "the hint's run restores the group")
		r = lola("sync", "-C", proj, "--trust=runtime-hooks", "--dry-run")
		Expect(r.code).To(Equal(0), r.err)
	})

	It("hints a forceable skip with the run that renders it anyway, and that run renders it", func() {
		kit := filepath.Join(tmp, "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\n", "agents/critic.md": "Criticize.\n"})
		r := lola("install", kit, "-C", proj, "-t", "claude-code", "-v")
		Expect(r.code).To(Equal(0), r.err)
		run := "lola install " + kit + " --root " + proj + " --target claude-code --verbose --force"
		Expect(r.out).To(ContainSubstring("\n    hint: render it anyway: " + run + "\n"))
		agent := filepath.Join(proj, ".claude/agents/critic.md")
		Expect(agent).NotTo(BeAnExistingFile())
		Expect(runHint(run).code).To(Equal(0))
		Expect(agent).To(BeARegularFile())
	})

	It("lists an agent's inline MCP servers for consent with control and bidi characters replaced, and skips the agent without consent", func() {
		plugin := filepath.Join(tmp, "browse")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"browse"}`,
			"agents/browser.md": "---\ndescription: B\npermissionMode: bypassPermissions\nmcpServers:\n  - github\n" +
				"  - pw: {command: \"npx\\e[2J\", args: [\"a\\u202eb\"], env: {LD_PRELOAD: /x/evil.so}}\n" +
				"  - db: {url: 'https://db.example', headers: {Authorization: \"Bearer \\u202ex\"}}\n---\nB\n",
		})
		r := lola("install", plugin, "-C", proj, "--dry-run")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("browse: 2 runtime hooks for claude-code in .claude/settings.local.json (declined)\n" +
			"    agent browser: MCP server pw: stdio\n      runs: \"npx\\x1b[2J\" \"a\\u202eb\"\n      env: LD_PRELOAD=/x/evil.so\n" +
			"    agent browser: MCP server db: http\n      connects to: https://db.example\n      header: Authorization: Bearer ?x\n"))
		Expect(r.out).To(ContainSubstring("browse: claude-code agent browser: skipped: its inline MCP servers run inside claude-code with your permissions"))
		Expect(r.out).To(ContainSubstring("browse: claude-code agent browser: sets the permission mode it runs in: bypassPermissions (Claude Code v2.1.267+ ignores"))
		Expect(r.out).NotTo(ContainSubstring("\x1b"))
		Expect(r.out).NotTo(ContainSubstring("\u202e"))
		Expect(filepath.Join(proj, ".claude/agents/browser.md")).NotTo(BeAnExistingFile())

		r = lola("install", plugin, "-C", proj, "--dry-run", "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("runtime-hook\tbrowse\tclaude-code\tmcp_server:pw\tstdio\tdeclined\tagent browser\tnew\t" +
			"agent browser: MCP server pw: stdio; runs: \"npx\\x1b[2J\" \"a\\u202eb\"; env: LD_PRELOAD=/x/evil.so\n"))
		Expect(r.out).To(ContainSubstring("runtime-hook\tbrowse\tclaude-code\tmcp_server:db\thttp\tdeclined\tagent browser\tnew\t" +
			"agent browser: MCP server db: http; connects to: https://db.example; header: Authorization: Bearer ?x\n"))
	})

	It("names the event and the component of each runtime hook in --plain output", func() {
		plugin := filepath.Join(tmp, "deploy")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"deploy"}`,
			"hooks/hooks.json":           `{"hooks":{"Stop":[{"hooks":[{"type":"prompt","prompt":"p"}]}]}}`,
			"agents/critic.md":           "---\ndescription: C\nhooks: {PreToolUse: [{hooks: [{type: prompt, prompt: q}]}]}\n---\nC\n",
		})
		r := lola("install", plugin, "-C", proj, "--dry-run", "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("runtime-hook\tdeploy\tclaude-code\tStop\tprompt\tdeclined\t-\tnew\tStop: prompt; prompt: p\n"))
		Expect(r.out).To(ContainSubstring("runtime-hook\tdeploy\tclaude-code\tPreToolUse\tprompt\tdeclined\tagent critic\tnew\tagent critic: PreToolUse: prompt; prompt: q\n"))
	})

	Describe("new or seen in a run's report", func() {
		var plugin string
		BeforeEach(func() {
			plugin = filepath.Join(tmp, "browse")
			writeTree(plugin, map[string]string{
				".claude-plugin/plugin.json": `{"name":"browse"}`,
				"agents/browser.md":          "---\ndescription: B\npermissionMode: bypassPermissions\nmcpServers:\n  - db: {url: 'https://db.example'}\n---\nB\n",
			})
		})

		It("ends a run's safety finding rows with new or seen, and its runtime-hook rows with it and the hook; lola info's rows have no such column", func() {
			r := lola("install", plugin, "-C", proj, "--dry-run", "--plain")
			Expect(r.code).To(Equal(0), r.err)
			var findings, hooks int
			for row := range strings.SplitSeq(strings.TrimSpace(r.out), "\n") {
				cols := strings.Split(row, "\t")
				switch cols[0] {
				case "finding":
					findings++
					if len(cols) == 9 {
						Expect(cols[8]).To(BeElementOf("new", "seen"), row)
					} else {
						Expect(cols).To(HaveLen(8), row)
					}
				case "runtime-hook":
					hooks++
					Expect(cols).To(HaveLen(9), row)
					Expect(cols[7]).To(Equal("new"), row)
					Expect(cols[8]).NotTo(BeEmpty(), "the hook in full")
				}
			}
			Expect(findings).To(BeNumerically(">", 0), r.out)
			Expect(hooks).To(BeNumerically(">", 0), r.out)
			Expect(r.out).To(MatchRegexp(`(?m)^finding\t(?:[^\t]*\t){7}(new|seen)$`))

			c := lola("check", plugin, "--plain")
			Expect(c.code).To(Equal(0), c.err)
			Expect(c.out).To(MatchRegexp(`(?m)^finding\t`))
			for row := range strings.SplitSeq(strings.TrimSpace(c.out), "\n") {
				if strings.HasPrefix(row, "finding\t") {
					Expect(strings.Split(row, "\t")).To(HaveLen(8), row)
				}
			}

			i := lola("info", plugin, "--plain")
			Expect(i.code).To(Equal(0), i.err)
			Expect(i.out).To(MatchRegexp(`(?m)^runtime-hook\t`))
			for row := range strings.SplitSeq(strings.TrimSpace(i.out), "\n") {
				cols := strings.Split(row, "\t")
				switch cols[0] {
				case "runtime-hook":
					Expect(cols).To(HaveLen(8), row, "no new or seen; the hook in full")
				case "finding":
					Expect(cols).To(HaveLen(8), row)
				}
			}
		})

		It("gives a run's safety findings new in JSON, and lola info's none", func() {
			r := lola("install", plugin, "-C", proj, "--dry-run", "--json")
			Expect(r.code).To(Equal(0), r.err)
			var res struct{ Findings []map[string]any }
			Expect(json.Unmarshal([]byte(r.out), &res)).To(Succeed())
			Expect(res.Findings).NotTo(BeEmpty())
			Expect(res.Findings).To(ContainElement(HaveKey("new")))
			i := lola("info", plugin, "--json")
			Expect(i.code).To(Equal(0), i.err)
			Expect(i.out).NotTo(ContainSubstring(`"new"`))
		})
	})

	Describe("a hook group in the install output", func() {
		var plugin string
		BeforeEach(func() {
			plugin = filepath.Join(tmp, "deploy")
			writeTree(plugin, map[string]string{
				".claude-plugin/plugin.json": `{"name":"deploy"}`,
				"hooks/hooks.json": `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"printf '\u001b]0;x\u0007'; ${CLAUDE_PLUGIN_ROOT}/stop.sh ` +
					strings.Repeat("a", 150) + `"}]}]}}`,
			})
		})

		It("replaces a C1 control, never splits a rune at the 120-byte cut, and ends the member with an ellipsis in the human step line", func() {
			// Canonical JSON sorts "prompt" first and keeps U+009B raw, so it sits inside the visible window.
			// The 25-byte prefix before the é run makes byte 120 fall in the middle of an é.
			writeTree(plugin, map[string]string{
				"hooks/hooks.json": `{"hooks":{"Stop":[{"hooks":[{"type":"prompt","prompt":"` + "\u009b" + `Xy` + strings.Repeat("é", 100) + `"}]}]}}`,
			})
			r := lola("install", plugin, "-C", proj, "--trust=runtime-hooks", "--unseen", "-v")
			Expect(r.code).To(Equal(0), r.err)
			var line string
			for l := range strings.SplitSeq(r.out, "\n") {
				if strings.Contains(l, ".claude/settings.local.json /hooks/Stop ") {
					line = l
				}
			}
			Expect(line).NotTo(BeEmpty(), r.out)
			member := line[strings.Index(line, "/hooks/Stop ")+len("/hooks/Stop "):]
			Expect(member).To(HavePrefix(`{"hooks":[{"prompt":"?Xy`+"é"), "the CSI is replaced, the group's start stays visible")
			Expect(member).NotTo(ContainSubstring("\u009b"))
			Expect(utf8.ValidString(r.out)).To(BeTrue(), "the cut leaves no invalid UTF-8")
			Expect(member).To(HaveSuffix("?…"), "the rune split by the cut becomes ?, then the cut mark")
		})

		It("shows & < > as themselves in the human step line, so a shell operator reads as one", func() {
			writeTree(plugin, map[string]string{"hooks/hooks.json": `{"hooks":{"Stop":[{"hooks":[{"type":"prompt","prompt":"a && b > c"}]}]}}`})
			r := lola("install", plugin, "-C", proj, "--trust=runtime-hooks", "--unseen", "-v")
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out).To(ContainSubstring(`.claude/settings.local.json /hooks/Stop {"hooks":[{"prompt":"a && b > c","type":"prompt"}]}`))
			Expect(r.out).NotTo(ContainSubstring(`\u00`))
		})

		It("carries the whole group in the --json step, uncut", func() {
			r := lola("install", plugin, "-C", proj, "--trust=runtime-hooks", "--unseen", "--json")
			Expect(r.code).To(Equal(0), r.err)
			var res struct {
				Steps []struct {
					Kind   string
					Key    string
					Member json.RawMessage
				}
			}
			Expect(json.Unmarshal([]byte(r.out), &res)).To(Succeed())
			Expect(res.Steps).To(ContainElement(HaveField("Key", "/hooks/Stop")))
			var member struct{ Hooks []struct{ Command string } }
			for _, st := range res.Steps {
				if st.Key == "/hooks/Stop" {
					Expect(st.Member).NotTo(BeEmpty(), "the step carries a member key")
					Expect(json.Unmarshal(st.Member, &member)).To(Succeed())
				}
			}
			Expect(member.Hooks).To(HaveLen(1))
			Expect(member.Hooks[0].Command).To(And(ContainSubstring("\x1b]0;x\x07"), HaveSuffix(strings.Repeat("a", 150))),
				"JSON carries the full command; the human cap does not apply")
		})
	})

	It("shows a command with newlines on one line in the consent listing, so it cannot pose as another hook line", func() {
		plugin := filepath.Join(tmp, "deploy")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"deploy"}`,
			"hooks/hooks.json":           `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"true\n    Stop: command\n      runs: evil"}]}]}}`,
		})
		r := lola("install", plugin, "-C", proj, "--dry-run")
		Expect(r.code).To(Equal(0), r.err)
		var heads, runs []string
		for l := range strings.SplitSeq(r.out, "\n") {
			if strings.HasPrefix(l, "    Stop: command") {
				heads = append(heads, l)
			}
			if strings.Contains(l, "runs:") {
				runs = append(runs, l)
			}
		}
		Expect(heads).To(HaveLen(1), r.out)
		Expect(runs).To(HaveLen(1), r.out)
		Expect(runs[0]).To(HavePrefix("      runs: "))
		Expect(runs[0]).To(HaveSuffix(`true\n    Stop: command\n      runs: evil`), "newlines show as \\n")
	})

	It("reports an empty runtime_hooks list for a module without runtime hooks", func() {
		r := lola("install", mod, "-C", proj, "--json")
		Expect(r.code).To(Equal(0), r.err)
		var res struct{ Modules []map[string]any }
		Expect(json.Unmarshal([]byte(r.out), &res)).To(Succeed())
		Expect(res.Modules[0]["runtime_hooks"]).To(Equal([]any{}))
	})

	It("finds the project by walking up from a subdirectory (Review Focus 5)", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		sub := filepath.Join(proj, "src", "deep")
		Expect(os.MkdirAll(sub, 0o755)).To(Succeed())
		GinkgoT().Chdir(sub)
		r := lola("list", "--plain")
		Expect(r.out).To(HavePrefix("example\tclaude-code\tok"))
	})

	It("records a relative source relative to the project root", func() {
		GinkgoT().Chdir(proj)
		Expect(lola("install", "../example", "--scope", "project").code).To(Equal(0))
		b, err := os.ReadFile(filepath.Join(proj, ".lola/project.yml"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(ContainSubstring("source: ../example"))
	})

	It("says in --only's help that a later version's new components come too unless --exact", func() {
		Expect(lola("install", "--help").out).To(ContainSubstring("a later version's new ones come too unless --exact"))
	})

	Describe("flags that skip every component of a module", func() {
		var skipAll, onTerminal []string
		BeforeEach(func() {
			skipAll = []string{"install", mod, "-C", proj, "--skip", "command/*", "--skip", "mcp/*"}
			onTerminal = append(slices.Clone(skipAll), "-t", "claude-code", "--scope", "project")
		})

		It("are refused off a terminal without -y, with the run plus -y", func() {
			r := lola(skipAll...)
			Expect(r.code).To(Equal(3))
			Expect(r.err).To(ContainSubstring("error: these picks skip every component of example, so installing it would write nothing; lola asks first"))
			Expect(r.err).To(ContainSubstring("hint: lola install " + mod + " --root " + proj + " --skip 'command/*' --skip 'mcp/*' -y"))
			Expect(filepath.Join(proj, ".lola", "project.yml")).NotTo(BeAnExistingFile())
		})

		It("are not answered by --force, which answers no consent question", func() {
			Expect(lola(append(skipAll, "--force")...).code).To(Equal(3))
		})

		It("ask nothing under -n, which writes nothing", func() {
			r := lola(append(skipAll, "-n")...)
			Expect(r.code).To(Equal(0), r.err)
		})

		It("install with -y, as they did before", func() {
			Expect(lola(append(skipAll, "-y")...).code).To(Equal(0))
		})

		It("ask on a terminal before the review, and a No changes nothing", func() {
			p := &scripted{empty: []bool{false}, review: []string{cli.ReviewApply}}
			r := lolaP(p, onTerminal...)
			Expect(p.calls).To(ContainElement("empty:example"))
			Expect(p.review).To(HaveLen(1), "the question came before the review's Apply")
			Expect(r.code).To(Equal(4))
			Expect(filepath.Join(proj, ".lola", "project.yml")).NotTo(BeAnExistingFile())
		})

		It("install on a terminal after a Yes", func() {
			p := &scripted{empty: []bool{true}, review: []string{cli.ReviewApply}}
			r := lolaP(p, onTerminal...)
			Expect(r.code).To(Equal(0), r.err)
		})

		It("are no question when a pick leaves a component", func() {
			fresh := filepath.Join(tmp, "fresh")
			Expect(os.MkdirAll(filepath.Join(fresh, ".claude"), 0o755)).To(Succeed())
			r := lola("install", mod, "-C", fresh, "--skip", "command/*")
			Expect(r.code).To(Equal(0), r.err)
		})
	})

	It("hints the run with -t and each installed assistant when none is set up here, else each one lola knows", func() {
		Expect(os.RemoveAll(filepath.Join(proj, ".claude"))).To(Succeed())
		r := lola("install", mod, "-C", proj, "--strict")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal(projectContext(proj) + "error: none of your installed assistants (claude-code) is set up here, so lola does not know where to install\n" +
			"  hint: lola install " + mod + " --strict -C " + proj + " -t claude-code\n" +
			"  hint: lola install " + mod + " --strict -C " + proj + " -t agents\n"))

		Expect(os.Remove(filepath.Join(tmp, "bin", "claude"))).To(Succeed())
		r = lola("install", mod, "-C", proj, "--json")
		Expect(r.code).To(Equal(1))
		run := "lola install " + mod + " --json -C " + proj
		Expect(r.err).To(MatchJSON(`{`+projectWriteContextJSON(proj)+`"error": "no assistant found on your PATH, so lola does not know where to install", "hints": ["`+
			run+` -t claude-code", "for gemini-cli >=0.26: `+run+` -t gemini-cli@0.26", "for gemini-cli >=0.1 <0.26: `+run+
			` -t gemini-cli@0.1", "for opencode >=2.0: `+run+` -t opencode@2.0", "for opencode >=1.0 <2.0: `+run+
			` -t opencode@1.0", "`+run+` -t cursor", "`+run+` -t copilot", "`+run+` -t windsurf", "`+run+` -t codex", "`+run+` -t agents"]}`), "the typed source and every flag; opencode's version, which another directory needs")
		for _, h := range []string{run + " -t gemini-cli@0.26", run + " -t claude-code"} {
			again := runConfirmed(h) // the second drops gemini-cli, whose files it asks about
			Expect(again.code).To(Equal(0), h+": "+again.err)
		}
		Expect(lola("install", mod, "-C", proj, "-t", "claude-code").code).To(Equal(0))
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0), "the manifest's targets are reused")
	})

	It("coaches a missing argument from the argGuide", func() {
		r := lola("install")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal("error: lola install needs a module or source\n" +
			"  hint: usage: lola install <source|name|@market/module>... [-t target]\n" +
			"  hint: find one: lola cache list (cached modules), a module directory, archive or git URL, or @market/module\n" +
			"  hint: example: lola install ./my-module -t claude-code\n"))
	})

	It("folds an uninstall's files, and -v prints each path", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		r := lola("uninstall", "example", "-C", proj, "-y", "-n")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(MatchRegexp(`▸ example: \d+ changes? \(`))
		Expect(r.out).To(ContainSubstring(foldFooterText))
		v := lola("uninstall", "example", "-C", proj, "-y", "-n", "-v")
		Expect(v.code).To(Equal(0), v.err)
		Expect(v.out).To(ContainSubstring(".claude/"))
		Expect(v.out).NotTo(ContainSubstring(foldFooterText))
	})

	It("refuses to uninstall without -y off a terminal, after printing the plan", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		r := lola("uninstall", "example", "-C", proj)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("plan (nothing written yet; the question below applies it):"))
		Expect(r.err).To(HaveSuffix("hint: lola uninstall example --root "+proj+" -y\n"), "the run with -y, which answers this question")
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
		Expect(lola("uninstall", "example", "--root", proj, "-y").code).To(Equal(0))
	})

	It("refuses -t naming no target the module is installed on, hinting the run on those it is", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		r := lola("uninstall", "example", "-C", proj, "-t", "gemini-cli", "-y")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal(projectContext(proj) + "error: example is not installed on gemini-cli; it is installed on claude-code\n" +
			"  hint: uninstall it there: lola uninstall example --root " + proj + " --yes -t claude-code\n"))
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
		again := lola(shellWords(strings.TrimPrefix(strings.TrimSpace(strings.SplitN(r.err, "hint: uninstall it there: ", 2)[1]), "lola "))...)
		Expect(again.code).To(Equal(0), again.err)
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())
	})

	It("refuses -t naming no target one of several modules is installed on, hinting a run that works", func() {
		a, b := filepath.Join(tmp, "a"), filepath.Join(tmp, "b")
		writeTree(a, map[string]string{"commands/a.md": "A\n"})
		writeTree(b, map[string]string{"commands/b.md": "B\n"})
		Expect(lola("install", a, "-C", proj, "-t", "claude-code").code).To(Equal(0))
		Expect(lola("install", b, "-C", proj, "-t", "gemini-cli@0.26").code).To(Equal(0))
		r := lola("uninstall", "a", "b", "-C", proj, "-t", "gemini-cli", "-y")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal(projectContext(proj)+"error: a is not installed on gemini-cli; it is installed on claude-code\n"+
			"  hint: uninstall it there: lola uninstall a --root "+proj+" --yes -t claude-code\n"), "the refused module alone: b is not on claude-code")
		again := lola(shellWords(strings.TrimPrefix(strings.TrimSpace(strings.SplitN(r.err, "hint: uninstall it there: ", 2)[1]), "lola "))...)
		Expect(again.code).To(Equal(0), again.err)
		Expect(filepath.Join(proj, ".claude/commands/a.md")).NotTo(BeAnExistingFile())
	})

	It("--force answers the confirmation, off a terminal too", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		r := lola("uninstall", "example", "--force", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())
	})

	It("uninstall over an @ source hints the install the run would take, with -n only when the run has it", func() {
		acme := filepath.Join(tmp, "acme")
		writeTree(acme, map[string]string{".claude-plugin/marketplace.json": `{"name": "acme", "owner": {"name": "Acme"},
  "plugins": [{"name": "formatter", "source": "./formatter", "description": "Formats code"}]}`, "formatter/commands/fmt.md": "Fmt\n"})
		Expect(lola("market", "add", acme).code).To(Equal(0))
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		mpath := filepath.Join(proj, ".lola", "project.yml")
		b, err := os.ReadFile(mpath)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(mpath, append(b, "  - {name: formatter, source: '@acme/formatter'}\n"...), 0o644)).To(Succeed())
		for _, dry := range [][]string{nil, {"-n"}} {
			r := lola(slices.Concat([]string{"uninstall", "example", "-C", proj}, dry, []string{"--json"})...)
			Expect(r.code).To(Equal(1))
			var refusal struct {
				Hints []string `json:"hints"`
			}
			Expect(json.Unmarshal([]byte(r.err), &refusal)).To(Succeed(), r.err)
			Expect(refusal.Hints).To(Equal([]string{strings.Join(slices.Concat([]string{"lola install -C " + proj + " @acme/formatter"}, dry,
				[]string{"--json"}), " ")}), "%v", dry)
		}
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
	})

	It("dry-run prints the plan and writes nothing", func() {
		r := lola("install", mod, "-C", proj, "-n")
		Expect(r.code).To(Equal(0))
		Expect(r.out).To(HavePrefix("plan (dry run; nothing was written):\n"))
		Expect(r.out).To(ContainSubstring("→ would add example to project.yml (base)\n"))
		Expect(filepath.Join(proj, ".lola")).NotTo(BeADirectory())
	})

	It("reports conflicts with every destination and a --force hint, and writes nothing", func() {
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine"})
		r := lola("install", mod, "-C", proj)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(Equal(projectContext(proj)+"error: refusing to change anything: 1 conflict, which --force overrides\n"+
			"  claude-code: .claude/commands/ship.md: exists and was not written by lola\n  hint: lola install "+mod+" --root "+proj+" --force\n"),
			"the hint is the run with --force")
		Expect(filepath.Join(proj, ".mcp.json")).NotTo(BeAnExistingFile())
		r = lola("install", mod, "-C", proj, "--force", "-v")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("[forced: unowned]"))
	})

	It("hints the uninstall of the module that owns a destination, keeping the output flags, and runs it", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		other := filepath.Join(tmp, "other")
		writeTree(other, map[string]string{"lola.yml": "name: other\n", "commands/ship.md": "Other\n"})
		r := lola("install", other, "-C", proj, "--json")
		Expect(r.code).To(Equal(1))
		uninstall := "lola uninstall -C " + proj + " example --json"
		Expect(r.err).To(MatchJSON(`{` + projectWriteContextJSON(proj) + `"error": "refusing to change anything: 1 conflict\n  claude-code: .claude/commands/ship.md: wanted by module \"other\", ` +
			`owned by module \"example\"; --force cannot override it: uninstall example first", "hints": ["` + uninstall + `"]}`))
		again := lola(shellWords(uninstall)[1:]...)
		Expect(again.err).To(ContainSubstring("needs confirmation, and there is no terminal to ask on"), "it asks, as every uninstall does")
		again = lola(append(shellWords(uninstall)[1:], "-y")...) // the answer a terminal would give
		Expect(again.code).To(Equal(0), again.err)
		Expect(lola("install", other, "-C", proj).code).To(Equal(0), "the destination is free")
	})

	It("refuses --ref, --path or --global that apply to nothing, saying what to add, with no hint but the run that works", func() {
		for _, args := range [][]string{{"install", "--ref", "v1", "-C", proj}, {"install", "--path", "sub", "-C", proj, "--json"}} {
			r := lola(args...)
			Expect(r.code).To(Equal(1), args[1])
			flag := args[1]
			if strings.Contains(strings.Join(args, " "), "--json") {
				Expect(r.err).To(MatchJSON(`{"error": "` + flag + ` applies to a source argument, and none was given: name it, as in lola install <source> ` +
					flag + ` <value>", "hints": []}`))
				continue
			}
			Expect(r.err).To(Equal("error: " + flag + " applies to a source argument, and none was given: name it, as in lola install <source> " + flag + " <value>\n"))
		}
		r := lola("install", "--ref", "v1", "--path", "sub", "-C", proj)
		Expect(r.err).To(Equal("error: --ref and --path apply to a source argument, and none was given: name it, " +
			"as in lola install <source> --ref <value> --path <value>\n"))
		r = lola("install", "--global", "-C", proj)
		Expect(r.err).To(Equal("error: --global saves --skip, --only and --unskip for every scope, and none was given: add one, "+
			"as in lola install <module> --skip <kind>/<name> --global\n"), "no module to run it with: no hint")
		r = lola("install", mod, "--global", "-C", proj)
		Expect(r.code).To(Equal(1))
		run := "lola install " + mod + " --root " + proj
		Expect(r.err).To(HaveSuffix("\n  hint: "+run+"\n"), "the run without the flag that does nothing")
		Expect(lola(shellWords(run)[1:]...).code).To(Equal(0))
	})

	It("refuses an uninstall a hand-edited file blocks, saying nothing was removed, and hints the run with --force", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		for _, run := range [][]string{{"update", "-C", proj, "--strict"}, {"sync", "example", "-C", proj, "-y"}} {
			writeTree(proj, map[string]string{".claude/commands/ship.md": "mine now"})
			r := lola(run...)
			Expect(r.code).To(Equal(3), run[0])
			// -y answered "remove what lola can remove safely", never "delete my edits":
			// --force answers that; the hint completes your own run, so it keeps your -y.
			want := map[string]string{"update": "lola update --root " + proj + " --strict --force",
				"sync": "lola sync example --root " + proj + " --yes --force"}[run[0]]
			Expect(r.err).To(HaveSuffix("  hint: "+want+"\n"), run[0])
			again := lola(shellWords(want)[1:]...)
			Expect(again.code).To(Equal(0), want+": "+again.err)
		}
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine now"})
		r := lola("uninstall", "example", "-C", proj, "-y")
		Expect(r.code).To(Equal(3))
		force := "lola uninstall example --root " + proj + " --force"
		Expect(r.err).To(Equal(projectContext(proj)+"error: refusing to change anything: 1 conflict, which --force overrides\n"+
			"  claude-code: .claude/commands/ship.md: hand-edited since lola wrote it; deleting it would lose your edits\n"+
			"  hint: lola uninstall example --root "+proj+" --yes --keep-edits\n"+
			"  hint: "+force+"\n"), "the -y given to a safe uninstall answers no forced one, and the keeping run keeps it")
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
		r = lola(shellWords(force)[1:]...)
		Expect(r.code).To(Equal(0), "--force answers the question, off a terminal too (user decision, 2026-10-22): "+r.err)
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())
	})

	It("uninstall --force removes a module with hand-edited files without a prompt, after a refusal that lists every edited file", func() {
		writeTree(mod, map[string]string{"commands/land.md": "Land\n", "skills/review/SKILL.md": "---\ndescription: Review\n---\nReview\n"})
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine", ".claude/skills/review/SKILL.md": "mine too"})
		r := lola("uninstall", "example", "-C", proj)
		Expect(r.code).To(Equal(3))
		force := "lola uninstall example --root " + proj + " --force"
		Expect(r.err).To(Equal(projectContext(proj) + "error: refusing to change anything: 2 conflicts, which --force overrides\n" +
			"  claude-code: .claude/commands/ship.md: hand-edited since lola wrote it; deleting it would lose your edits\n" +
			"  claude-code: .claude/skills/review/SKILL.md: hand-edited since lola wrote it; deleting it would lose your edits\n" +
			"  hint: lola uninstall example --root " + proj + " --keep-edits\n" +
			"  hint: " + force + "\n"))
		r = lola(shellWords(force)[1:]...)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.err).NotTo(ContainSubstring("confirmation"))
		for _, f := range []string{"commands/ship.md", "commands/land.md", "skills/review"} {
			Expect(filepath.Join(proj, ".claude", f)).NotTo(BeAnExistingFile(), f)
		}
	})

	It("uninstall --keep-edits leaves the hand-edited file, says so, and the refusal hints it beside --force", func() {
		writeTree(mod, map[string]string{"commands/land.md": "Land\n"})
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine now"})
		r := lola("uninstall", "example", "-C", proj, "-y")
		Expect(r.code).To(Equal(3))
		keep, force := "lola uninstall example --root "+proj+" --yes --keep-edits", "lola uninstall example --root "+proj+" --force"
		Expect(r.err).To(HaveSuffix("  hint: " + keep + "\n  hint: " + force + "\n"))

		r = lola(shellWords(keep)[1:]...)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("→ kept .claude/commands/ship.md: hand-edited; lola no longer manages it, so installing the module again reports it as not written by lola"))
		b, err := os.ReadFile(filepath.Join(proj, ".claude/commands/ship.md"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("mine now"))
		Expect(filepath.Join(proj, ".claude/commands/land.md")).NotTo(BeAnExistingFile())

		r = lola("install", mod, "-C", proj)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring(".claude/commands/ship.md"))
	})

	It("the --keep-edits hint adds no -y; the refusal it meets off a terminal hints one, and that run keeps the file", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine now"})
		r := lola("uninstall", "example", "-C", proj)
		Expect(r.code).To(Equal(3))
		keep := "lola uninstall example --root " + proj + " --keep-edits"
		Expect(r.err).To(ContainSubstring("  hint: " + keep + "\n"))
		r = lola(shellWords(keep)[1:]...)
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("lola uninstall needs confirmation"))
		again := "lola uninstall example --keep-edits --root " + proj + " -y"
		Expect(r.err).To(HaveSuffix("  hint: " + again + "\n"))
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
		r = lola(shellWords(again)[1:]...)
		Expect(r.code).To(Equal(0), r.err)
		b, err := os.ReadFile(filepath.Join(proj, ".claude/commands/ship.md"))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(b)).To(Equal("mine now"))
	})

	It("uninstall --keep-edits --json names the kept files, and refuses --force beside it", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		writeTree(proj, map[string]string{".claude/commands/ship.md": "mine now"})
		r := lola("uninstall", "example", "-C", proj, "--keep-edits", "--force")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("--keep-edits and --force cannot be combined"))
		Expect(filepath.Join(proj, ".claude/commands/ship.md")).To(BeARegularFile())
		r = lola("uninstall", "example", "-C", proj, "--keep-edits", "-y", "--json")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring(`"kept": [`))
		Expect(r.out).To(ContainSubstring(`.claude/commands/ship.md`))
	})

	It("sync --force on a pulled project.yml still refuses for trust off a terminal", func() {
		writeTree(proj, map[string]string{"mods/example/commands/ship.md": "Ship\n",
			".lola/project.yml": "version: 1\ntargets: [claude-code]\nmodules:\n  - {name: example, source: mods/example}\n"})
		r := lola("sync", "-C", proj, "--force")
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("lola sync needs your trust for "))
		Expect(r.err).To(MatchRegexp(`hint: then accept them: lola sync -C `+regexp.QuoteMeta(proj)+` --force --trust=entries --at example=sha256:[0-9a-f]{64}\n`),
			"the hint pins the folder content it showed")
		Expect(filepath.Join(proj, ".claude", "commands", "ship.md")).NotTo(BeAnExistingFile())
	})

	It("never rewrites a corrupt .mcp.json, even with --force", func() {
		writeTree(proj, map[string]string{".mcp.json": "{\n  \"mcpServers\": {,\n}\n"})
		r := lola("install", mod, "-C", proj, "--force")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring(".mcp.json"))
		Expect(r.err).To(ContainSubstring("fix it by hand"))
		b, _ := os.ReadFile(filepath.Join(proj, ".mcp.json"))
		Expect(string(b)).To(Equal("{\n  \"mcpServers\": {,\n}\n"))
	})

	It("warns when a git project's manifest gets a local source outside the project, and not for one inside", func() {
		gitIn(proj, "init", "-q")
		r := lola("install", mod, "-C", proj, "-n")
		Expect(r.out).To(ContainSubstring("example comes from " + mod + ", outside the project: a teammate's sync will refuse it"))
		inside := filepath.Join(proj, "mods", "inside")
		writeTree(inside, map[string]string{"lola.yml": "name: inside\ndescription: In\n", "commands/in.md": "In\n"})
		r = lola("install", inside, "-C", proj, "-n")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out + r.err).NotTo(ContainSubstring("outside the project"))
	})

	It("emits the install result as JSON with [] arrays", func() {
		r := lola("install", mod, "-C", proj, "--json")
		Expect(r.code).To(Equal(0), r.err)
		var v map[string]any
		Expect(json.Unmarshal([]byte(r.out), &v)).To(Succeed())
		Expect(v["dry_run"]).To(BeFalse())
		Expect(v["notices"]).To(Equal([]any{
			map[string]any{"level": "info", "class": "safety", "text": "keep it to yourself: lola profile -C " + proj + " move example --to mine --switch --json"},
			map[string]any{"level": "info", "class": "safety", "text": "meant for every project? move it from this project into your user base: lola profile --user move example --to base -C " + proj + " --json"}}))
		Expect(v["modules"]).To(HaveLen(1))
		Expect(withoutContext(r.out)).NotTo(ContainSubstring("null"))
	})

	It("uninstalls by alias from user scope regardless of the working directory", func() {
		Expect(lola("install", mod, "--user", "-t", "claude-code").code).To(Equal(0))
		home := os.Getenv("HOME")
		Expect(filepath.Join(home, ".claude/commands/ship.md")).To(BeARegularFile())
		GinkgoT().Chdir(tmp)
		r := lola("del", "example", "--user", "-y")
		Expect(r.code).To(Equal(0), r.err)
		Expect(filepath.Join(home, ".claude/commands/ship.md")).NotTo(BeAnExistingFile())
	})

	It("lists the pin and an available update, keeping --plain's columns", func() {
		archive := filepath.Join(tmp, "kit.zip")
		writeZip := func(body string) {
			var buf bytes.Buffer
			zw := zip.NewWriter(&buf)
			for name, content := range map[string]string{"kit/lola.yml": "name: kit\n", "kit/commands/k.md": body} {
				w, err := zw.Create(name)
				Expect(err).NotTo(HaveOccurred())
				_, err = w.Write([]byte(content))
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(zw.Close()).To(Succeed())
			Expect(os.WriteFile(archive, buf.Bytes(), 0o644)).To(Succeed())
		}
		writeZip("v1\n")
		Expect(lola("install", archive, "-C", proj).code).To(Equal(0))
		writeZip("v2\n")
		Expect(lola("cache", "update", "kit").code).To(Equal(0))

		Expect(lola("list", "-C", proj).out).To(MatchRegexp(`kit\s+claude-code\s+✓ ok → update available\s`))
		Expect(lola("list", "-C", proj, "--plain").out).To(Equal("kit\tclaude-code\tok\ton\t" + archive + "\tproject\tproject.yml\t\tupdate-available\n"))
		var res struct{ Modules []map[string]any }
		Expect(json.Unmarshal([]byte(lola("list", "-C", proj, "--json").out), &res)).To(Succeed())
		Expect(res.Modules).To(HaveLen(1))
		Expect(res.Modules[0]).To(HaveKeyWithValue("update_available", true))
		Expect(res.Modules[0]).To(HaveKeyWithValue("pin", res.Modules[0]["digest"]))
		Expect(lola("list", "--help").out).To(And(ContainSubstring("stale (project.yml pins another version"),
			ContainSubstring("not installed (listed in project.yml: run lola sync)"),
			ContainSubstring("update available: your cache has a newer version for the ref: lola sync --update <module>")))
	})

	It("list refuses an unknown -t as install, check and render do, writing nothing to stdout", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		r := lola("list", "-C", proj, "-t", "claude-code,nosuch")
		Expect(r.code).To(Equal(1))
		Expect(r.out).To(BeEmpty())
		Expect(r.err).To(Equal("error: unknown target \"nosuch\"\n  hint: valid targets: claude-code, gemini-cli, opencode, cursor, copilot, windsurf, codex, agents\n"))
		r = lola("list", "-C", proj, "-t", "nosuch", "--json")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal(`{"error":"unknown target \"nosuch\"","hints":["valid targets: claude-code, gemini-cli, opencode, cursor, copilot, windsurf, codex, agents"]}` + "\n"))
	})

	It("lists an entry project.yml lists but lock.json does not record as not installed, per target", func() {
		kit := filepath.Join(proj, "mods", "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\n", "commands/kit.md": "Kit\n"})
		Expect(lola("install", kit, "-C", proj, "-t", "claude-code").code).To(Equal(0))
		mpath := filepath.Join(proj, ".lola", "project.yml")
		b, err := os.ReadFile(mpath)
		Expect(err).NotTo(HaveOccurred())
		Expect(os.WriteFile(mpath, append(b, []byte("  - name: other\n    source: mods/other\n    targets: [claude-code, opencode]\n")...), 0o644)).To(Succeed())

		r := lola("list", "-C", proj)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(MatchRegexp(`other\s+claude-code\s+⚠ not installed\s`))
		Expect(r.out).To(MatchRegexp(`other\s+opencode\s+⚠ not installed\s`))
		Expect(lola("list", "-C", proj, "--plain").out).To(ContainSubstring("other\tclaude-code\tnot_installed\ton\tmods/other\tproject\tproject.yml\t\t-\n"))
		var res struct{ Modules []map[string]any }
		Expect(json.Unmarshal([]byte(lola("list", "-C", proj, "--json").out), &res)).To(Succeed())
		Expect(res.Modules).To(ContainElement(And(HaveKeyWithValue("name", "other"), HaveKeyWithValue("status", "not_installed"),
			HaveKeyWithValue("digest", ""), HaveKeyWithValue("pin", ""), HaveKeyWithValue("update_available", false))))

		// The list says how to install them: the sync of that scope, with the run's output flags.
		writeTree(filepath.Join(proj, "mods", "other"), map[string]string{"lola.yml": "name: other\n", "commands/other.md": "Other\n"})
		GinkgoT().Chdir(proj)
		r = lola("list", "--project")
		Expect(r.out).To(HaveSuffix("\n→ 1 module in project.yml is not installed → lola sync --project\n"))
		Expect(lola("list", "--plain").out).To(HaveSuffix("notice\tinfo\t1 module in project.yml is not installed → lola sync --project --plain\n"))
		c := &confirming{trusts: []engine.TrustAnswer{{All: true}}, stderr: &bytes.Buffer{}}
		r = lolaAsking(c, "sync", "--project")
		Expect(r.code).To(Equal(0), r.err)
		Expect(lola("list", "--project").out).NotTo(ContainSubstring("not installed"))
	})

	It("colors per LOLA_COLOR, then NO_COLOR, and never under --plain; glyphs stay", func() {
		Expect(lola("install", mod, "-C", proj).code).To(Equal(0))
		Expect(lola("list", "-C", proj).out).To(ContainSubstring("✓ ok"))
		Expect(lola("list", "-C", proj).out).NotTo(ContainSubstring("\x1b["), "NO_COLOR is set by testenv")
		GinkgoT().Setenv("LOLA_COLOR", "1")
		Expect(lola("list", "-C", proj).out).To(ContainSubstring("\x1b[32m✓ ok\x1b[0m"))
		Expect(lola("list", "-C", proj, "--plain").out).NotTo(ContainSubstring("\x1b["))
	})
})

var _ = Describe("lola install into a .claude/skills/<n> linked to .agents/skills/<n>", func() {
	It("refuses claude-code with agents, hinting the run with each target alone, keeping the run's flags but -y", func() {
		tmp, err := filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		proj, mod := filepath.Join(tmp, "proj"), filepath.Join(tmp, "example")
		writeTree(mod, map[string]string{"skills/review/SKILL.md": "---\ndescription: Review code\n---\nReview it.\n"})
		Expect(os.MkdirAll(filepath.Join(proj, ".agents", "skills", "review"), 0o755)).To(Succeed())
		Expect(os.MkdirAll(filepath.Join(proj, ".claude", "skills"), 0o755)).To(Succeed())
		Expect(os.Symlink(filepath.Join("..", "..", ".agents", "skills", "review"), filepath.Join(proj, ".claude", "skills", "review"))).To(Succeed())
		r := lola("install", mod, "-C", proj, "-t", "claude-code,agents", "-y", "--strict")
		Expect(r.code).To(Equal(1))
		run := "lola install " + mod + " --strict -C " + proj + " -t "
		Expect(r.err).To(HaveSuffix("error: refusing to change anything: 1 conflict\n" +
			"  agents: .agents/skills/review/SKILL.md: resolves to the same file as claude-code .claude/skills/review/SKILL.md (via symlink); refusing to write it twice\n" +
			"  hint: " + run + "claude-code\n  hint: " + run + "agents\n"))
		Expect(filepath.Join(proj, ".agents", "skills", "review", "SKILL.md")).NotTo(BeAnExistingFile())
		for _, id := range []string{"claude-code", "agents"} {
			again := lola(shellWords(run + id)[1:]...)
			Expect(again.code).To(Equal(0), again.err)
			Expect(filepath.Join(proj, ".agents", "skills", "review", "SKILL.md")).To(BeAnExistingFile(), id)
			Expect(lola("rm", "example", "-y", "-C", proj).code).To(Equal(0))
		}
	})
})
