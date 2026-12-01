package fsx_test

import (
	"errors"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/fsx"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("TOML server tables: reading", func() {
	BeforeEach(func() { testenv.Isolate() })

	const split = "[mcp_servers.x]\ncommand = \"c\"\nargs = [\"1\"]\n[mcp_servers.y]\ncommand = \"y\"\n[mcp_servers.x.env]\nA = \"1\"\n"

	It("reads a table and its subtables, wherever they are, as canonical JSON", func() {
		v, found, err := fsx.TOMLGet([]byte(split), "/mcp_servers/x")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(string(v)).To(Equal(`{"args":["1"],"command":"c","env":{"A":"1"}}`))
	})

	It("reports a missing table as not found", func() {
		_, found, err := fsx.TOMLGet([]byte("model = \"o3\"\n"), "/mcp_servers/x")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeFalse())
	})

	It("lists the servers in the order they first appear, quoted names unquoted", func() {
		src := split + "[mcp_servers.'my.srv']\nurl = \"https://x\"\n"
		ms, err := fsx.TOMLMembers([]byte(src), "/mcp_servers")
		Expect(err).NotTo(HaveOccurred())
		Expect(ms).To(Equal([]fsx.JSONMember{
			{Name: "x", Value: []byte(`{"args":["1"],"command":"c","env":{"A":"1"}}`)},
			{Name: "y", Value: []byte(`{"command":"y"}`)},
			{Name: "my.srv", Value: []byte(`{"url":"https://x"}`)},
		}))
	})

	It("reads through a BOM and CRLF line endings", func() {
		v, found, err := fsx.TOMLGet([]byte("\ufeffmodel = 1\r\n[mcp_servers.x]\r\ncommand = \"c\"\r\n"), "/mcp_servers/x")
		Expect(err).NotTo(HaveOccurred())
		Expect(found).To(BeTrue())
		Expect(string(v)).To(Equal(`{"command":"c"}`))
	})

	It("ignores dotted keys and tables that only share the name elsewhere", func() {
		src := "[tui]\nnotifications.x = true\n[profiles.p.mcp_servers.z]\ncommand = \"z\"\n[mcp_servers]\n"
		ms, err := fsx.TOMLMembers([]byte(src), "/mcp_servers")
		Expect(err).NotTo(HaveOccurred())
		Expect(ms).To(BeEmpty())
	})

	It("names TOML files by extension, ignoring case", func() {
		Expect(fsx.IsTOML(".codex/config.toml")).To(BeTrue())
		Expect(fsx.IsTOML("C.TOML")).To(BeTrue())
		Expect(fsx.IsTOML(".mcp.json")).To(BeFalse())
	})

	DescribeTable("refuses a file whose servers it cannot edit in place, saying what it found",
		func(src, reason string) {
			_, _, err := fsx.TOMLGet([]byte(src), "/mcp_servers/x")
			var r *fsx.TOMLRefusal
			Expect(errors.As(err, &r)).To(BeTrue(), "want a *TOMLRefusal, got %v", err)
			Expect(r.Reason).To(ContainSubstring(reason))
			_, err = fsx.TOMLMembers([]byte(src), "/mcp_servers")
			Expect(errors.As(err, &r)).To(BeTrue())
		},
		Entry("an inline server map", "mcp_servers = { x = { command = \"x\" } }\n", "mcp_servers is written as an inline value"),
		Entry("an inline server", "[mcp_servers]\nx = { command = \"x\" }\n", "server x is written inline in [mcp_servers]"),
		Entry("dotted keys at the root", "mcp_servers.x.command = \"x\"\n", "dotted key mcp_servers.x.command defines part of mcp_servers"),
		Entry("dotted keys in a server", "[mcp_servers.x]\nenv.A = \"1\"\n", "dotted key env.A defines part of mcp_servers"),
		Entry("an array of server tables", "[[mcp_servers]]\nname = \"x\"\n", "[[mcp_servers]] makes mcp_servers an array of tables"),
		Entry("a name defined twice", "[mcp_servers.x]\ncommand = \"a\"\n[mcp_servers.\"x\"]\ncommand = \"b\"\n", "server x is defined twice"),
	)

	It("says a file that is not TOML does not parse, without refusing it as a layout", func() {
		_, _, err := fsx.TOMLGet([]byte("[mcp_servers.x\n"), "/mcp_servers/x")
		Expect(err).To(MatchError(ContainSubstring("does not parse as TOML")))
		var r *fsx.TOMLRefusal
		Expect(errors.As(err, &r)).To(BeFalse())
		_, _, err = fsx.TOMLGet([]byte("a = 1\na = 2\n"), "/mcp_servers/x")
		Expect(err).To(MatchError(ContainSubstring("does not parse as TOML")), "duplicate keys are a decode error")
	})

	It("needs a pointer to a table under a table", func() {
		_, _, err := fsx.TOMLGet([]byte(""), "/mcp_servers")
		Expect(err).To(MatchError(ContainSubstring("names no table under a table")))
	})
})

