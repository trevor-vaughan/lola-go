package cli_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/pflag"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

var _ = Describe("store, search and init commands", func() {
	var tmp, proj, mod string
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		proj, mod = filepath.Join(tmp, "proj"), filepath.Join(tmp, "example")
		writeTree(mod, map[string]string{
			"lola.yml":         "name: example\ndescription: Code review helpers\nversion: 1.2.0\nkeywords: [git, review]\nhooks: {pre-install: setup.sh}\n",
			"setup.sh":         "#!/bin/sh\n",
			"commands/ship.md": "Ship\n",
			"AGENTS.md":        "legacy",
		})
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
	})

	It("says where a module is when it is not installed here", func() {
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		r := lola("uninstall", "example", "-y", "-C", proj)
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(Equal(projectContext(proj) + "error: lola uninstall: \"example\" is not installed in this project\n" +
			"  hint: still in your cache: lola cache rm example\n  hint: installed here: lola list -C " + proj + "\n"))
	})

	It("cache add shows a plugin's format and each detection warning once", func() {
		plugin := filepath.Join(tmp, "plugin")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"deploy","lspServers":{}}`,
			".lola.yaml":                 "name: deploy\n",
			".lola.yml":                  "name: shadowed\n",
			"commands/a.md":              "A",
		})
		r := lola("cache", "add", plugin)
		Expect(r.code).To(Equal(0), r.err)
		Expect(strings.Count(r.out, ".lola.yml was ignored: .lola.yaml takes precedence")).To(Equal(1))
		Expect(strings.Count(r.out, ".claude-plugin/plugin.json was ignored: .lola.yaml takes precedence")).To(Equal(1))

		Expect(os.Remove(filepath.Join(plugin, ".lola.yml"))).To(Succeed())
		Expect(os.Remove(filepath.Join(plugin, ".lola.yaml"))).To(Succeed())
		Expect(lola("cache", "rm", "deploy", "-y").code).To(Equal(0))
		r = lola("cache", "add", plugin)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("format:       claude-plugin"))
		Expect(strings.Count(r.out, "lspServers is not supported")).To(Equal(1))
	})

	It("cache add -n shows what it would add and caches nothing", func() {
		r := lola("cache", "add", mod, "-n")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("example 1.2.0"))
		Expect(r.out).To(ContainSubstring("would cache example; nothing was written"))
		Expect(r.out).NotTo(ContainSubstring("✓ cached"))
		Expect(lola("cache", "list", "--json").out).NotTo(ContainSubstring("example"))

		r = lola("cache", "add", mod, "--dry-run", "--json")
		Expect(r.code).To(Equal(0), r.err)
		var got struct {
			WouldAdd struct {
				Name, Version string
				Heads         []any
			} `json:"would_add"`
		}
		Expect(json.Unmarshal([]byte(r.out), &got)).To(Succeed(), r.out)
		Expect(got.WouldAdd.Name).To(Equal("example"))
		Expect(got.WouldAdd.Version).To(Equal("1.2.0"))
		Expect(got.WouldAdd.Heads).To(BeEmpty())
		Expect(lola("cache", "list", "--json").out).NotTo(ContainSubstring("example"))
	})

	It("cache add -n --plain marks its row would-cache, and the real add's row has no action word", func() {
		r := lola("cache", "add", mod, "-n", "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(HavePrefix("would-cache\texample\t1.2.0\t"))
		Expect(lola("cache", "list", "--json").out).NotTo(ContainSubstring("example"))

		r = lola("cache", "add", mod, "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(HavePrefix("example\t1.2.0\t"))
	})

	It("cache add -n of a source that is not there fails and caches nothing", func() {
		r := lola("cache", "add", filepath.Join(tmp, "missing"), "-n")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("error:"))
	})

	It("names SSL_CERT_FILE when a download's certificate is not trusted", func() {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) }))
		DeferCleanup(srv.Close)
		const hint = "  hint: trust your certificate authority: set SSL_CERT_FILE=<path to its PEM>\n"
		for _, args := range [][]string{{"cache", "add", srv.URL + "/kit.tar.gz"}, {"market", "add", srv.URL + "/general.yml"}} {
			r := lola(args...)
			Expect(r.code).To(Equal(1), strings.Join(args, " "))
			Expect(r.err).To(ContainSubstring("certificate"), strings.Join(args, " "))
			Expect(r.err).To(HaveSuffix(hint), strings.Join(args, " "))
			Expect(r.err).NotTo(ContainSubstring("check the URL and your network"), strings.Join(args, " "))
		}
	})

	It("adds, lists, shows, updates and removes stored modules", func() {
		r := lola("cache", "add", mod)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("example 1.2.0"))
		Expect(r.out).To(ContainSubstring("⚠ example has install hooks; lola runs them only with your consent:\n    pre-install: setup.sh"))
		Expect(r.out).To(ContainSubstring("→ AGENTS.md in a module is not installed"), "a note, not a warning")
		Expect(r.out).To(ContainSubstring("✓ cached example; install it with: lola install example"))

		r = lola("cache", "ls")
		Expect(r.out).To(MatchRegexp(`(?m)^example\s+1\.2\.0\s+1\s+` + regexpQuote(mod) + `$`))

		r = lola("info", "example", "--json")
		var info map[string]any
		Expect(json.Unmarshal([]byte(r.out), &info)).To(Succeed())
		Expect(info["format"]).To(Equal("lola"))
		Expect(info["commands"]).To(Equal([]any{"ship"}))
		Expect(info["skills"]).To(Equal([]any{}))
		Expect(info["rules"]).To(Equal([]any{}))
		Expect(info["hooks"]).To(Equal([]any{map[string]any{"event": "pre-install", "script": "setup.sh"}}))
		Expect(info["warnings"]).To(Equal([]any{}))
		Expect(info["notes"]).To(Equal([]any{"AGENTS.md in a module is not installed: lola never edits your assistants' instruction files. Move it to rules/<topic>.md to ship it as always-on rules"}))

		Expect(lola("cache", "update").out).To(ContainSubstring("→ example (default): unchanged"))
		writeTree(mod, map[string]string{"commands/ship.md": "Ship v2\n"})
		r = lola("cache", "update", "example")
		Expect(r.out).To(MatchRegexp(`✓ example \(default\): [0-9a-f]{12} → [0-9a-f]{12}\n`))
		Expect(r.out).To(ContainSubstring("installed modules keep the versions they were installed at; update them with lola update, or one with lola install <module>"))
		Expect(r.out).NotTo(ContainSubstring("lola render"))

		r = lola("cache", "rm", "example")
		Expect(r.code).To(Equal(3))
		Expect(r.err).To(ContainSubstring("will remove from your cache: example"))
		Expect(r.err).NotTo(ContainSubstring("stop working"))
		Expect(r.err).To(ContainSubstring("hint: lola cache rm example -y"))
		r = lola("cache", "delete", "example", "-y")
		Expect(r.code).To(Equal(0), r.err)
		Expect(lola("cache", "list").out).To(ContainSubstring("your cache is empty"))
	})

	It("cache info warns about a manifest that normalization ignored", func() {
		writeTree(mod, map[string]string{".lola.yml": "name: other\n"})
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		r := lola("info", "example", "--json")
		var info map[string]any
		Expect(json.Unmarshal([]byte(r.out), &info)).To(Succeed())
		Expect(info["warnings"]).To(ContainElement(".lola.yml was ignored: lola.yml takes precedence"))
	})

	It("lola cache info shows vars, templates, partials and attribute files cleaned; JSON has [] for each when none", func() {
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		var info map[string]any
		Expect(json.Unmarshal([]byte(lola("info", "example", "--json").out), &info)).To(Succeed())
		for _, k := range []string{"vars", "templates", "partials", "attributes"} {
			Expect(info).To(HaveKeyWithValue(k, []any{}), k)
		}
		Expect(lola("info", "example").out).NotTo(ContainSubstring("vars:"))

		kit := filepath.Join(tmp, "kit")
		writeTree(kit, map[string]string{
			"lola.yml":                   "name: kit\nvars:\n  intro: " + strings.Repeat("i", 4096) + "\n  language: \"g\\u202eo\"\n  strict: false\n  tools: [rg, \"j\\u202eq\"]\n",
			"commands/ship.md.liquid":    "{{ vars.language }}\n",
			"commands/ship.targets.yaml": "claude-code: {model: sonnet}\n",
			"agents/a.md":                "A\n",
			"agents/a.targets.yaml":      "{}\n",
			"skills/s/SKILL.md":          "S\n",
			"skills/s/ref/x.md.liquid":   "x\n",
			"_partials/head.liquid":      "h",
		})
		r := lola("cache", "add", kit)
		Expect(r.code).To(Equal(0), r.err)
		r = lola("info", "kit", "--json")
		Expect(r.code).To(Equal(0), r.err)
		Expect(json.Unmarshal([]byte(r.out), &info)).To(Succeed())
		Expect(info["vars"]).To(Equal([]any{
			map[string]any{"name": "intro", "type": "string", "default": strings.Repeat("i", 4096)},
			map[string]any{"name": "language", "type": "string", "default": untrusted.Text("g\u202eo", untrusted.MaxName)},
			map[string]any{"name": "strict", "type": "boolean", "default": false},
			map[string]any{"name": "tools", "type": "list", "default": []any{"rg", untrusted.Text("j\u202eq", untrusted.MaxName)}},
		}))
		Expect(info["templates"]).To(Equal([]any{"commands/ship.md.liquid", "skills/s/ref/x.md.liquid"}))
		Expect(info["partials"]).To(Equal([]any{"_partials/head.liquid"}))
		Expect(info["attributes"]).To(Equal([]any{"agents/a.targets.yaml", "commands/ship.targets.yaml"}))
		out := lola("info", "kit").out
		Expect(out).To(ContainSubstring(`, language = "` + untrusted.Text("g\u202eo", untrusted.MaxName) + `", strict = false, tools = ["rg", "` +
			untrusted.Text("j\u202eq", untrusted.MaxName) + `"]` + "\n"))
		Expect(out).To(ContainSubstring("  templates:    commands/ship.md.liquid, skills/s/ref/x.md.liquid\n"))
		Expect(out).To(ContainSubstring("  partials:     _partials/head.liquid\n"))
		Expect(out).To(ContainSubstring("  attributes:   agents/a.targets.yaml, commands/ship.targets.yaml\n"))
		Expect(out).To(ContainSubstring("  commands:     ship\n"), "every label lines up")
		Expect(out).NotTo(ContainSubstring("\u202e"))
	})

	It("a number var's override must be a number, and cache info, rendered_with and the trust prompt show it", func() {
		kit := filepath.Join(testenv.Isolate(), "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\nvars:\n  count: 3\n  temperature: 0.7\n  big: 1e21\n",
			"commands/c.md.liquid": "{{ vars.temperature }}\n"})
		r := lola("cache", "add", kit)
		Expect(r.code).To(Equal(0), r.err)
		r = lola("info", "kit", "--json")
		Expect(r.code).To(Equal(0), r.err)
		var info map[string]any
		Expect(json.Unmarshal([]byte(r.out), &info)).To(Succeed())
		Expect(info["vars"]).To(Equal([]any{
			map[string]any{"name": "big", "type": "number", "default": 1e21},
			map[string]any{"name": "count", "type": "number", "default": 3.0},
			map[string]any{"name": "temperature", "type": "number", "default": 0.7},
		}), "the JSON default is a number")
		Expect(r.out).To(ContainSubstring(`"default": 1e+21`))
		Expect(lola("info", "kit").out).To(ContainSubstring("big = 1000000000000000000000.0, count = 3, temperature = 0.7\n"))
	})

	It("a vars override's hint runs and shows the vars the module declares", func() {
		kit := filepath.Join(proj, "mods", "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\nvars:\n  language: go\n", "commands/c.md.liquid": "{{ vars.language }}\n"})
		writeTree(filepath.Join(proj, ".lola"), map[string]string{"project.yml": "version: 1\ntargets: [claude-code]\nmodules:\n  - {name: kit, source: mods/kit, vars: {lang: rust}}\n"})
		r := lola("sync", "-C", proj, "--trust", "--json", "--no-pager")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring(`"hints":[]`), "kit is not in the cache, so no command shows its vars")
		Expect(lola("cache", "add", kit).code).To(Equal(0))
		r = lola("sync", "-C", proj, "--trust", "--json", "--no-pager")
		Expect(r.code).To(Equal(1))
		var refusal struct {
			Error string   `json:"error"`
			Hints []string `json:"hints"`
		}
		Expect(json.Unmarshal([]byte(r.err), &refusal)).To(Succeed(), r.err)
		Expect(refusal.Error).To(Equal("project.yml: modules[kit].vars.lang: kit declares no var lang; it declares language"))
		Expect(refusal.Hints).To(Equal([]string{"lola info -C " + proj + " kit --json --no-pager"}))
		words := shellWords(refusal.Hints[0])
		r = lola(words[1:]...)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring(`"name": "language"`))
		var info struct {
			Install []struct {
				Command string         `json:"command"`
				Refusal map[string]any `json:"refusal"`
			} `json:"install"`
		}
		Expect(json.Unmarshal([]byte(r.out), &info)).To(Succeed())
		Expect(info.Install[0].Refusal).To(HaveKeyWithValue("error", "kit: project.yml has not been trusted on this machine"),
			"info shows the refusal an install here would meet, and no install")
		Expect(info.Install[0].Command).To(BeEmpty())

		r = lola("sync", "-C", proj, "--trust", "--plain")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("hint: lola info -C "+proj+" kit --plain\n"), "the run's --plain too")
		r = lola("info", "-C", proj, "kit", "--plain")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("refusal\tproject\tkit: project.yml has not been trusted on this machine\n"))
		Expect(r.out).NotTo(ContainSubstring("install\t"))
		r = lola("info", "-C", proj, "kit")
		Expect(r.out).To(ContainSubstring("  ✗ installing here would refuse: kit: project.yml has not been trusted on this machine\n" +
			"    hint: review and apply it: lola sync -C " + proj + " kit\n"))
		Expect(r.out).NotTo(ContainSubstring("install it:"))
	})

	It("refuses to remove a module that is not stored", func() {
		r := lola("cache", "rm", "nope", "-y")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("nope is not in your cache"))
	})

	It("searches the store by name, description and keyword, case-insensitively", func() {
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		for _, q := range []string{"EXAM", "review helpers", "GIT"} {
			Expect(lola("search", q, "--plain").out).To(HavePrefix("example\t1.2.0\tcache\t"), q)
		}
		Expect(lola("cache", "find", "zzz").out).To(Equal("no matches\n"))
		var v map[string][]any
		Expect(json.Unmarshal([]byte(lola("find", "zzz", "--json").out), &v)).To(Succeed())
		Expect(v["results"]).To(Equal([]any{}))
	})

	It("shows a manifest's description, version and keywords without their control characters", func() {
		plugin := filepath.Join(tmp, "meta")
		writeTree(plugin, map[string]string{
			".claude-plugin/plugin.json": `{"name":"meta","description":"tidy\u001b[2J\u0007desc","version":"1.0\u001b]0;x\u0007",` +
				`"keywords":["k\u009bw","tab\tbed"]}`,
			"commands/a.md": "A",
		})
		r := lola("cache", "add", plugin)
		Expect(r.code).To(Equal(0), r.err)
		for _, out := range []string{r.out, lola("info", "meta").out, lola("info", "meta", "--plain").out,
			lola("search", "tidy").out, lola("search", "tidy", "--plain").out, lola("search", "tidy", "--json").out} {
			Expect(out).NotTo(ContainSubstring("\a"))
		}
		Expect(lola("info", "meta").out).To(ContainSubstring("meta 1.0?]0;x?\n  tidy?[2J?desc\n"))
		var info map[string]any
		Expect(json.Unmarshal([]byte(lola("info", "meta", "--json").out), &info)).To(Succeed())
		Expect(info["description"]).To(Equal("tidy?[2J?desc"))
		Expect(info["version"]).To(Equal("1.0?]0;x?"))
		var found map[string][]map[string]any
		Expect(json.Unmarshal([]byte(lola("search", "tidy", "--json").out), &found)).To(Succeed())
		Expect(found["results"]).To(HaveLen(1))
		Expect(found["results"][0]["keywords"]).To(Equal([]any{"k?w", "tab?bed"}))
		Expect(found["results"][0]["description"]).To(Equal("tidy?[2J?desc"))
	})

	It("scaffolds a module that installs, and never overwrites", func() {
		GinkgoT().Chdir(tmp)
		r := lola("init", "fresh")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ created module fresh in fresh"))
		Expect(lola("install", "./fresh", "-C", proj, "-t", "claude-code").code).To(Equal(0))
		Expect(filepath.Join(proj, ".claude/skills/hello/SKILL.md")).To(BeARegularFile())
		Expect(lola("init", "fresh").err).To(ContainSubstring("already a module"))
		Expect(lola("init", "Bad_Name").err).To(ContainSubstring("module name"))
		writeTree(filepath.Join(tmp, "hidden"), map[string]string{".lola.yml": "name: hidden\n"})
		Expect(lola("init", "hidden").err).To(ContainSubstring("already a module (it has .lola.yml)"))
	})

	It("init suggests an install command with the directory quoted for the shell", func() {
		dir := filepath.Join(tmp, "it's here", "fresh")
		r := lola("init", dir)
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("try it: " + errs.ShellJoin([]string{"lola", "install", dir, "--project", "-t", "claude-code"})))
		Expect(r.out).NotTo(ContainSubstring("lola install " + dir))
	})

	It("init writes nothing when any scaffold path already exists", func() {
		dir := filepath.Join(tmp, "partial")
		writeTree(dir, map[string]string{"skills/hello/SKILL.md": "mine"})
		r := lola("init", dir)
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("skills/hello/SKILL.md already exists; lola init never overwrites files"))
		Expect(filepath.Join(dir, "plugin.json")).NotTo(BeAnExistingFile())
		Expect(filepath.Join(dir, "dev.getlola")).NotTo(BeADirectory())
	})

	It("init scaffolds an Agent Plugins package by default and the native layout with --format lola", func() {
		GinkgoT().Chdir(tmp)
		r := lola("init", "plugged", "--json")
		Expect(r.code).To(Equal(0), r.err)
		var v map[string]any
		Expect(json.Unmarshal([]byte(r.out), &v)).To(Succeed())
		Expect(v["format"]).To(Equal("agent-plugins"))
		Expect(v["files"]).To(Equal([]any{"plugin.json", "skills/hello/SKILL.md", "dev.getlola/commands/hello.md"}))
		r = lola("init", "native_one", "--format", "lola")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ created module native_one in native_one (lola)"))
		Expect(filepath.Join(tmp, "native_one", "lola.yml")).To(BeARegularFile())
		r = lola("init", "other", "--format", "zip")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring(`lola init cannot scaffold format "zip"`))
		Expect(r.err).To(ContainSubstring("hint: use --format agent-plugins or --format lola"))
		r = lola("init", "under_score")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("hint: or pass --format lola, whose names may also hold '_'"))
	})

	It("a module scaffolded by lola init installs as is", func() {
		GinkgoT().Chdir(tmp)
		r := lola("init", "fresh")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("✓ created module fresh in fresh"))
		Expect(lola("install", "./fresh", "-C", proj, "-t", "claude-code").code).To(Equal(0))
		Expect(filepath.Join(proj, ".claude/skills/hello/SKILL.md")).To(BeARegularFile())
	})

	It("bare lola cache lists the cache", func() {
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		bare := lola("cache")
		Expect(bare.code).To(Equal(0), bare.err)
		Expect(bare.out).To(Equal(lola("cache", "list").out))
		Expect(bare.out).To(ContainSubstring("example"))
	})

	It("fails on unknown store subcommands with a suggestion", func() {
		r := lola("cache", "lst")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring(`hint: did you mean: lola cache list`))
	})

	It("lola mod is lola cache, and its Python verbs that moved to the top level coach there", func() {
		Expect(lola("mod", "add", mod).code).To(Equal(0))
		Expect(lola("mod", "list").out).To(Equal(lola("cache", "list").out))
		for _, verb := range []string{"info", "show"} {
			r := lola("mod", verb, "example")
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(Equal("error: unknown command \"" + verb + "\" for \"lola cache\"\n" +
				"  hint: it is not a cache command: lola " + verb + " example\n  hint: see: lola cache --help\n"))
		}
		r := lola("cache", "init", "my-module")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring("hint: it is not a cache command: lola init my-module\n"))
		r = lola("mod", "lst")
		Expect(r.err).To(ContainSubstring("hint: did you mean: lola cache list"))
		Expect(r.err).NotTo(ContainSubstring("not a cache command"))
	})

	It("lola cache uninstall coaches the cache's own removal, not a project uninstall", func() {
		for _, group := range []string{"cache", "mod"} {
			r := lola(group, "uninstall", "example")
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(Equal("error: uninstall is not a lola cache command; it is lola cache rm\n" +
				"  hint: lola cache rm example\n"))
		}
	})

	It("completes subcommand aliases, including group aliases", func() {
		Expect(lola("__complete", "cache", "ls").out).To(HavePrefix("ls\tList modules in your cache\n"))
		Expect(lola("__complete", "cache", "l").out).To(HavePrefix("list\t"))
	})

	It("completes stored module names and target ids", func() {
		Expect(lola("cache", "add", mod).code).To(Equal(0))
		Expect(lola("__complete", "info", "ex").out).To(HavePrefix("example\n"))
		Expect(lola("__complete", "install", "x", "-t", "").out).To(HavePrefix("claude-code\tnot found on this machine\n"))
	})

	Describe("with one unloadable cache entry", func() {
		BeforeEach(func() {
			other := filepath.Join(tmp, "other")
			writeTree(other, map[string]string{"lola.yml": "name: other\ndescription: Other thing\n", "commands/o.md": "O\n"})
			Expect(lola("cache", "add", mod).code).To(Equal(0))
			Expect(lola("cache", "add", other).code).To(Equal(0))
			Expect(lola("install", "example", "-t", "claude-code", "-C", proj, "--trust=hooks", "--unseen").code).To(Equal(0))
			vers, err := filepath.Glob(filepath.Join(tmp, "cache", "lola", "modules", "example", "versions", "*", "content", "lola.yml"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vers).To(HaveLen(1))
			f, err := os.OpenFile(vers[0], os.O_APPEND|os.O_WRONLY, 0)
			Expect(err).NotTo(HaveOccurred())
			_, err = f.WriteString("bogus: 1\n")
			Expect(err).NotTo(HaveOccurred())
			Expect(f.Close()).To(Succeed())
		})

		It("cache list still lists the rest and warns", func() {
			r := lola("cache", "list")
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out).To(ContainSubstring("other"))
			Expect(r.err).To(ContainSubstring("⚠ example: "))
			r = lola("cache", "list", "--json")
			Expect(r.code).To(Equal(0), r.err)
			var got struct {
				Modules  []map[string]any `json:"modules"`
				Warnings []string         `json:"warnings"`
			}
			Expect(json.Unmarshal([]byte(r.out), &got)).To(Succeed())
			Expect(got.Modules).To(HaveLen(1))
			Expect(got.Warnings).To(ConsistOf(HavePrefix("example: ")))
		})

		It("search still finds the rest and warns", func() {
			r := lola("search", "thing")
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out).To(ContainSubstring("other"))
			Expect(r.err).To(ContainSubstring("⚠ example: "))
		})

		It("list shows the module as unreadable", func() {
			r := lola("list", "-C", proj)
			Expect(r.code).To(Equal(0), r.err)
			Expect(r.out).To(ContainSubstring("unreadable"))
		})

		It("cache rm removes it", func() {
			r := lola("cache", "rm", "example", "-y")
			Expect(r.code).To(Equal(0), r.err)
			Expect(lola("info", "example").code).To(Equal(1))
		})

		It("cache rm of an absent module still fails", func() {
			r := lola("cache", "rm", "nope", "-y")
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(ContainSubstring("nope is not in your cache"))
		})
	})

	Describe("with a cache index lola refuses", func() {
		var entry, index, id string
		BeforeEach(func() {
			Expect(lola("cache", "add", mod).code).To(Equal(0))
			entry = filepath.Join(tmp, "cache", "lola", "modules", "example")
			index = filepath.Join(entry, "index.yml")
			vers, err := filepath.Glob(filepath.Join(entry, "versions", "*"))
			Expect(err).NotTo(HaveOccurred())
			Expect(vers).To(HaveLen(1))
			id = filepath.Base(vers[0])
		})

		DescribeTable("cache rm removes the entry",
			func(index func(id string) string) {
				Expect(os.WriteFile(filepath.Join(entry, "index.yml"), []byte(index(id)), 0o600)).To(Succeed())
				r := lola("cache", "rm", "example", "-y")
				Expect(r.code).To(Equal(0), r.err)
				Expect(r.out).To(ContainSubstring("removed example from your cache"))
				Expect(entry).NotTo(BeAnExistingFile())
			},
			Entry("whose head records a commit that is not a full SHA", func(id string) string {
				return "origins:\n  - source: /src/example\n    type: folder\n    heads:\n      - {ref: \"\", digest: " + id + ", commit: nope}\n"
			}),
			Entry("whose head digest is not a version id", func(string) string {
				return "origins:\n  - source: /src/example\n    type: folder\n    heads:\n      - {ref: \"\", digest: ../../../outside}\n"
			}),
			Entry("that is not valid YAML", func(string) string { return "heads: [\n" }),
		)

		It("cache rm of an absent module still fails", func() {
			Expect(os.WriteFile(index, []byte("heads: [\n"), 0o600)).To(Succeed())
			r := lola("cache", "rm", "nope", "-y")
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(ContainSubstring("nope is not in your cache"))
			Expect(entry).To(BeADirectory())
		})

		It("follows the refusal's hint: cache rm, then install again", func() {
			Expect(os.WriteFile(index, []byte("origins:\n  - source: "+mod+"\n    type: folder\n    heads:\n      - {ref: \"\", digest: "+id+", commit: nope}\n"), 0o600)).To(Succeed())
			r := lola("install", "example", "-t", "claude-code", "-C", proj, "--trust=hooks", "--unseen")
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(ContainSubstring(`records commit "nope"`))
			Expect(r.err).To(ContainSubstring("hint: remove it from your cache, then install it again from its source: lola cache rm example"))
			r = lola("cache", "rm", "example", "-y")
			Expect(r.code).To(Equal(0), r.err)
			r = lola("install", mod, "-t", "claude-code", "-C", proj, "--trust=hooks", "--unseen")
			Expect(r.code).To(Equal(0), r.err)
			Expect(filepath.Join(proj, ".claude", "commands", "ship.md")).To(BeAnExistingFile())
		})
	})
})

