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

var _ = Describe("windsurf", func() {
	w := builtin("windsurf")
	var ctx target.PlanContext
	BeforeEach(func() {
		ctx = target.PlanContext{Scope: target.Project, Root: testenv.Isolate(), ContentDir: "/store/example/versions/abc/content",
			PluginRoot: "/proj/.lola/modules/example", PluginData: "/proj/.lola/plugin-data/example"}
	})
	plan1 := func(m *module.Module) ([]plan.Intent, []target.Finding) {
		ins, fs, err := w.Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		return ins, fs
	}

	It("places skills, workflows, MCP servers and flat rules under .devin at project scope", func() {
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".devin/skills/review", ".devin/skills/review/SKILL.md", ".devin/workflows/ship.md",
			".devin/mcp_config.json/mcpServers/gh", ".devin/rules/example-tone.md"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported rev", "skip kind-unsupported hooks/hooks.json"}))
		p := byPath(ins)
		Expect(p[".devin/mcp_config.json/mcpServers/gh"].Value).To(MatchJSON(`{"command":"gh"}`))
		Expect(string(p[".devin/rules/example-tone.md"].Data)).To(Equal("---\ntrigger: always_on\n---\nBe brief.\n"))
	})

	It("places user skills and MCP servers under ~/.config/devin and rules under ~/.devin, and has no place there for workflows", func() {
		ctx.Scope = target.User
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".config/devin/skills/review", ".config/devin/skills/review/SKILL.md",
			".config/devin/mcp_config.json/mcpServers/gh", ".devin/rules/example-tone.md"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported rev", "skip kind-unsupported hooks/hooks.json"}))
		Expect(fs[0].Text).To(Equal("windsurf has no place for commands at user scope"))
		Expect(fs[1].Text).To(Equal("windsurf has no place for agents"))
	})

	It("names a remote server's transport and turns environment references into ${env:VAR}", func() {
		ins, fs := plan1(&module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "ev", Transport: "sse", URL: "https://x/sse", Headers: map[string]string{"Authorization": "Bearer ${API_KEY}"}}}})
		Expect(ins[0].Value).To(MatchJSON(`{"url":"https://x/sse","transport":"sse","headers":{"Authorization":"Bearer ${env:API_KEY}"}}`))
		Expect(codes(fs)).To(Equal([]string{"info windsurf/env-reference ev"}))
	})

	It("is found by Devin Desktop's launchers and set up by .devin/ or the legacy .windsurf/", func() {
		Expect(w.Probe().Binaries()).To(Equal([]string{"devin-desktop", "windsurf"}))
		root := testenv.Isolate()
		Expect(w.Detect(target.Project, root)).To(BeFalse())
		Expect(os.MkdirAll(filepath.Join(root, ".windsurf", "rules"), 0o755)).To(Succeed())
		Expect(w.Detect(target.Project, root)).To(BeTrue())
	})
})
