package targets_test

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("openclaw", func() {
	o := builtin("openclaw")
	planAt := func(scope target.Scope, m *module.Module) ([]plan.Intent, []target.Finding) {
		GinkgoHelper()
		ins, fs, err := o.Plan(m, target.PlanContext{Scope: scope, Root: testenv.Isolate(), ContentDir: "/c", PluginRoot: "/p", PluginData: "/d"})
		Expect(err).NotTo(HaveOccurred())
		return ins, fs
	}

	It("writes skills to <workspace>/skills at project scope and says why every other kind has no place", func() {
		ins, fs := planAt(target.Project, everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{"skills/review", "skills/review/SKILL.md"}))
		Expect(string(byPath(ins)["skills/review/SKILL.md"].Data)).To(Equal("---\ndescription: r\n---\nReview.\n"))
		Expect(codes(fs)).To(Equal([]string{"skip kind-unsupported ship", "skip kind-unsupported rev", "skip kind-unsupported gh",
			"skip kind-unsupported tone", "skip kind-unsupported hooks/hooks.json"}))
		for _, f := range fs {
			Expect(f.Text).To(HavePrefix("openclaw has no place for "))
			Expect(f.Text).To(ContainSubstring("OpenClaw reads skills only"))
		}
	})

	It("writes skills to the default workspace, ~/.openclaw/workspace/skills, at user scope", func() {
		ins, _ := planAt(target.User, everyKind())
		Expect(layoutOf(ins)).To(Equal([]string{".openclaw/workspace/skills/review", ".openclaw/workspace/skills/review/SKILL.md"}))
	})

	It("loads a skill whatever its name, as OpenClaw does, but needs a description", func() {
		long := strings.Repeat("s", 80)
		ins, fs := planAt(target.User, &module.Module{Name: "example", Skills: []module.Skill{
			{Name: "Not_Agentskills", Dir: "skills/Not_Agentskills", Doc: doc("---\nname: other\ndescription: d\n---\nX.\n")},
			{Name: long, Dir: "skills/" + long, Doc: doc("---\ndescription: d\n---\nX.\n")},
			{Name: "bare", Dir: "skills/bare", Doc: doc("No frontmatter.\n")}}})
		Expect(byPath(ins)).To(HaveKey(".openclaw/workspace/skills/Not_Agentskills/SKILL.md"))
		Expect(byPath(ins)).To(HaveKey(".openclaw/workspace/skills/" + long + "/SKILL.md"))
		Expect(byPath(ins)).NotTo(HaveKey(".openclaw/workspace/skills/bare/SKILL.md"))
		Expect(codes(fs)).To(Equal([]string{"skip required-key-missing bare"}))
	})

	It("leaves a skill the .agents copy delivers to it", func() {
		ins, fs, err := o.Plan(everyKind(), target.PlanContext{Scope: target.User, Root: testenv.Isolate(), SharedSkills: map[string]bool{"review": true}})
		Expect(err).NotTo(HaveOccurred())
		Expect(ins).To(BeEmpty())
		Expect(fs).To(ContainElement(And(HaveField("Code", "skill-via-agents"), HaveField("Artifact", "review"),
			HaveField("Text", "delivered through .agents/skills, which openclaw reads"))))
	})

	It("is found by its command, set up by ~/.openclaw/ and by a workspace's SOUL.md, not by a plain repository", func() {
		Expect(o.Probe().Binaries()).To(Equal([]string{"openclaw"}))
		Expect(o.Probe().Methods[0].Match.FindStringSubmatch("OpenClaw 2026.12.3 (9ed864e)")).To(Equal([]string{"OpenClaw 2026.12.3", "2026.12.3"}))
		Expect(o.Probe().Methods[0].Match.FindStringSubmatch("OpenClaw 2026.12.6-beta.2")).To(Equal([]string{"OpenClaw 2026.12.6-beta.2", "2026.12.6-beta.2"}))
		root := testenv.Isolate()
		Expect(o.Detect(target.User, root)).To(BeFalse())
		Expect(o.Detect(target.Project, root)).To(BeFalse())
		writeFile := func(rel string) {
			Expect(os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755)).To(Succeed())
			Expect(os.WriteFile(filepath.Join(root, rel), []byte("x\n"), 0o644)).To(Succeed())
		}
		writeFile("AGENTS.md")
		writeFile("skills/x/SKILL.md")
		Expect(o.Detect(target.Project, root)).To(BeFalse(), "AGENTS.md and skills/ are common in code repositories")
		writeFile("SOUL.md")
		Expect(o.Detect(target.Project, root)).To(BeTrue())
		Expect(o.Detect(target.User, root)).To(BeFalse())
		Expect(os.MkdirAll(filepath.Join(root, ".openclaw"), 0o755)).To(Succeed())
		Expect(o.Detect(target.User, root)).To(BeTrue())
	})
})
