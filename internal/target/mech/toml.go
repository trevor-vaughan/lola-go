package mech

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// tomlCommands renders m's commands as TOML files, one per command under env.Entry.Path, whose
// prompt is the expanded body. The target has no positional or named arguments: $ARGUMENTS
// becomes {{args}} and the other placeholders are left as written.
func tomlCommands(env Env, m *module.Module) ([]plan.Intent, []target.Finding, error) {
	var out []plan.Intent
	var finds []target.Finding
	for _, cmd := range m.Commands {
		if !module.Supports(cmd.Targets, env.ID) {
			continue
		}
		doc, f, ok := target.Admit(env.ID, env.Caps, env.Ctx, "command", cmd.Name, cmd.Doc)
		// There is no $ escape, so an escaped placeholder loses its backslash: \$1.00 is $1.00.
		body, indexed := target.Arguments(cmd.Doc, func(p string, i int) string {
			switch {
			case strings.HasPrefix(p, `\`):
				return p[1:]
			case i < 0:
				return "{{args}}"
			}
			return p
		})
		pos := positional(env.ID)
		if indexed && !slices.ContainsFunc(f, func(x target.Finding) bool { return x.Code == pos.Code }) {
			f = append(f, target.Finding{Severity: pos.Severity, Target: env.ID, Kind: "command", Artifact: cmd.Name,
				Code: pos.Code, Text: pos.Text, Hint: pos.Hint, Class: target.ClassDetail, AuthorHint: true})
		}
		if finds = append(finds, f...); !ok {
			continue
		}
		doc.Body = body
		data, err := command(doc, indexed, env.Ctx)
		if err != nil {
			return nil, nil, err
		}
		dst := env.Entry.Path + "/" + cmd.Name
		out = append(out, plan.Intent{Target: env.ID, Kind: "command", Name: cmd.Name, Op: plan.OpWriteFile, Path: dst + env.Entry.Ext, Data: data, Mode: 0o644})
		if cmd.SidecarDir != "" && env.Entry.Sidecar == "copy" {
			out = append(out, target.SidecarTree(env.ID, cmd, env.Ctx, dst, nil))
		}
	}
	return out, finds, nil
}

// command encodes a command as TOML: description from the frontmatter and the expanded body as
// prompt. When the body has single-argument placeholders (indexed), which the target cannot
// fill, the prompt starts with the whole argument string.
func command(doc module.Doc, indexed bool, ctx target.PlanContext) ([]byte, error) {
	prompt := target.Expand(doc.Body, ctx)
	if indexed {
		prompt = "Arguments: {{args}}\n\n" + prompt
	}
	var buf bytes.Buffer
	err := toml.NewEncoder(&buf).Encode(struct {
		Description string `toml:"description,omitempty"`
		Prompt      string `toml:"prompt"`
	}{doc.String("description"), prompt})
	return buf.Bytes(), err
}

// tomlAgents renders m's agents as TOML files, one per agent under env.Entry.Path: name (the
// agent's file name), description, developer_instructions (the expanded body) and every other
// frontmatter key the target keeps, keys sorted.
func tomlAgents(env Env, m *module.Module) ([]plan.Intent, []target.Finding, error) {
	var out []plan.Intent
	var finds []target.Finding
	for _, a := range m.Agents {
		if !module.Supports(a.Targets, env.ID) {
			continue
		}
		doc, f, ok := target.Admit(env.ID, env.Caps, env.Ctx, "agent", a.Name, a.Doc)
		if finds = append(finds, f...); !ok {
			continue
		}
		data, key, err := agentTOML(a.Name, doc, env.Ctx)
		if err != nil {
			finds = append(finds, target.Finding{Severity: target.SeveritySkip, Target: env.ID, Kind: "agent", Artifact: a.Name, Key: key,
				Code: env.ID + "/agent-value-unstorable", Class: target.ClassDetail, AuthorHint: true,
				Text: fmt.Sprintf("%s agents are TOML, which cannot hold the value of %s (a null, or a number that is not a 64-bit integer or a float)", env.ID, untrusted.Text(key, untrusted.MaxName)),
				Hint: fmt.Sprintf("remove %s from the agent's frontmatter, or give it a string, boolean or number value", untrusted.Text(key, untrusted.MaxName))})
			continue
		}
		out = append(out, plan.Intent{Target: env.ID, Kind: "agent", Name: a.Name, Op: plan.OpWriteFile,
			Path: env.Entry.Path + "/" + a.Name + env.Entry.Ext, Data: data, Mode: 0o644})
	}
	return out, finds, nil
}

// agentTOML encodes an admitted agent document as one TOML table. When TOML cannot hold a
// frontmatter value it returns the first key (in sorted order) whose value it cannot.
func agentTOML(name string, doc module.Doc, ctx target.PlanContext) ([]byte, string, error) {
	v := map[string]any{}
	maps.Copy(v, doc.Frontmatter)
	v["name"] = name
	v["developer_instructions"] = target.Expand(doc.Body, ctx)
	var buf bytes.Buffer
	err := toml.NewEncoder(&buf).Encode(v)
	if err == nil {
		return buf.Bytes(), "", nil
	}
	for _, k := range slices.Sorted(maps.Keys(v)) {
		if toml.NewEncoder(io.Discard).Encode(map[string]any{k: v[k]}) != nil {
			return nil, k, err
		}
	}
	return nil, "", err
}
