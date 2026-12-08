//go:build unix

package module_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/targets"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("the Agent Plugins adapter on unix", func() {
	It("fails on an mcp.json it cannot read, rather than caching the package without its MCP servers", func() {
		if os.Geteuid() == 0 {
			Skip("root reads a file whatever its mode")
		}
		root := filepath.Join(testenv.Isolate(), "package")
		write(root, map[string]string{
			"plugin.json":       `{"$schema":"https://agent-plugins.org/schemas/1.0.0/plugin.schema.json","name":"p"}`,
			"skills/s/SKILL.md": "---\nname: s\ndescription: d\n---\nGo.\n",
			"mcp.json":          `{"$schema":"https://agent-plugins.org/schemas/1.0.0/mcp.schema.json","mcpServers":{}}`,
		})
		Expect(os.Chmod(filepath.Join(root, "mcp.json"), 0)).To(Succeed())
		_, err := module.Detect(root, "fallback", targets.Builtin().IDs())
		Expect(err).To(MatchError("mcp.json: permission denied"))
		Expect(errs.Hints(err)).To(Equal([]string{"check that the path can be read"}))
	})
})
