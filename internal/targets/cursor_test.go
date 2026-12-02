package targets_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("cursor", func() {
	c := builtin("cursor")
	var ctx target.PlanContext
	BeforeEach(func() {
		ctx = target.PlanContext{Scope: target.Project, Root: testenv.Isolate(), ContentDir: "/store/example/versions/abc/content",
			PluginRoot: "/proj/.lola/modules/example", PluginData: "/proj/.lola/plugin-data/example"}
	})
	plan1 := func(m *module.Module) ([]plan.Intent, []target.Finding) {
		ins, fs, err := c.Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		return ins, fs
	}

	It("places every kind but commands and runtime hooks at project scope", func() {
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".cursor/skills/review", ".cursor/skills/review/SKILL.md", ".cursor/agents/rev.md",
			".cursor/mcp.json/mcpServers/gh", ".cursor/rules/example/tone.mdc"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported hooks/hooks.json"}))
		p := byPath(ins)
		Expect(string(p[".cursor/skills/review/SKILL.md"].Data)).To(Equal("---\nname: review\ndescription: r\n---\nReview.\n"))
		Expect(string(p[".cursor/agents/rev.md"].Data)).To(Equal("---\ndescription: d\n---\nReview.\n"))
		Expect(p[".cursor/mcp.json/mcpServers/gh"].Value).To(MatchJSON(`{"command":"gh"}`))
		Expect(string(p[".cursor/rules/example/tone.mdc"].Data)).To(Equal("---\nalwaysApply: true\n---\nBe brief.\n"))
	})

	It("has no place for rules at user scope, where Cursor keeps user rules in its settings", func() {
		ctx.Scope = target.User
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".cursor/skills/review", ".cursor/skills/review/SKILL.md", ".cursor/agents/rev.md",
			".cursor/mcp.json/mcpServers/gh"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported tone", "skip kind-unsupported hooks/hooks.json"}))
		Expect(fs[1].Text).To(Equal("cursor has no place for rules at user scope"))
	})

	It("skips an agent whose tool list Cursor cannot enforce, and drops keys Cursor does not read", func() {
		ins, fs := plan1(&module.Module{Name: "example", Agents: []module.Agent{
			{Name: "rev", Doc: doc("---\ndescription: d\ntools: Read, Grep\n---\nx\n")},
			{Name: "tidy", Doc: doc("---\ndescription: d\ncolor: red\nreadonly: true\n---\nx\n")}}})
		Expect(codes(fs)).To(Equal([]string{"skip agent-tools-unenforceable rev", "warn frontmatter-key-dropped tidy"}))
		Expect(layoutOf(ins)).To(Equal([]string{".cursor/agents/tidy.md"}))
		Expect(string(ins[0].Data)).To(Equal("---\ndescription: d\nreadonly: true\n---\nx\n"))
	})

	It("is found by its binaries and set up where .cursor/ exists", func() {
		Expect(c.Probe().Binaries()).To(Equal([]string{"cursor", "cursor-agent"}))
		root := testenv.Isolate()
		Expect(c.Detect(target.Project, root)).To(BeFalse())
		Expect(os.MkdirAll(filepath.Join(root, ".cursor", "rules"), 0o755)).To(Succeed())
		Expect(c.Detect(target.Project, root)).To(BeTrue())
	})
})
