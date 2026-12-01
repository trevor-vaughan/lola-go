package targets_test

import (
	"encoding/json"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("codex", func() {
	c := builtin("codex")
	every := func() *module.Module {
		return &module.Module{Name: "example",
			Skills:       []module.Skill{{Name: "review", Dir: "skills/review", Doc: doc("---\ndescription: Review\n---\nReview.\n")}},
			Commands:     []module.Command{{Name: "ship", Doc: doc("---\ndescription: Ship\nargument-hint: '[branch]'\n---\nShip $0 now.\n")}},
			Agents:       []module.Agent{{Name: "scout", Doc: doc("---\ndescription: Scouts\nsandbox_mode: read-only\n---\nLook.\n")}},
			MCPServers:   []module.MCPServer{{Name: "gh", Transport: module.TransportStdio, Command: "gh"}},
			Rules:        []module.Rule{{Name: "style", Body: "Be brief.\n"}},
			RuntimeHooks: []module.RuntimeHookSet{{Hooks: json.RawMessage(`{"Stop":[]}`)}},
		}
	}
	planAt := func(scope target.Scope) ([]plan.Intent, []target.Finding) {
		GinkgoHelper()
		ins, fs, err := c.Plan(every(), target.PlanContext{Scope: scope, Root: testenv.Isolate(), ContentDir: "/c", PluginRoot: "/p", PluginData: "/d"})
		Expect(err).NotTo(HaveOccurred())
		return ins, fs
	}

	It("writes skills, agents and servers at project scope, and says where commands, rules and hooks go", func() {
		ins, fs := planAt(target.Project)
		p := byPath(ins)
		Expect(p).To(HaveKey(".agents/skills/review/SKILL.md"))
		Expect(p).To(HaveKey(".codex/agents/scout.toml"))
		Expect(string(p[".codex/agents/scout.toml"].Data)).To(Equal("description = \"Scouts\"\ndeveloper_instructions = \"Look.\\n\"\nname = \"scout\"\nsandbox_mode = \"read-only\"\n"))
		Expect(p).To(HaveKey(".codex/config.toml/mcp_servers/gh"))
		Expect(p[".codex/config.toml/mcp_servers/gh"].Op).To(Equal(plan.OpSetTOML))
		Expect(p).NotTo(HaveKey(".codex/prompts/ship.md"))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported style", "skip kind-unsupported inline"}))
		Expect(fs[0].Text).To(Equal("codex has no place for commands at project scope"))
		Expect(fs[1].Text).To(Equal("codex has no place for rules: Codex reads rules from AGENTS.md, which lola never edits"))
	})

	It("writes prompts too at user scope, numbering Claude's placeholders from 1", func() {
		ins, fs := planAt(target.User)
		p := byPath(ins)
		Expect(string(p[".codex/prompts/ship.md"].Data)).To(Equal(doc("---\ndescription: Ship\nargument-hint: '[branch]'\n---\nShip $1 now.\n").Render()))
		Expect(p).To(HaveKey(".codex/agents/scout.toml"))
		Expect(p).To(HaveKey(".codex/config.toml/mcp_servers/gh"))
		Expect(codes(fs)).To(Equal([]string{"warn codex/arguments-renumbered ship", "skip kind-unsupported style", "skip kind-unsupported inline"}))
	})

	It("is found by its directory and its command", func() {
		root := testenv.Isolate()
		Expect(c.Detect(target.Project, root)).To(BeFalse())
		Expect(os.MkdirAll(filepath.Join(root, ".codex"), 0o755)).To(Succeed())
		Expect(c.Detect(target.Project, root)).To(BeTrue())
		Expect(c.Probe().Binaries()).To(Equal([]string{"codex"}))
	})
})
