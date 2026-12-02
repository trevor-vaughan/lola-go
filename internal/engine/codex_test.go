package engine_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/targets"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("codex", func() {
	var (
		proj, kit string
		e         *engine.Engine
		sc        engine.Scope
		ctx       = context.Background()
	)
	BeforeEach(func() {
		tmp, err := filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		p, err := paths.Resolve(os.Getenv)
		Expect(err).NotTo(HaveOccurred())
		e = engine.New(p, targets.Builtin())
		proj, kit = filepath.Join(tmp, "proj"), filepath.Join(tmp, "src", "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\n",
			"skills/hello/SKILL.md": "---\ndescription: Say hello\n---\nHello.\n",
			"agents/scout.md":       "---\ndescription: Scouts\n---\nLook.\n",
			"mcps.json":             `{"mcpServers":{"gh":{"command":"gh","env":{"GH_TOKEN":"${GH_TOKEN}"}}}}`})
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		sc = engine.Scope{Kind: target.Project, ProjectDir: proj}
	})
	install := func(opts engine.Options, ts ...string) (*engine.Result, error) {
		opts.Targets = ts
		return e.Install(ctx, sc, proj, []engine.InstallRequest{{Arg: kit}}, opts)
	}
	at := func(rel string) string { return filepath.Join(proj, rel) }
	read := func(rel string) string {
		GinkgoHelper()
		b, err := os.ReadFile(at(rel))
		Expect(err).NotTo(HaveOccurred())
		return string(b)
	}

	It("installs into the user's config.toml and uninstall leaves it byte for byte as it was", func() {
		mine := "\ufeff# mine\r\nmodel = \"o3\"\r\n[mcp_servers.other]\r\ncommand = \"o\"\r\n"
		writeTree(proj, map[string]string{".codex/config.toml": mine})
		_, err := install(engine.Options{}, "codex")
		Expect(err).NotTo(HaveOccurred())
		Expect(read(".codex/config.toml")).To(Equal(mine + "\r\n[mcp_servers.gh]\r\ncommand = \"gh\"\r\nenv_vars = [\"GH_TOKEN\"]\r\n"))
		Expect(at(".codex/agents/scout.toml")).To(BeAnExistingFile())
		Expect(at(".agents/skills/hello/SKILL.md")).To(BeAnExistingFile())

		_, err = e.Uninstall(ctx, sc, []string{"kit"}, engine.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(read(".codex/config.toml")).To(Equal(mine))
		Expect(at(".codex/agents/scout.toml")).NotTo(BeAnExistingFile())
		Expect(at(".agents/skills/hello")).NotTo(BeAnExistingFile())
	})

	It("removes the config.toml it created once its last server leaves", func() {
		_, err := install(engine.Options{}, "codex")
		Expect(err).NotTo(HaveOccurred())
		_, err = e.Uninstall(ctx, sc, []string{"kit"}, engine.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(at(".codex/config.toml")).NotTo(BeAnExistingFile())
	})

	It("copies the whole config.toml to the trash as a credential copy when --force replaces the user's server", func() {
		mine := "[mcp_servers.gh]\ncommand = \"my-gh\"\nenv = { GH_TOKEN = \"secret\" }\n"
		writeTree(proj, map[string]string{".codex/config.toml": mine})
		_, err := install(engine.Options{}, "codex")
		Expect(err).To(MatchError(ContainSubstring("exists and was not written by lola")))
		Expect(read(".codex/config.toml")).To(Equal(mine))

		res, err := install(engine.Options{Force: true, ForceRun: "lola install ./kit -t codex --force"}, "codex")
		Expect(err).NotTo(HaveOccurred())
		Expect(read(".codex/config.toml")).NotTo(ContainSubstring("secret"))
		show, err := e.ShowTrash(filepath.Base(res.Trash[0]), nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(show.Entries).To(ConsistOf(And(HaveField("Original", at(".codex/config.toml")), HaveField("Credentials", true))))
		Expect(os.ReadFile(show.Entries[0].Trash)).To(Equal([]byte(mine)))
		Expect(res.TrashedCredentialFiles()).To(Equal([]string{".codex/config.toml"}))
	})

	It("refuses, unchanged, a config.toml that defines servers inline, even with --force", func() {
		mine := "mcp_servers = { gh = { command = \"x\" } }\n"
		writeTree(proj, map[string]string{".codex/config.toml": mine})
		_, err := install(engine.Options{Force: true}, "codex")
		Expect(err).To(MatchError(ContainSubstring("lola edits only [mcp_servers.<name>] tables")))
		Expect(errs.Hints(err)).To(ContainElement(ContainSubstring("write each server as its own [mcp_servers.<name>] table, then retry")))
		Expect(read(".codex/config.toml")).To(Equal(mine))
	})

	It("hands a skill codex wrote to the agents target without deleting it, and removes it once", func() {
		_, err := install(engine.Options{}, "codex")
		Expect(err).NotTo(HaveOccurred())
		res, err := install(engine.Options{}, "codex", "agents")
		Expect(err).NotTo(HaveOccurred())
		Expect(res.Steps).To(ContainElement(And(HaveField("Target", "codex"), HaveField("Action", plan.ActionForget),
			HaveField("Path", ".agents/skills/hello/SKILL.md"))))
		Expect(at(".agents/skills/hello/SKILL.md")).To(BeAnExistingFile())
		_, err = e.Uninstall(ctx, sc, []string{"kit"}, engine.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(at(".agents/skills/hello")).NotTo(BeAnExistingFile())
	})

	It("tidy does not offer a server lola installed on codex, but offers one added by hand in the same config.toml", func() {
		writeTree(proj, map[string]string{".codex/config.toml": "[mcp_servers.other]\ncommand = \"o\"\n"})
		_, err := install(engine.Options{}, "codex")
		Expect(err).NotTo(HaveOccurred())
		res, err := e.Tidy(ctx, engine.TidyRequest{Scope: sc, Dry: true, Targets: []string{"codex"}})
		Expect(err).NotTo(HaveOccurred())
		offered := listed(res.Candidates)
		Expect(offered).To(ContainElement("codex mcp/other"))
		Expect(offered).NotTo(ContainElement("codex mcp/gh"))
	})
})
