package targets_test

import (
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/targets"
)

func doc(src string) module.Doc {
	d, err := module.ParseDoc([]byte(src))
	Expect(err).NotTo(HaveOccurred())
	return d
}

// byPath indexes intents by Path (and Pointer for JSON members).
func byPath(ins []plan.Intent) map[string]plan.Intent {
	out := map[string]plan.Intent{}
	for _, in := range ins {
		out[in.Path+in.Pointer] = in
	}
	return out
}

// codes lists each finding as "<severity> <code> <artifact>".
func codes(fs []target.Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, string(f.Severity)+" "+f.Code+" "+f.Artifact)
	}
	return out
}

// builtin is the registered target with id.
func builtin(id string) target.Target {
	t, ok := targets.Builtin().Lookup(id)
	Expect(ok).To(BeTrue(), id)
	return t
}

// everyKind is a module with one artifact of each kind.
func everyKind() *module.Module {
	return &module.Module{Name: "example",
		Skills:       []module.Skill{{Name: "review", Dir: "skills/review", Doc: doc("---\ndescription: r\n---\nReview.\n")}},
		Commands:     []module.Command{{Name: "ship", Doc: doc("---\ndescription: s\n---\nShip it.\n")}},
		Agents:       []module.Agent{{Name: "rev", Doc: doc("---\ndescription: d\n---\nReview.\n")}},
		MCPServers:   []module.MCPServer{{Name: "gh", Transport: "stdio", Command: "gh"}},
		Rules:        []module.Rule{{Name: "tone", Body: "Be brief.\n"}},
		RuntimeHooks: []module.RuntimeHookSet{{Source: "hooks/hooks.json", Hooks: []byte(`{}`)}},
	}
}

// layoutOf lists where intents write: each path, with a JSON member's pointer after it.
func layoutOf(ins []plan.Intent) []string {
	out := []string{}
	for _, in := range ins {
		out = append(out, in.Path+in.Pointer)
	}
	return out
}
