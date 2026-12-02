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

var _ = Describe("copilot", func() {
	c := builtin("copilot")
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

	It("places every kind but runtime hooks under .github at project scope, MCP servers in .mcp.json in Claude's shape", func() {
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".github/skills/review", ".github/skills/review/SKILL.md", ".github/prompts/ship.prompt.md",
			".github/agents/rev.agent.md", ".mcp.json/mcpServers/gh", ".github/instructions/example-tone.instructions.md"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported hooks/hooks.json"}))
		p := byPath(ins)
		Expect(string(p[".github/prompts/ship.prompt.md"].Data)).To(Equal("---\ndescription: s\n---\nShip it.\n"))
		Expect(p[".mcp.json/mcpServers/gh"].Value).To(MatchJSON(`{"command":"gh"}`), "the bytes claude-code writes, so both can share the member")
		Expect(string(p[".github/instructions/example-tone.instructions.md"].Data)).To(Equal("---\napplyTo: '**'\n---\nBe brief.\n"))
	})

	It("places user-scope artifacts under ~/.copilot, and has no place there for prompt files", func() {
		ctx.Scope = target.User
		ins, fs := plan1(everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".copilot/skills/review", ".copilot/skills/review/SKILL.md", ".copilot/agents/rev.agent.md",
			".copilot/mcp-config.json/mcpServers/gh", ".copilot/instructions/example-tone.instructions.md"}))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported hooks/hooks.json"}))
		Expect(fs[0].Text).To(Equal("copilot has no place for commands at user scope"))
	})

	It("writes ~/.copilot/mcp-config.json in Copilot CLI's shape: a type, args and tools on every server, cwd kept", func() {
		ctx.Scope = target.User
		ins, fs := plan1(&module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "gh", Transport: "stdio", Command: "${PLUGIN_ROOT}/gh"},
			{Name: "db", Transport: "stdio", Command: "db", Args: []string{"--stdio"}, Env: map[string]string{"DB_HOST": "${DB_HOST:-x}"}, Cwd: "${PLUGIN_DATA}"},
			{Name: "api", Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"Authorization": "Bearer ${API_KEY}"}},
			{Name: "ev", Transport: "sse", URL: "https://x/sse"}}})
		Expect(fs).To(BeEmpty())
		p := byPath(ins)
		Expect(p[".copilot/mcp-config.json/mcpServers/gh"].Value).To(MatchJSON(`{"type":"local","command":"/proj/.lola/modules/example/gh","args":[],"tools":["*"]}`))
		Expect(p[".copilot/mcp-config.json/mcpServers/db"].Value).To(MatchJSON(
			`{"type":"local","command":"db","args":["--stdio"],"env":{"DB_HOST":"${DB_HOST:-x}"},"cwd":"/proj/.lola/plugin-data/example","tools":["*"]}`))
		Expect(p[".copilot/mcp-config.json/mcpServers/api"].Value).To(MatchJSON(
			`{"type":"http","url":"https://x/mcp","headers":{"Authorization":"Bearer ${API_KEY}"},"tools":["*"]}`))
		Expect(p[".copilot/mcp-config.json/mcpServers/ev"].Value).To(MatchJSON(`{"type":"sse","url":"https://x/sse","tools":["*"]}`))
	})

	It("warns that a prompt file's shell and placeholders reach the model as written", func() {
		_, fs := plan1(&module.Module{Name: "example", Commands: []module.Command{{Name: "ship", Doc: doc("Ship !`git status` to $1\n")}}})
		Expect(codes(fs)).To(Equal([]string{"warn command-shell-dropped ship", "warn command-arguments-dropped ship"}))
	})

	It("drops the MCP servers of an agent's frontmatter, which Copilot would start without consent", func() {
		ins, fs := plan1(&module.Module{Name: "example", Agents: []module.Agent{
			{Name: "rev", Doc: doc("---\ndescription: d\ntools: Read, Grep\nmcp-servers: {x: {command: x}}\n---\nx\n")}}})
		Expect(codes(fs)).To(Equal([]string{"warn frontmatter-key-dropped rev"}))
		Expect(string(ins[0].Data)).To(Equal("---\ndescription: d\ntools: Read, Grep\n---\nx\n"))
	})

	It("is set up by Copilot's own files under .github, never by .github alone", func() {
		Expect(c.Probe().Binaries()).To(Equal([]string{"copilot"}))
		root := testenv.Isolate()
		Expect(os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o755)).To(Succeed())
		Expect(c.Detect(target.Project, root)).To(BeFalse())
		Expect(os.WriteFile(filepath.Join(root, ".github", "copilot-instructions.md"), []byte("x\n"), 0o644)).To(Succeed())
		Expect(c.Detect(target.Project, root)).To(BeTrue())
	})

	DescribeTable("is set up by each of Copilot's own locations",
		func(scope target.Scope, marker string) {
			root := testenv.Isolate()
			Expect(c.Detect(scope, root)).To(BeFalse())
			Expect(os.MkdirAll(filepath.Join(root, marker), 0o755)).To(Succeed())
			Expect(c.Detect(scope, root)).To(BeTrue())
		},
		Entry(".github/instructions/", target.Project, ".github/instructions"),
		Entry(".github/prompts/", target.Project, ".github/prompts"),
		Entry(".github/agents/", target.Project, ".github/agents"),
		Entry(".github/skills/", target.Project, ".github/skills"),
		Entry("~/.copilot/", target.User, ".copilot"),
	)
})
