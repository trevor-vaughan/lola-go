package spec_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/target/spec"
	"github.com/trevor-vaughan/lola-go/internal/targetspec"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

const tool = `id: tool
readers: skills for Tool
kind_unsupported_note: tool places skills only
roots: {project: "{project}", user: "{config_home}/tool"}
detect:
  project: {any: [.tool/]}
  user: {dir: .}
eras:
  - since: "1.0"
    layout:
      skill: {mech: agentskills-dir, path: skills}
    kinds:
      skill: {unknown_keys: keep}
`

var _ = Describe("a target built from a spec", func() {
	var t spec.Target
	BeforeEach(func() {
		testenv.Isolate()
		s, err := targetspec.Parse("tool.yaml", []byte(tool))
		Expect(err).NotTo(HaveOccurred())
		t = spec.New(s)
	})

	It("roots at the spec's scope roots", func() {
		p := paths.Paths{Home: "/h", ConfigHome: "/c/"}
		Expect(t.Root(target.User, "/proj", p)).To(Equal("/c/tool"))
		Expect(t.Root(target.Project, "/proj", p)).To(Equal("/proj"))
	})

	It("detects a user root that is a directory, and not one that is missing", func() {
		root := testenv.Isolate()
		Expect(t.Detect(target.User, root)).To(BeTrue())
		Expect(t.Detect(target.User, filepath.Join(root, "missing"))).To(BeFalse())
	})

	It("detects a project by its marker directory", func() {
		root := testenv.Isolate()
		Expect(t.Detect(target.Project, root)).To(BeFalse())
		Expect(os.MkdirAll(filepath.Join(root, ".tool", "x"), 0o755)).To(Succeed())
		Expect(t.Detect(target.Project, root)).To(BeTrue())
	})

	It("reports a kind its layout lacks as unsupported, with the spec's note", func() {
		m := &module.Module{Name: "example", Commands: []module.Command{{Name: "ship"}}}
		ins, finds, err := t.Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(BeEmpty())
		Expect(finds).To(HaveLen(1))
		Expect(finds[0].Code).To(Equal("kind-unsupported"))
		Expect(finds[0].Text).To(HaveSuffix(": tool places skills only"))
	})

	It("writes each rule as its own file when the layout has no concat", func() {
		const ruled = `id: ruled
readers: rules for Ruled
roots: {project: "{project}", user: "{home}"}
detect:
  project: {any: [.ruled/]}
  user: {any: [.ruled/]}
eras:
  - since: "1.0"
    layout:
      rule: {mech: rules-dir, path: .ruled/lola}
    kinds:
      rule: {}
`
		s, err := targetspec.Parse("ruled.yaml", []byte(ruled))
		Expect(err).NotTo(HaveOccurred())
		m := &module.Module{Name: "example", Rules: []module.Rule{{Name: "style", Body: "Prefer small diffs.\n"}, {Name: "tone", Body: "Be brief.\n"}}}
		ins, finds, err := spec.New(s).Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
		Expect(err).NotTo(HaveOccurred())
		Expect(finds).To(BeEmpty())
		Expect(ins).To(HaveLen(2))
		Expect(ins[0].Path).To(Equal(".ruled/lola/example/style.md"))
		Expect(string(ins[0].Data)).To(Equal(module.Doc{Body: "Prefer small diffs.\n"}.Render()))
		Expect(ins[1].Path).To(Equal(".ruled/lola/example/tone.md"))
		Expect(string(ins[1].Data)).To(Equal(module.Doc{Body: "Be brief.\n"}.Render()))
	})

	It("maps every probe, in order, to a method", func() {
		const probed = `id: probed
probe:
  - file: {path: "{config_home}/probed/state.json", pointer: /version}
  - exec: {binaries: [probed, probed-cli], args: [--version], match: 'v(\d+\.\d+\.\d+)'}
roots: {project: "{project}", user: "{home}"}
detect:
  project: {any: [.probed/]}
  user: {any: [.probed/]}
eras:
  - since: "1.0"
    layout:
      skill: {mech: agentskills-dir, path: skills}
`
		s, err := targetspec.Parse("probed.yaml", []byte(probed))
		Expect(err).NotTo(HaveOccurred())
		p := spec.New(s).Probe()
		Expect(p.Methods).To(HaveLen(2))
		file, run := p.Methods[0], p.Methods[1]
		Expect(file.File(paths.Paths{Home: "/h", ConfigHome: "/c", DataHome: "/d"})).To(Equal(filepath.Join("/c", "probed", "state.json")))
		Expect(file.Pointer).To(Equal("/version"))
		Expect(file.Match).To(BeNil())
		Expect(file.Binaries).To(BeEmpty())
		Expect(run.File).To(BeNil())
		Expect(run.Binaries).To(Equal([]string{"probed", "probed-cli"}))
		Expect(run.Args).To(Equal([]string{"--version"}))
		Expect(run.Match.FindStringSubmatch("probed v1.2.3")).To(Equal([]string{"v1.2.3", "1.2.3"}))
		Expect(p.Binaries()).To(Equal([]string{"probed", "probed-cli"}))
		Expect(p.Readers).To(BeEmpty())
	})

	It("has no binaries when it probes no binary", func() {
		Expect(t.Probe().Methods).To(BeEmpty())
		Expect(t.Probe().Binaries()).To(BeEmpty())
		Expect(target.NoBinary(t)).To(BeTrue())
	})

	It("places a kind only at the scopes its entry lists, and reports it as unsupported at the other", func() {
		const scoped = `id: scoped
readers: rules for Scoped
roots: {project: "{project}", user: "{home}"}
detect:
  project: {any: [.scoped/]}
  user: {any: [.scoped/]}
eras:
  - since: "1.0"
    layout:
      rule: {mech: rules-dir, path: .scoped/rules, scopes: [project]}
      agent: {mech: markdown-file, path: .scoped/agents, ext: .md, scopes: [user]}
`
		s, err := targetspec.Parse("scoped.yaml", []byte(scoped))
		Expect(err).NotTo(HaveOccurred())
		st := spec.New(s)
		m := &module.Module{Name: "example", Rules: []module.Rule{{Name: "tone", Body: "Be brief.\n"}},
			Agents: []module.Agent{{Name: "rev", Doc: module.Doc{Body: "Review.\n"}}}}
		unsupported := func(kind, name, scope string) target.Finding {
			return target.Finding{Severity: target.SeveritySkip, Target: "scoped", Kind: kind, Artifact: name, Code: "kind-unsupported",
				Text: "scoped has no place for " + kind + "s at " + scope + " scope", Class: target.ClassDetail}
		}

		ins, finds, err := st.Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(HaveLen(1))
		Expect(ins[0].Path).To(Equal(".scoped/rules/example/tone.md"))
		Expect(finds).To(Equal([]target.Finding{unsupported("agent", "rev", "project")}))

		ins, finds, err = st.Plan(m, target.PlanContext{Scope: target.User, Root: testenv.Isolate()})
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(HaveLen(1))
		Expect(ins[0].Path).To(Equal(".scoped/agents/rev.md"))
		Expect(finds).To(Equal([]target.Finding{unsupported("rule", "tone", "user")}))

		dest, err := st.Destinations(target.User, testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		Expect(dest.Dirs).To(Equal([]target.DestDir{{Kind: "agent", Path: ".scoped/agents", Ext: ".md", Mech: "markdown-file"}}))
	})
	Describe("rules-dir with ext, frontmatter and flat", func() {
		rulesTarget := func(entry string) target.Target {
			GinkgoHelper()
			s, err := targetspec.Parse("r.yaml", []byte(`id: r
readers: rules for R
roots: {project: "{project}", user: "{home}"}
detect: {project: {any: [.r/]}, user: {any: [.r/]}}
eras:
  - since: "1.0"
    layout:
      rule: `+entry+"\n"))
			Expect(err).NotTo(HaveOccurred())
			return spec.New(s)
		}
		m := &module.Module{Name: "example", Rules: []module.Rule{
			{Name: "style", Body: "Prefer small diffs.\n"},
			{Name: "lead", Body: "---\nA rule that opens with a rule line.\n"}}}

		It("writes <module>-<rule><ext> in one directory, each under the static frontmatter, body verbatim", func() {
			t := rulesTarget(`{mech: rules-dir, path: .r/instructions, ext: .instructions.md, frontmatter: {applyTo: "**"}, flat: true}`)
			ins, finds, err := t.Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
			Expect(err).NotTo(HaveOccurred())
			Expect(finds).To(BeEmpty())
			Expect(ins).To(Equal([]plan.Intent{
				{Target: "r", Kind: "rule", Name: "style", Op: plan.OpWriteFile, Path: ".r/instructions/example-style.instructions.md",
					Data: []byte("---\napplyTo: '**'\n---\nPrefer small diffs.\n"), Mode: 0o644},
				{Target: "r", Kind: "rule", Name: "lead", Op: plan.OpWriteFile, Path: ".r/instructions/example-lead.instructions.md",
					Data: []byte("---\napplyTo: '**'\n---\n---\nA rule that opens with a rule line.\n"), Mode: 0o644},
			}))
			dest, err := t.Destinations(target.Project, testenv.Isolate())
			Expect(err).NotTo(HaveOccurred())
			Expect(dest.Dirs).To(Equal([]target.DestDir{{Kind: "rule", Path: ".r/instructions", Ext: ".instructions.md", Mech: "rules-dir"}}))
		})

		It("writes <module>/<rule><ext> with a boolean frontmatter value", func() {
			t := rulesTarget(`{mech: rules-dir, path: .r/rules, ext: .mdc, frontmatter: {alwaysApply: true}}`)
			ins, _, err := t.Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
			Expect(err).NotTo(HaveOccurred())
			Expect(ins[0].Path).To(Equal(".r/rules/example/style.mdc"))
			Expect(string(ins[0].Data)).To(Equal("---\nalwaysApply: true\n---\nPrefer small diffs.\n"))
		})

		It("registers the module's rules by a glob of the entry's extension", func() {
			t := rulesTarget(`{mech: rules-dir, path: .r/lola, ext: .mdc, register: {file: r.json, list: /instructions, member: glob}}`)
			ins, _, err := t.Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
			Expect(err).NotTo(HaveOccurred())
			Expect(ins[2]).To(Equal(plan.Intent{Target: "r", Kind: "rule", Op: plan.OpAddJSONMember, Path: "r.json", Pointer: "/instructions",
				Member: plan.StringMember(".r/lola/example/*.mdc")}))
		})
	})
	It("warns, at the scope commands are placed, that a command's shell and placeholders reach the model as text", func() {
		s, err := targetspec.Parse("t.yaml", []byte(`id: t
readers: commands for T
roots: {project: "{project}", user: "{home}"}
detect: {project: {any: [.t/]}, user: {any: [.t/]}}
eras:
  - since: "1.0"
    layout:
      command: {mech: markdown-file, path: .t/prompts, ext: .md, arguments: as-text, sidecar: drop, scopes: [user]}
`))
		Expect(err).NotTo(HaveOccurred())
		body := "Diff !`git diff` for $ARGUMENTS\n"
		m := &module.Module{Name: "example", Commands: []module.Command{{Name: "ship", Doc: module.Doc{Body: body}}}}
		ins, finds, err := spec.New(s).Plan(m, target.PlanContext{Scope: target.User, Root: testenv.Isolate()})
		Expect(err).NotTo(HaveOccurred())
		Expect(string(ins[0].Data)).To(Equal(body), "rendered unchanged")
		var got []string
		for _, f := range finds {
			got = append(got, string(f.Severity)+" "+f.Code)
		}
		Expect(got).To(Equal([]string{"warn command-shell-dropped", "warn command-arguments-dropped"}))
		Expect(finds[0].Text).To(Equal("t does not run shell in commands; it reaches the model as text"))
		Expect(finds[1].Text).To(Equal("t does not fill argument placeholders in commands; they reach the model as written"))
	})
	DescribeTable("renders MCP servers in each tool's shape",
		func(shape, gh, web, ev string, finds []string) {
			s, err := targetspec.Parse("m.yaml", []byte(`id: m
readers: servers for M
roots: {project: "{project}", user: "{home}"}
detect: {project: {any: [.m/]}, user: {any: [.m/]}}
eras:
  - since: "1.0"
    layout:
      mcp: {mech: json-servers, file: m.json, pointer: /mcpServers, shape: `+shape+"}\n"))
			Expect(err).NotTo(HaveOccurred())
			m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
				{Name: "gh", Transport: "stdio", Command: "${PLUGIN_ROOT}/bin/gh", Args: []string{"--token", "${GH_TOKEN}"},
					Env: map[string]string{"LEVEL": "${LOG_LEVEL:-info}"}, Cwd: "/tmp"},
				{Name: "web", Transport: "http", URL: "https://x/mcp", Headers: map[string]string{"Authorization": "Bearer ${API_KEY}"}},
				{Name: "ev", Transport: "sse", URL: "https://x/sse"},
			}}
			ins, fs, err := spec.New(s).Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate(), PluginRoot: "/p"})
			Expect(err).NotTo(HaveOccurred())
			Expect(ins).To(HaveLen(3))
			Expect(ins[0].Pointer).To(Equal("/mcpServers/gh"))
			Expect(ins[0].Value).To(MatchJSON(gh))
			Expect(ins[1].Value).To(MatchJSON(web))
			Expect(ins[2].Value).To(MatchJSON(ev))
			var got []string
			for _, f := range fs {
				got = append(got, string(f.Severity)+" "+f.Code+" "+f.Artifact+": "+f.Text)
			}
			Expect(got).To(Equal(finds))
		},
		Entry("cursor", "cursor",
			`{"command":"/p/bin/gh","args":["--token","${env:GH_TOKEN}"],"env":{"LEVEL":"${env:LOG_LEVEL}"}}`,
			`{"url":"https://x/mcp","headers":{"Authorization":"Bearer ${env:API_KEY}"}}`,
			`{"url":"https://x/sse"}`,
			[]string{
				"info m/env-reference gh: ${GH_TOKEN} becomes ${env:GH_TOKEN}",
				`warn m/env-default-dropped gh: m has no defaults for environment references; the default of ${LOG_LEVEL} is dropped, leaving ${env:LOG_LEVEL}`,
				`warn mcp-cwd-dropped gh: m has no working-directory setting; cwd "/tmp" dropped`,
				"info m/env-reference web: ${API_KEY} becomes ${env:API_KEY}",
			}),
		Entry("windsurf", "windsurf",
			`{"command":"/p/bin/gh","args":["--token","${env:GH_TOKEN}"],"env":{"LEVEL":"${env:LOG_LEVEL}"}}`,
			`{"url":"https://x/mcp","transport":"http","headers":{"Authorization":"Bearer ${env:API_KEY}"}}`,
			`{"url":"https://x/sse","transport":"sse"}`,
			[]string{
				"info m/env-reference gh: ${GH_TOKEN} becomes ${env:GH_TOKEN}",
				`warn m/env-default-dropped gh: m has no defaults for environment references; the default of ${LOG_LEVEL} is dropped, leaving ${env:LOG_LEVEL}`,
				`warn mcp-cwd-dropped gh: m has no working-directory setting; cwd "/tmp" dropped`,
				"info m/env-reference web: ${API_KEY} becomes ${env:API_KEY}",
			}),
	)
	It("looks up detect binaries as the assistant's, with no method to read a version", func() {
		s, err := targetspec.Parse("found.yaml", []byte(`id: found
roots: {project: "{project}", user: "{home}"}
detect:
  binaries: [found, found-cli]
  project: {any: [.found/]}
  user: {any: [.found/]}
eras:
  - since: "1.0"
    layout:
      skill: {mech: agentskills-dir, path: skills}
`))
		Expect(err).NotTo(HaveOccurred())
		t := spec.New(s)
		Expect(t.Probe().Methods).To(BeEmpty())
		Expect(t.Probe().Binaries()).To(Equal([]string{"found", "found-cli"}))
		Expect(target.NoBinary(t)).To(BeFalse())
	})
	It("leaves environment syntax a target already reads, and plain text, as written, with no finding", func() {
		for _, shape := range []string{"cursor", "windsurf"} {
			s, err := targetspec.Parse("m.yaml", []byte(`id: m
readers: servers for M
roots: {project: "{project}", user: "{home}"}
detect: {project: {any: [.m/]}, user: {any: [.m/]}}
eras:
  - since: "1.0"
    layout:
      mcp: {mech: json-servers, file: m.json, pointer: /mcpServers, shape: `+shape+"}\n"))
			Expect(err).NotTo(HaveOccurred())
			m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
				{Name: "gh", Transport: "stdio", Command: "gh", Args: []string{"${env:X}", "$X", "plain"}}}}
			ins, fs, err := spec.New(s).Plan(m, target.PlanContext{Scope: target.Project, Root: testenv.Isolate()})
			Expect(err).NotTo(HaveOccurred())
			Expect(fs).To(BeEmpty(), shape)
			Expect(ins[0].Value).To(MatchJSON(`{"command":"gh","args":["${env:X}","$X","plain"]}`), shape)
		}
	})

	It("declares a TOML server map as a destination", func() {
		const served = `id: served
readers: servers for Served
roots: {project: "{project}", user: "{home}"}
detect:
  project: {any: [.t/]}
  user: {any: [.t/]}
eras:
  - since: "1.0"
    layout:
      mcp: {mech: toml-servers, file: .t/config.toml, pointer: /mcp_servers, shape: codex}
`
		s, err := targetspec.Parse("served.yaml", []byte(served))
		Expect(err).NotTo(HaveOccurred())
		d, err := spec.New(s).Destinations(target.Project, testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		Expect(d.Servers).To(Equal([]target.ServerMap{{File: ".t/config.toml", Pointer: "/mcp_servers"}}))
		Expect(d.Dirs).To(BeEmpty())
	})
})
