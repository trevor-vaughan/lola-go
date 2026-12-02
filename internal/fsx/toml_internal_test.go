package fsx

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("TOML server tables: reading an edit back", func() {
	BeforeEach(func() { testenv.Isolate() })

	const gh = "[mcp_servers.gh]\ncommand = \"a\"\n"

	DescribeTable("refuses an edit that does not read back as intended, saying the file was not changed",
		func(before, out, table, problem string) {
			l, err := locate([]byte(before), []string{"mcp_servers"})
			Expect(err).NotTo(HaveOccurred())
			var t []byte
			if table != "" {
				t = []byte(table)
			}
			_, err = verifyTOML(l, []byte(out), []string{"mcp_servers"}, "gh", t)
			Expect(err).To(MatchError(ContainSubstring(problem)))
			Expect(errs.Hints(err)).To(ContainElements(
				ContainSubstring("lola did not change the file"),
				ContainSubstring("please report it"),
			))
		},
		Entry("an edit that does not parse", gh, "[mcp_servers.gh\n", gh, "the edited file would not read back"),
		Entry("a delete that leaves the table", gh, gh, "", "would leave server gh in place"),
		Entry("a set that reads back other values", "", "[mcp_servers.gh]\ncommand = \"b\"\n", gh, "server gh would not read back as written"),
		Entry("a set that reads back an integer one off, beyond float precision", "",
			"[mcp_servers.gh]\nn = 9223372036854775806\n", "[mcp_servers.gh]\nn = 9223372036854775807\n",
			"server gh would not read back as written"),
		Entry("an edit that changes another setting", "model = 1\n", "model = 2\n"+gh, gh, "would change settings outside server gh"),
		Entry("an edit that turns a nan into a number", "x = nan\n", "x = 1.0\n"+gh, gh, "would change settings outside server gh"),
	)
})
