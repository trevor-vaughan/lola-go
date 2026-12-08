package engine_test

import (
	"context"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/targets"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("openclaw", func() {
	var (
		tmp, home, ws, kit string
		e                  *engine.Engine
		user, project      engine.Scope
		ctx                = context.Background()
	)
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		writeTree(filepath.Join(tmp, "bin"), map[string]string{})
		Expect(os.WriteFile(filepath.Join(tmp, "bin", "openclaw"), []byte("#!/bin/sh\necho 'OpenClaw 2026.12.3 (9ed864e)'\n"), 0o755)).To(Succeed())
		p, err := paths.Resolve(os.Getenv)
		Expect(err).NotTo(HaveOccurred())
		e = engine.New(p, targets.Builtin())
		home, kit = p.Home, filepath.Join(tmp, "src", "kit")
		ws = filepath.Join(home, ".openclaw", "workspace-foo")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\n",
			"skills/hello/SKILL.md":     "---\ndescription: Say hello\n---\nHello.\n",
			"skills/hello/ref/notes.md": "Notes.\n",
			"commands/ship.md":          "---\ndescription: Ship\n---\nShip it.\n",
			"agents/scout.md":           "---\ndescription: Scouts\n---\nLook.\n",
			"rules/tone.md":             "Be brief.\n",
			"mcps.json":                 `{"mcpServers":{"gh":{"command":"gh"}}}`})
		Expect(os.MkdirAll(home, 0o755)).To(Succeed())
		user, project = engine.Scope{Kind: target.User}, engine.Scope{Kind: target.Project, ProjectDir: ws}
	})
	install := func(sc engine.Scope, ts ...string) (*engine.Result, error) {
		return e.Install(ctx, sc, home, []engine.InstallRequest{{Arg: kit}}, engine.Options{Targets: ts})
	}
	names := func(dir string) []string {
		GinkgoHelper()
		ents, err := os.ReadDir(dir)
		Expect(err).NotTo(HaveOccurred())
		out := []string{}
		for _, d := range ents {
			out = append(out, d.Name())
		}
		return out
	}
	unplaced := func(kind, name string) OmegaMatcher {
		return And(HaveField("Target", "openclaw"), HaveField("Code", "kind-unsupported"), HaveField("Artifact", name),
			HaveField("Severity", target.SeveritySkip), HaveField("Text", Equal("openclaw has no place for "+kind+"s: OpenClaw reads skills only")))
	}

	It("installs a skill with its files into ~/.openclaw/workspace/skills at user scope, says why the rest has no place, and uninstall removes it", func() {
		res, err := install(user, "openclaw")
		Expect(err).NotTo(HaveOccurred())
		skill := filepath.Join(home, ".openclaw", "workspace", "skills", "hello")
		Expect(os.ReadFile(filepath.Join(skill, "SKILL.md"))).To(Equal([]byte("---\ndescription: Say hello\n---\nHello.\n")))
		Expect(os.ReadFile(filepath.Join(skill, "ref", "notes.md"))).To(Equal([]byte("Notes.\n")))
		Expect(res.Findings).To(ContainElements(unplaced("command", "ship"), unplaced("agent", "scout"), unplaced("mcp", "gh"), unplaced("rule", "tone")))
		Expect(names(filepath.Join(home, ".openclaw"))).To(Equal([]string{"workspace"}), "nothing else is written")
		Expect(names(filepath.Join(home, ".openclaw", "workspace"))).To(Equal([]string{"skills"}))
		Expect(names(skill)).To(Equal([]string{"SKILL.md", "ref"}))

		_, err = e.Uninstall(ctx, user, []string{"kit"}, engine.Options{})
		Expect(err).NotTo(HaveOccurred())
		Expect(skill).NotTo(BeAnExistingFile())
	})

	It("installs into the workspace a project scope names, as the Python lola's --workspace did", func() {
		writeTree(ws, map[string]string{"SOUL.md": "Calm.\n"})
		_, err := install(project, "openclaw")
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.Join(ws, "skills", "hello", "SKILL.md")).To(BeAnExistingFile())
		Expect(filepath.Join(ws, "skills", "hello", "ref", "notes.md")).To(BeAnExistingFile())
	})

	It("leaves a skill to agents when both are named, with a finding that says so", func() {
		res, err := install(user, "agents", "openclaw")
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.Join(home, ".agents", "skills", "hello", "SKILL.md")).To(BeAnExistingFile())
		Expect(filepath.Join(home, ".openclaw", "workspace", "skills", "hello")).NotTo(BeAnExistingFile())
		Expect(res.Findings).To(ContainElement(And(HaveField("Target", "openclaw"), HaveField("Code", "skill-via-agents"), HaveField("Artifact", "hello"),
			HaveField("Text", "delivered through .agents/skills, which openclaw reads"))))
	})

	It("leaves a skill to agents in a workspace too: one copy, in <workspace>/.agents/skills", func() {
		writeTree(ws, map[string]string{"SOUL.md": "Calm.\n"})
		res, err := install(project, "agents", "openclaw")
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.Join(ws, ".agents", "skills", "hello", "SKILL.md")).To(BeAnExistingFile())
		Expect(filepath.Join(ws, "skills")).NotTo(BeAnExistingFile())
		Expect(res.Findings).To(ContainElement(And(HaveField("Target", "openclaw"), HaveField("Code", "skill-via-agents"), HaveField("Artifact", "hello"))))
	})

	It("is chosen without -t where it is set up: ~/.openclaw/ at user scope, a workspace's SOUL.md at project scope, never a plain repository", func() {
		here := func(sc engine.Scope) []string {
			GinkgoHelper()
			c, err := e.DefaultTargets(sc, nil, engine.TargetRequest{})
			Expect(err).NotTo(HaveOccurred())
			return c.Here()
		}
		Expect(here(user)).To(BeEmpty())
		Expect(os.MkdirAll(filepath.Join(home, ".openclaw"), 0o755)).To(Succeed())
		Expect(here(user)).To(Equal([]string{"openclaw"}))

		repo := engine.Scope{Kind: target.Project, ProjectDir: filepath.Join(tmp, "repo")}
		writeTree(repo.ProjectDir, map[string]string{"AGENTS.md": "Rules.\n", "skills/x/SKILL.md": "---\ndescription: x\n---\nX.\n"})
		Expect(here(repo)).To(BeEmpty())

		writeTree(ws, map[string]string{"SOUL.md": "Calm.\n", "AGENTS.md": "Rules.\n"})
		Expect(here(project)).To(Equal([]string{"openclaw"}))
		_, err := install(project, here(project)...)
		Expect(err).NotTo(HaveOccurred())
		Expect(filepath.Join(ws, "skills", "hello", "SKILL.md")).To(BeAnExistingFile())
	})
})
