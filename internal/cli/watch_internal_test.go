package cli

import (
	"bytes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("a re-install's line under --watch", func() {
	BeforeEach(func() { testenv.Isolate() })

	printed := func(res *engine.InstallResult) string {
		var b bytes.Buffer
		printRerun(&b, style{}, res)
		return b.String()
	}
	result := func(steps []plan.Step, modules ...engine.ModuleResult) *engine.InstallResult {
		return &engine.InstallResult{Result: &engine.Result{Modules: modules, Steps: steps}, Scopes: []engine.ScopeResult{{Scope: "project"}}}
	}
	example := engine.ModuleResult{Name: "example", Scope: "project", Digest: "new"}
	step := func(module string, action plan.Action) plan.Step {
		return plan.Step{Module: module, Scope: "project", Action: action}
	}

	It("says a module the install left as it was is already up to date", func() {
		kept := example
		kept.Kept = true
		Expect(printed(result(nil, kept))).To(Equal("→ example: already up to date\n"))
	})

	It("says a new version that writes nothing and runs no hook is one, never 0 changes", func() {
		Expect(printed(result(nil, example))).To(Equal("→ example: new version, nothing to write\n"))
	})

	It("counts a file step, an entry edit and each install hook that ran or failed, and no declined hook", func() {
		hooked := example
		hooked.Hooks = []engine.HookRun{{Status: engine.HookRan}, {Status: engine.HookFailed}, {Status: engine.HookDeclined}}
		res := result([]plan.Step{step("example", plan.ActionUpdate)}, hooked)
		res.Edits = []engine.Edit{{Module: "example"}}
		Expect(printed(res)).To(Equal("→ example: 4 changes\n"))
	})

	It("counts no step that writes nothing: a member kept absent or an entry forgotten", func() {
		res := result([]plan.Step{step("example", plan.ActionAbsent), step("example", plan.ActionForget), step("example", plan.ActionCreate)}, example)
		Expect(printed(res)).To(Equal("→ example: 1 change\n"))
	})

	It("says a module whose version is the same, with only steps that write nothing, has nothing to write", func() {
		kept := example
		kept.Kept = true
		Expect(printed(result([]plan.Step{step("example", plan.ActionAbsent)}, kept))).To(Equal("→ example: nothing to write\n"))
	})

	It("names only the watched module, not one an era sync rewrote", func() {
		other := engine.ModuleResult{Name: "other", Scope: "project", Rewritten: true}
		res := result([]plan.Step{step("example", plan.ActionUpdate), step("other", plan.ActionUpdate)}, example, other)
		Expect(printed(res)).To(Equal("→ example: 1 change\n"))
	})
})
