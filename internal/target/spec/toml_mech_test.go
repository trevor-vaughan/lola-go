package spec_test

import (
	"strings"

	"github.com/BurntSushi/toml"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/target/spec"
	"github.com/trevor-vaughan/lola-go/internal/targetspec"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

const tomlish = `id: tomlish
readers: agents for Tomlish
roots: {project: "{project}", user: "{home}"}
detect:
  project: {any: [.t/]}
  user: {any: [.t/]}
eras:
  - since: "1.0"
    layout:
      skill: {mech: agentskills-dir, path: .agents/skills, shared: true, reads_shared_skills: true}
      agent: {mech: toml-agent, path: .t/agents, ext: .toml}
    kinds:
      skill: {unknown_keys: keep, required: [description], keys: {description: {accepts: {shape: string}}}}
      agent:
        required: [description]
        keys:
          description: {accepts: {shape: string}}
          name: {implied_by: file-name}
          sandbox_mode: {accepts: {shape: string, pattern: "^(read-only|workspace-write|danger-full-access)$"}}
`

func parseDoc(src string) module.Doc {
	GinkgoHelper()
	d, err := module.ParseDoc([]byte(src))
	Expect(err).NotTo(HaveOccurred())
	return d
}

var _ = Describe("TOML mechanisms", func() {
	var (
		t   spec.Target
		ctx target.PlanContext
	)
	BeforeEach(func() {
		s, err := targetspec.Parse("tomlish.yaml", []byte(tomlish))
		Expect(err).NotTo(HaveOccurred())
		t = spec.New(s)
		ctx = target.PlanContext{Scope: target.Project, Root: testenv.Isolate(), ContentDir: "/c", PluginRoot: "/p", PluginData: "/d"}
	})

	It("writes an agent as a TOML file: name, description, instructions and the keys the target keeps", func() {
		m := &module.Module{Name: "example", Agents: []module.Agent{{Name: "scout",
			Doc: parseDoc("---\ndescription: Scouts \"ahead\"\nsandbox_mode: read-only\ntools: Read\n---\nLook around ${PLUGIN_ROOT}.\n\\$1 stays.\n")}}}
		ins, finds, err := t.Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(finds).To(ConsistOf(And(HaveField("Code", "frontmatter-key-dropped"), HaveField("Key", "tools"))))
		Expect(ins).To(HaveLen(1))
		Expect(ins[0]).To(And(HaveField("Kind", "agent"), HaveField("Name", "scout"), HaveField("Op", plan.OpWriteFile),
			HaveField("Path", ".t/agents/scout.toml"), HaveField("Mode", BeEquivalentTo(0o644))))
		var got map[string]any
		_, err = toml.Decode(string(ins[0].Data), &got)
		Expect(err).NotTo(HaveOccurred())
		Expect(got).To(Equal(map[string]any{"name": "scout", "description": `Scouts "ahead"`,
			"developer_instructions": "Look around /p.\n\\$1 stays.\n", "sandbox_mode": "read-only"}))
	})

	It("skips an agent without a description, which the tool rejects", func() {
		m := &module.Module{Name: "example", Agents: []module.Agent{{Name: "bare", Doc: parseDoc("Do it.\n")}}}
		ins, finds, err := t.Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(BeEmpty())
		Expect(finds).To(ConsistOf(And(HaveField("Severity", target.SeveritySkip), HaveField("Code", "required-key-missing"))))
	})

	It("leaves a skill the agents target delivers to it, writing the rest", func() {
		ctx.SharedSkills = map[string]bool{"review": true}
		m := &module.Module{Name: "example", Skills: []module.Skill{
			{Name: "review", Dir: "skills/review", Doc: parseDoc("---\ndescription: r\n---\nR.\n")},
			{Name: "lint", Dir: "skills/lint", Doc: parseDoc("---\ndescription: l\n---\nL.\n")}}}
		ins, finds, err := t.Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(finds).To(Equal([]target.Finding{target.SkillViaAgents("tomlish", "review")}))
		var paths []string
		for _, in := range ins {
			paths = append(paths, in.Path)
		}
		Expect(paths).To(ConsistOf(".agents/skills/lint", ".agents/skills/lint/SKILL.md"))
	})

	withServers := func() spec.Target {
		GinkgoHelper()
		src := strings.Replace(tomlish, "    kinds:\n",
			"      mcp: {mech: toml-servers, file: .t/config.toml, pointer: /mcp_servers, shape: codex}\n    kinds:\n", 1)
		s, err := targetspec.Parse("tomlish.yaml", []byte(src))
		Expect(err).NotTo(HaveOccurred())
		return spec.New(s)
	}

	It("sets each server as a Codex table, forwarding whole ${VAR} references by name", func() {
		m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "gh", Transport: module.TransportStdio, Command: "npx", Args: []string{"-y", "${PLUGIN_ROOT}/gh"}, Cwd: "/w",
				Env: map[string]string{"GITHUB_HOST": "${GITHUB_HOST}", "MODE": "ro", "OTHER": "${DIFFERENT:-fallback}"}},
			{Name: "api", Transport: module.TransportHTTP, URL: "https://api/mcp",
				Headers: map[string]string{"Authorization": "Bearer ${API_TOKEN}", "X-Team": "${TEAM}", "X-Mode": "fast", "X-Mixed": "id-${ID}"}},
			{Name: "old", Transport: module.TransportSSE, URL: "https://old/sse"},
		}}
		ins, finds, err := withServers().Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(HaveLen(2))
		Expect(ins[0]).To(And(HaveField("Op", plan.OpSetTOML), HaveField("Path", ".t/config.toml"), HaveField("Pointer", "/mcp_servers/gh"), HaveField("Name", "gh")))
		Expect(ins[0].Value).To(MatchJSON(`{"command":"npx","args":["-y","/p/gh"],"cwd":"/w","env":{"MODE":"ro","OTHER":"${DIFFERENT:-fallback}"},"env_vars":["GITHUB_HOST"]}`))
		Expect(ins[1].Value).To(MatchJSON(`{"url":"https://api/mcp","bearer_token_env_var":"API_TOKEN","env_http_headers":{"X-Team":"TEAM"},"http_headers":{"X-Mixed":"id-${ID}","X-Mode":"fast"}}`))
		Expect(finds).To(Equal([]target.Finding{
			{Severity: target.SeverityWarn, Target: "tomlish", Kind: "mcp", Artifact: "gh", Code: "tomlish/env-reference-literal",
				Text: "tomlish does not expand environment references; env OTHER holds one and is written as is",
				Hint: "make the value exactly ${OTHER} for tomlish to read OTHER from its environment", Class: target.ClassDetail, AuthorHint: true},
			{Severity: target.SeverityWarn, Target: "tomlish", Kind: "mcp", Artifact: "api", Code: "tomlish/env-reference-literal",
				Text: "tomlish does not expand environment references; header X-Mixed holds one and is written as is",
				Hint: "make the value exactly ${NAME} for tomlish to read NAME from its environment", Class: target.ClassDetail, AuthorHint: true},
			{Severity: target.SeveritySkip, Target: "tomlish", Kind: "mcp", Artifact: "old", Code: "tomlish/sse-unsupported",
				Text: "tomlish connects to MCP servers over stdio or streamable HTTP, not SSE",
				Hint: "give the server a streamable HTTP endpoint (type: http)", Class: target.ClassDetail, AuthorHint: true},
		}))
	})

	It("reads nothing from disk for a module without servers", func() {
		ins, finds, err := withServers().Plan(&module.Module{Name: "example"}, target.PlanContext{Scope: target.Project, Root: "/nonexistent"})
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(BeEmpty())
		Expect(finds).To(BeEmpty())
	})

	It("skips an agent whose frontmatter TOML cannot hold, naming the key and not its value", func() {
		src := strings.Replace(tomlish, "      agent:\n        required: [description]\n", "      agent:\n        unknown_keys: keep\n        required: [description]\n", 1)
		sp, err := targetspec.Parse("tomlish.yaml", []byte(src))
		Expect(err).NotTo(HaveOccurred())
		m := &module.Module{Name: "example", Agents: []module.Agent{
			{Name: "holey", Doc: parseDoc("---\ndescription: d\nx: [1, null]\n---\nB.\n")},
			{Name: "fine", Doc: parseDoc("---\ndescription: d\n---\nB.\n")}}}
		ins, finds, err := spec.New(sp).Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(HaveLen(1))
		Expect(ins[0].Name).To(Equal("fine"))
		Expect(finds).To(ConsistOf(And(HaveField("Severity", target.SeveritySkip), HaveField("Code", "tomlish/agent-value-unstorable"),
			HaveField("Artifact", "holey"), HaveField("Key", "x"), HaveField("Text", ContainSubstring("value of x")))))
	})

	It("warns, with a hint that works, for a reference in a field Codex reads from nowhere", func() {
		m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "a", Transport: module.TransportStdio, Command: "${X}", Args: []string{"${X}"}, Cwd: "${X}"},
			{Name: "b", Transport: module.TransportHTTP, URL: "https://h/${X}"}}}
		_, finds, err := withServers().Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(finds).To(HaveLen(4))
		for _, f := range finds {
			Expect(f.Code).To(Equal("tomlish/env-reference-literal"))
			Expect(f.Hint).To(And(ContainSubstring("cannot read"), ContainSubstring("pass it through env"), Not(ContainSubstring("${"))))
		}
		Expect(finds[0].Text).To(ContainSubstring("command holds"))
		Expect(finds[1].Text).To(ContainSubstring("args holds"))
		Expect(finds[2].Text).To(ContainSubstring("cwd holds"))
		Expect(finds[3].Text).To(ContainSubstring("url holds"))
	})

	It("reads an Authorization token in any case of the scheme, and a header that is exactly a reference, from the environment", func() {
		m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "lower", Transport: module.TransportHTTP, URL: "https://h", Headers: map[string]string{"authorization": "bearer ${API_TOKEN}"}},
			{Name: "bare", Transport: module.TransportHTTP, URL: "https://h", Headers: map[string]string{"Authorization": "${AUTH}"}}}}
		ins, finds, err := withServers().Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(finds).To(BeEmpty())
		Expect(ins[0].Value).To(MatchJSON(`{"url":"https://h","bearer_token_env_var":"API_TOKEN"}`))
		Expect(ins[1].Value).To(MatchJSON(`{"url":"https://h","env_http_headers":{"Authorization":"AUTH"}}`))
	})

	It("writes an env value with a default as is, even when it names its own key", func() {
		m := &module.Module{Name: "example", MCPServers: []module.MCPServer{
			{Name: "s", Transport: module.TransportStdio, Command: "c", Env: map[string]string{"A": "${A:-x}"}}}}
		ins, finds, err := withServers().Plan(m, ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(ins[0].Value).To(MatchJSON(`{"command":"c","env":{"A":"${A:-x}"}}`))
		Expect(finds).To(ConsistOf(And(HaveField("Code", "tomlish/env-reference-literal"), HaveField("Text", Not(ContainSubstring(":-x"))))))
	})
})