var _ = Describe("TOML server tables: editing", func() {
	BeforeEach(func() { testenv.Isolate() })

	DescribeTable("TOMLSet writes one table and keeps every other byte",
		func(src, ptr, val, want string) {
			got, err := fsx.TOMLSet([]byte(src), ptr, []byte(val))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(got)).To(Equal(want))
		},
		Entry("into an empty file", "", "/mcp_servers/gh", `{"command":"npx"}`,
			"[mcp_servers.gh]\ncommand = \"npx\"\n"),
		Entry("after the user's settings, with a blank line", "model = \"o3\"\n", "/mcp_servers/gh", `{"command":"npx"}`,
			"model = \"o3\"\n\n[mcp_servers.gh]\ncommand = \"npx\"\n"),
		Entry("after a last line with no line break, ending it", "model = \"o3\"", "/mcp_servers/gh", `{"command":"npx"}`,
			"model = \"o3\"\n\n[mcp_servers.gh]\ncommand = \"npx\"\n"),
		Entry("in the file's CRLF style, after its BOM", "\ufeffa = 1\r\n", "/mcp_servers/gh", `{"command":"npx"}`,
			"\ufeffa = 1\r\n\r\n[mcp_servers.gh]\r\ncommand = \"npx\"\r\n"),
		Entry("quoting a name that needs it", "", "/mcp_servers/my.srv", `{"url":"https://x"}`,
			"[mcp_servers.\"my.srv\"]\nurl = \"https://x\"\n"),
		Entry("with sorted keys, arrays and inline tables", "", "/mcp_servers/gh", `{"env":{"B C":"2","A":"1"},"command":"x","args":[],"on":true,"n":3}`,
			"[mcp_servers.gh]\nargs = []\ncommand = \"x\"\nenv = { A = \"1\", \"B C\" = \"2\" }\nn = 3\non = true\n"),
		Entry("escaping strings", "", "/mcp_servers/gh", `{"command":"a\"b\\c\nd\u0001"}`,
			"[mcp_servers.gh]\ncommand = \"a\\\"b\\\\c\\nd\\u0001\"\n"),
		Entry("in place of the old table, keeping comments and neighbours",
			"[mcp_servers.a]\ncommand = \"a\"\n# about b\n[mcp_servers.b]\ncommand = \"old\" # mine\n\n[mcp_servers.c]\ncommand = \"c\"\n",
			"/mcp_servers/b", `{"command":"new"}`,
			"[mcp_servers.a]\ncommand = \"a\"\n# about b\n[mcp_servers.b]\ncommand = \"new\"\n\n[mcp_servers.c]\ncommand = \"c\"\n"),
		Entry("in place of a table split by another, removing its later part",
			"[mcp_servers.a]\ncommand = \"a\"\n[mcp_servers.b]\ncommand = \"b\"\n[mcp_servers.a.env]\nT = \"1\"\n",
			"/mcp_servers/a", `{"command":"z"}`,
			"[mcp_servers.a]\ncommand = \"z\"\n[mcp_servers.b]\ncommand = \"b\"\n"),
		Entry("in place of a table in a CRLF file with a BOM, keeping the comment above the next header",
			"\ufeff# top\r\n[mcp_servers.a]\r\ncommand = \"a\"\r\n# about b\r\n[mcp_servers.b]\r\ncommand = \"b\"\r\n",
			"/mcp_servers/a", `{"command":"z"}`,
			"\ufeff# top\r\n[mcp_servers.a]\r\ncommand = \"z\"\r\n# about b\r\n[mcp_servers.b]\r\ncommand = \"b\"\r\n"),
		Entry("in place of a table at the start of a file with a BOM",
			"\ufeff[mcp_servers.a]\ncommand = \"a\"\n", "/mcp_servers/a", `{"command":"z"}`,
			"\ufeff[mcp_servers.a]\ncommand = \"z\"\n"),
		Entry("in place of a table whose subtables interleave with another's, keeping the other whole",
			"[mcp_servers.a]\ncommand = \"a\"\n# b's\n[mcp_servers.b]\ncommand = \"b\"\n# a's env\n[mcp_servers.a.env]\nT = \"1\"\n# b's env\n[mcp_servers.b.env]\nU = \"2\"\n# end\n",
			"/mcp_servers/a", `{"command":"z","env":{"T":"9"}}`,
			"[mcp_servers.a]\ncommand = \"z\"\nenv = { T = \"9\" }\n# b's\n[mcp_servers.b]\ncommand = \"b\"\n# a's env\n# b's env\n[mcp_servers.b.env]\nU = \"2\"\n# end\n"),
	)

	DescribeTable("TOMLDelete removes every part of one table and keeps every other byte",
		func(src, ptr, want string) {
			got, err := fsx.TOMLDelete([]byte(src), ptr)
			Expect(err).NotTo(HaveOccurred())
			Expect(string(got)).To(Equal(want))
		},
		Entry("the last table, with the blank line TOMLSet put before it",
			"model = 1\n\n[mcp_servers.gh]\ncommand = \"x\"\n", "/mcp_servers/gh", "model = 1\n"),
		Entry("a table between blank lines, leaving one",
			"a = 1\n\n[mcp_servers.x]\ncommand = \"x\"\n\n[mcp_servers.y]\ncommand = \"y\"\n", "/mcp_servers/x",
			"a = 1\n\n[mcp_servers.y]\ncommand = \"y\"\n"),
		Entry("keeps the comments around a removed table",
			"# above\n[mcp_servers.x]\ncommand = \"x\" # same line\n# below\n[mcp_servers.y]\ncommand = \"y\"\n", "/mcp_servers/x",
			"# above\n# below\n[mcp_servers.y]\ncommand = \"y\"\n"),
		Entry("a table split by another",
			"[mcp_servers.a]\ncommand = \"a\"\n[mcp_servers.b]\ncommand = \"b\"\n[mcp_servers.a.env]\nT = \"1\"\n", "/mcp_servers/a",
			"[mcp_servers.b]\ncommand = \"b\"\n"),
		Entry("in CRLF after a BOM", "\ufeffa = 1\r\n\r\n[mcp_servers.gh]\r\ncommand = \"x\"\r\n", "/mcp_servers/gh", "\ufeffa = 1\r\n"),
		Entry("a table whose multi-line string looks like a header",
			"[mcp_servers.x]\ncommand = \"\"\"\nline\n[not.a.table]\n\"\"\"\n[mcp_servers.y]\ncommand = \"y\"\n", "/mcp_servers/x",
			"[mcp_servers.y]\ncommand = \"y\"\n"),
		Entry("a name written as a literal string", "[mcp_servers.'my.srv']\nurl = \"u\"\n", "/mcp_servers/my.srv", ""),
		Entry("and keeps the user's [mcp_servers] header", "[mcp_servers]\n[mcp_servers.x]\ncommand = \"x\"\n", "/mcp_servers/x", "[mcp_servers]\n"),
		Entry("nothing when the table is absent", "a = 1\n", "/mcp_servers/x", "a = 1\n"),
		Entry("the first table of a CRLF file after its BOM, keeping the comment above the next header",
			"\ufeff[mcp_servers.x]\r\ncommand = \"x\"\r\n# about y\r\n[mcp_servers.y]\r\ncommand = \"y\"\r\n", "/mcp_servers/x",
			"\ufeff# about y\r\n[mcp_servers.y]\r\ncommand = \"y\"\r\n"),
		Entry("a table whose subtables interleave with another's, keeping the other whole",
			"[mcp_servers.a]\ncommand = \"a\"\n# b's\n[mcp_servers.b]\ncommand = \"b\"\n[mcp_servers.a.env]\nT = \"1\"\n# b's env\n[mcp_servers.b.env]\nU = \"2\"\n",
			"/mcp_servers/a",
			"# b's\n[mcp_servers.b]\ncommand = \"b\"\n# b's env\n[mcp_servers.b.env]\nU = \"2\"\n"),
	)

	It("restores the user's file byte for byte after a set and a delete", func() {
		mine := "\ufeff# codex\r\nmodel = \"o3\"\r\n\r\n[mcp_servers.mine]\r\ncommand = \"m\" # keep\r\n# trailing\r\n"
		set, err := fsx.TOMLSet([]byte(mine), "/mcp_servers/gh", []byte(`{"command":"npx","args":["-y"]}`))
		Expect(err).NotTo(HaveOccurred())
		got, err := fsx.TOMLDelete(set, "/mcp_servers/gh")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(got)).To(Equal(mine))
	})

	DescribeTable("TOMLSet refuses a value TOML cannot hold as lola writes it",
		func(val, problem string) {
			_, err := fsx.TOMLSet(nil, "/mcp_servers/gh", []byte(val))
			Expect(err).To(MatchError(ContainSubstring(problem)))
		},
		Entry("not an object", `"x"`, "from a JSON object"),
		Entry("a null", `{"a":null}`, "TOML has no null"),
		Entry("a fraction", `{"a":1.5}`, "not an integer"),
		Entry("an integer beyond 64 bits", `{"a":9223372036854775808}`, "not an integer"),
		Entry("a large float", `{"a":1e300}`, "not an integer"),
		Entry("an object with more after it", `{"a":1} {}`, "nothing after it"),
	)

	DescribeTable("TOMLSet writes integers as TOML reads them back",
		func(val, want string) {
			got, err := fsx.TOMLSet(nil, "/mcp_servers/gh", []byte(val))
			Expect(err).NotTo(HaveOccurred())
			Expect(string(got)).To(Equal(want))
		},
		Entry("-0 as 0", `{"n":-0}`, "[mcp_servers.gh]\nn = 0\n"),
		Entry("the largest 64-bit integer", `{"n":9223372036854775807}`, "[mcp_servers.gh]\nn = 9223372036854775807\n"),
		Entry("the smallest 64-bit integer", `{"n":-9223372036854775808}`, "[mcp_servers.gh]\nn = -9223372036854775808\n"),
	)

	It("edits a file holding a nan, keeping it", func() {
		mine := "x = nan\ny = -nan\n"
		set, err := fsx.TOMLSet([]byte(mine), "/mcp_servers/gh", []byte(`{"command":"npx"}`))
		Expect(err).NotTo(HaveOccurred())
		Expect(string(set)).To(Equal(mine + "\n[mcp_servers.gh]\ncommand = \"npx\"\n"))
		got, err := fsx.TOMLDelete(set, "/mcp_servers/gh")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(got)).To(Equal(mine))
	})

	It("refuses to edit a file it cannot edit in place", func() {
		_, err := fsx.TOMLSet([]byte("mcp_servers = {}\n"), "/mcp_servers/gh", []byte(`{"command":"x"}`))
		var r *fsx.TOMLRefusal
		Expect(errors.As(err, &r)).To(BeTrue())
		_, err = fsx.TOMLDelete([]byte("[[mcp_servers]]\n"), "/mcp_servers/gh")
		Expect(errors.As(err, &r)).To(BeTrue())
	})
})