var _ = Describe("published alias table", func() {
	BeforeEach(func() { testenv.Isolate() })

	It("matches exactly (aliases are additive and stable)", func() {
		table := map[string][]string{}
		for _, c := range commands() {
			if len(c.Aliases) > 0 {
				table[c.CommandPath()] = c.Aliases
			}
		}
		Expect(table).To(Equal(map[string][]string{
			"lola install":        {"add"},
			"lola uninstall":      {"remove", "rm", "erase", "delete", "del"},
			"lola list":           {"ls"},
			"lola update":         {"upgrade"},
			"lola info":           {"show", "view"},
			"lola search":         {"find"},
			"lola cache":          {"mod"},
			"lola cache add":      {"get"},
			"lola cache rm":       {"remove", "delete", "del", "erase"},
			"lola cache list":     {"ls"},
			"lola cache search":   {"find"},
			"lola version":        {"ver"},
			"lola market":         {"marketplace", "markets", "repo", "repository"},
			"lola market list":    {"ls"},
			"lola market add":     {"get"},
			"lola market update":  {"upgrade"},
			"lola market rm":      {"remove", "delete", "del", "erase"},
			"lola trash list":     {"ls"},
			"lola trash restore":  {"undo", "recover"},
			"lola trash empty":    {"purge", "clear"},
			"lola profile list":   {"ls"},
			"lola profile on":     {"enable", "activate"},
			"lola profile off":    {"disable", "deactivate"},
			"lola profile switch": {"use"},
			"lola profile edit":   {"pick", "modify"},
			"lola profile move":   {"mv"},
			"lola profile add":    {"get"},
			"lola profile update": {"upgrade"},
			"lola profile rm":     {"remove", "delete", "del", "erase"},
		}))
	})

	It("the flag alias table is published and stable", func() {
		table := map[string][]string{}
		for _, c := range commands() {
			c.LocalFlags().VisitAll(func(f *pflag.Flag) {
				if as := f.Annotations["lola_aliases"]; len(as) > 0 {
					table[c.CommandPath()+" --"+f.Name] = as
				}
			})
		}
		Expect(table).To(Equal(map[string][]string{
			"lola profile switch --new": {"create"},
			"lola profile edit --new":   {"create"},
			"lola tidy --keep":          {"protect"},
			"lola tidy --unkeep":        {"unprotect"},
			"lola update --fetch":       {"refresh"},
		}))
		Expect(lola("help", "profile", "switch", "--short").out).To(ContainSubstring("--new (--create) "))
		Expect(lola("help", "profile", "--short").out).To(And(ContainSubstring("list (ls)"), ContainSubstring("on (enable, activate)"),
			ContainSubstring("off (disable, deactivate)"), ContainSubstring("switch (use)"), ContainSubstring("edit (pick, modify)"),
			ContainSubstring("move (mv)"), ContainSubstring("add (get)"), ContainSubstring("update (upgrade)"),
			ContainSubstring("rm (remove, delete, del, erase)")))
		Expect(lola("help", "market", "--short").out).To(And(ContainSubstring("list (ls)"), ContainSubstring("add (get)"),
			ContainSubstring("update (upgrade)"), ContainSubstring("rm (remove, delete, del, erase)")))
	})

	It("the published alias tables include tidy's flags and no alias for tidy", func() {
		for _, c := range commands() {
			if c.CommandPath() == "lola tidy" {
				Expect(c.Aliases).To(BeEmpty())
			}
		}
		Expect(lola("help", "tidy", "--short").out).To(And(ContainSubstring("--keep (--protect) stringArray "),
			ContainSubstring("--unkeep (--unprotect) stringArray ")))
		proj := GinkgoT().TempDir()
		r := lola("tidy", "-C", proj, "-t", "claude-code", "--protect", "skill/notes")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("keep-list: added skill/notes"))
		r = lola("tidy", "-C", proj, "-t", "claude-code", "--unprotect", "skill/notes")
		Expect(r.code).To(Equal(0), r.err)
		Expect(r.out).To(ContainSubstring("keep-list: removed skill/notes"))
	})

	It("JSON array keys are [] in an empty environment", func() {
		proj := GinkgoT().TempDir()
		for _, args := range [][]string{
			{"list", "-C", proj}, {"update", "-C", proj}, {"cache", "list"}, {"cache", "update"},
			{"search", "x"}, {"cache", "search", "x"}, {"list", "--user"}, {"repair", "-C", proj}, {"market"}, {"market", "update", "--all"},
		} {
			r := lola(append(args, "--json")...)
			Expect(r.code).To(Equal(0), strings.Join(args, " ")+": "+r.err)
			Expect(withoutContext(r.out)).NotTo(ContainSubstring("null"), strings.Join(args, " "))
		}
	})

	It("the JSON-arrays spec covers tidy", func() {
		proj := GinkgoT().TempDir()
		r := lola("tidy", "-n", "-t", "claude-code", "-C", proj, "--json")
		Expect(r.code).To(Equal(0), r.err)
		Expect(withoutContext(r.out)).NotTo(ContainSubstring("null"))
		Expect(r.out).To(ContainSubstring("nothing to tidy"))
		r = lola("tidy", "-n", "-C", proj, "--json")
		Expect(r.code).To(Equal(1))
		Expect(r.err).To(ContainSubstring(`"hints":[]`), "the no-targets refusal")
		Expect(withoutContext(r.err)).NotTo(ContainSubstring("null"))
	})

	It("lola --version is lola version, in every output format, and is no flag of a subcommand", func() {
		for _, format := range [][]string{nil, {"--plain"}, {"--json"}} {
			got, want := lola(append([]string{"--version"}, format...)...), lola(append([]string{"version"}, format...)...)
			Expect(got.code).To(Equal(0), got.err)
			Expect(got).To(Equal(want), "%v", format)
		}
		Expect(lola("--version").out).To(HavePrefix("lola dev ("))
		Expect(lola("-h").out).To(MatchRegexp(`--version\s+print lola's version: lola version\n`))
		Expect(lola("install", "--version").err).To(HavePrefix("error: unknown flag: --version"))
	})

	It("coaches a completion call without a shell, with an unknown one, and with two", func() {
		for args, want := range map[string]string{
			"":         "error: lola completion needs a shell: bash, zsh, fish, powershell\n",
			"tcsh":     "error: tcsh is not a shell lola completes: bash, zsh, fish, powershell\n",
			"bash zsh": "error: lola completion takes one shell, and 2 were given\n",
		} {
			r := lola(append([]string{"completion"}, strings.Fields(args)...)...)
			Expect(r.code).To(Equal(1))
			Expect(r.err).To(HavePrefix(want), args)
			Expect(r.err).To(ContainSubstring("  hint: source <(lola completion bash)\n"))
		}
	})

	It("refuses an unknown flag with a hint, as one JSON line under --json", func() {
		Expect(lola("install", "--bogus").err).To(Equal("error: unknown flag: --bogus\n  hint: see: lola install --help\n"))
		Expect(lola("market", "add", "--ref").err).To(Equal("error: flag needs an argument: --ref\n" +
			"  hint: --ref takes a value: the branch, tag or commit of a git source\n  hint: see: lola market add --help\n"))
		Expect(lola("install", "--json", "--bogus").err).To(Equal(`{"error":"unknown flag: --bogus","hints":["see: lola install --help"]}` + "\n"))
	})

	It("aliases appear in help", func() {
		Expect(lola("help", "--short").out).To(ContainSubstring("uninstall (remove, rm, erase, delete, del)"))
		Expect(lola("help", "cache", "--short").out).To(ContainSubstring("rm (remove, delete, del, erase)"))
	})
})

func regexpQuote(s string) string {
	return strings.NewReplacer(".", `\.`, "/", `/`).Replace(s)
}
