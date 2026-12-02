package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/targets"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

// A local source outside the project is warned of only where a teammate could get the manifest:
// in a git work tree, when the run adds the entry or changes its source.
var _ = Describe("the warning of a local source outside the project", func() {
	var (
		tmp, proj, kit string
		e              *engine.Engine
		sc             engine.Scope
		ctx            = context.Background()
		claude         = engine.Options{Targets: []string{"claude-code"}}
	)
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		p, err := paths.Resolve(os.Getenv)
		Expect(err).NotTo(HaveOccurred())
		e = engine.New(p, targets.Builtin())
		proj, kit = filepath.Join(tmp, "proj"), filepath.Join(tmp, "src", "kit")
		writeTree(kit, map[string]string{"lola.yml": "name: kit\n", "commands/ship.md": "Ship\n"})
		Expect(os.MkdirAll(proj, 0o755)).To(Succeed())
		sc = engine.Scope{Kind: target.Project, ProjectDir: proj}
	})
	warning := func(source string) engine.Notice {
		return engine.Notice{Level: engine.LevelWarn, Text: "kit comes from " + source + ", outside the project: a teammate's sync will refuse it; " +
			"share a module through a git repository or an https:// archive"}
	}
	install := func(arg string, opts engine.Options) []engine.Notice {
		GinkgoHelper()
		res, err := e.Install(ctx, sc, proj, []engine.InstallRequest{{Arg: arg}}, opts)
		Expect(err).NotTo(HaveOccurred())
		return res.Notices
	}

	It("is not given in a project outside any git work tree", func() {
		Expect(install(kit, claude)).NotTo(ContainElement(warning(kit)))
	})

	It("is given in a git project when the install adds the entry, dry run or not", func() {
		gitIn(proj, "init", "-q")
		dry := claude
		dry.DryRun = true
		Expect(install(kit, dry)).To(ContainElement(warning(kit)))
		Expect(install(kit, claude)).To(ContainElement(warning(kit)))
	})

	It("is not given again when the install leaves the entry's source as it was", func() {
		gitIn(proj, "init", "-q")
		Expect(install(kit, claude)).To(ContainElement(warning(kit)))
		Expect(install(kit, claude)).NotTo(ContainElement(warning(kit)))
		Expect(install("kit", claude)).NotTo(ContainElement(warning(kit)), "by name, from the cache")
	})

	It("is given again when the install changes the entry's source", func() {
		gitIn(proj, "init", "-q")
		Expect(install(kit, claude)).To(ContainElement(warning(kit)))
		moved := filepath.Join(tmp, "elsewhere", "kit")
		Expect(os.MkdirAll(filepath.Dir(moved), 0o755)).To(Succeed())
		Expect(os.Rename(kit, moved)).To(Succeed())
		Expect(install(moved, claude)).To(ContainElement(warning(moved)))
	})

	It("is given when whether the project is in a git work tree cannot be read", func() {
		e.WorkTree = func(string) (string, error) { return "", errors.New("permission denied") }
		Expect(install(kit, claude)).To(ContainElement(warning(kit)))
	})
})
