package mech

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/trevor-vaughan/lola-go/internal/module"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// servers sets m's MCP servers as members of the JSON object at env.Entry.Pointer in
// env.Entry.File, each in the entry's shape. The file is resolved only when a server will be
// written, so a module without servers, or whose servers are all refused, never reads the
// filesystem.
func servers(env Env, m *module.Module) ([]plan.Intent, []target.Finding, error) {
	var out []plan.Intent
	var finds []target.Finding
	file := ""
	for _, s := range m.MCPServers {
		if !module.Supports(s.Targets, env.ID) {
			continue
		}
		_, f, ok := target.Admit(env.ID, env.Caps, env.Ctx, "mcp", s.Name, module.Doc{})
		if finds = append(finds, f...); !ok {
			continue
		}
		var v map[string]any
		switch env.Entry.Shape {
		case "claude":
			var sf []target.Finding
			v, sf = claudeMCP(env.ID, s, env.Ctx)
			finds = append(finds, sf...)
		case "copilot":
			v = copilotServer(s, env.Ctx)
		case "gemini":
			v = geminiServer(s, env.Ctx)
		case "opencode":
			var sf []target.Finding
			v, sf = opencodeServer(env.ID, s, env.Ctx)
			finds = append(finds, sf...)
		case "cursor", "windsurf":
			var sf []target.Finding
			v, sf = envServer(env.ID, s, env.Ctx)
			finds = append(finds, sf...)
			if env.Entry.Shape == "windsurf" && s.Transport != module.TransportStdio {
				v["transport"] = s.Transport
			}
		default:
			return nil, nil, fmt.Errorf("%s: no server shape %s", env.ID, env.Entry.Shape)
		}
		value, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		if file == "" {
			if file, err = Resolve(env.ID, env.Entry.File, env.Ctx.Root); err != nil {
				return nil, nil, err
			}
		}
		out = append(out, plan.Intent{Target: env.ID, Kind: "mcp", Name: s.Name, Op: plan.OpSetJSON, Path: file, Pointer: env.Entry.Pointer + "/" + s.Name, Value: value})
	}
	return out, finds, nil
}

// geminiServer renders one server in Gemini's settings.json shape: stdio {command,args,env,cwd};
// http {httpUrl,headers}; sse {url,headers}.
func geminiServer(s module.MCPServer, ctx target.PlanContext) map[string]any {
	v := map[string]any{}
	switch s.Transport {
	case module.TransportStdio:
		v["command"] = target.Expand(s.Command, ctx)
		if len(s.Args) > 0 {
			v["args"] = target.ExpandAll(s.Args, ctx)
		}
		if len(s.Env) > 0 {
			v["env"] = target.ExpandMap(s.Env, ctx)
		}
		if s.Cwd != "" {
			v["cwd"] = target.Expand(s.Cwd, ctx)
		}
		return v
	case module.TransportHTTP:
		v["httpUrl"] = target.Expand(s.URL, ctx)
	default:
		v["url"] = target.Expand(s.URL, ctx)
	}
	if len(s.Headers) > 0 {
		v["headers"] = target.ExpandMap(s.Headers, ctx)
	}
	return v
}

// copilotServer renders one server as Copilot CLI's ~/.copilot/mcp-config.json requires it: local
// {type:"local",command,args,env,cwd,tools}; remote {type:"http"|"sse",url,headers,tools}. args
// and tools are required, so a server without args gets [] and tools is ["*"], every tool, as
// in Claude's shape. Copilot CLI expands ${VAR} and ${VAR:-default} itself.
func copilotServer(s module.MCPServer, ctx target.PlanContext) map[string]any {
	v := map[string]any{"tools": []string{"*"}}
	if s.Transport == module.TransportStdio {
		v["type"], v["command"], v["args"] = "local", target.Expand(s.Command, ctx), target.ExpandAll(s.Args, ctx)
		if len(s.Env) > 0 {
			v["env"] = target.ExpandMap(s.Env, ctx)
		}
		if s.Cwd != "" {
			v["cwd"] = target.Expand(s.Cwd, ctx)
		}
		return v
	}
	v["type"], v["url"] = s.Transport, target.Expand(s.URL, ctx)
	if len(s.Headers) > 0 {
		v["headers"] = target.ExpandMap(s.Headers, ctx)
	}
	return v
}

// envRef is a ${VAR} or ${VAR:-default} environment reference.
var envRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(:-[^}]*)?\}`)

// envRewriter expands a server's values and rewrites each ${VAR} or ${VAR:-default} in them with
// to, gathering findings on the server: an info one for each reference rewritten, and a warning for
// each default dropped, as none of the targets using it has defaults.
type envRewriter struct {
	id, server string
	ctx        target.PlanContext
	to         func(name string) string
	finds      []target.Finding
}

func (r *envRewriter) value(v string) string {
	return envRef.ReplaceAllStringFunc(target.Expand(v, r.ctx), func(ref string) string {
		sub := envRef.FindStringSubmatch(ref)
		to := r.to(sub[1])
		f := target.Finding{Target: r.id, Kind: "mcp", Artifact: r.server, Class: target.ClassDetail}
		if sub[2] == "" {
			f.Severity, f.Code, f.Text = target.SeverityInfo, r.id+"/env-reference", ref+" becomes "+to
		} else {
			f.Severity, f.Code = target.SeverityWarn, r.id+"/env-default-dropped"
			f.Text = fmt.Sprintf("%s has no defaults for environment references; the default of ${%s} is dropped, leaving %s", r.id, sub[1], to)
			f.Hint = "set " + sub[1] + " in the environment " + r.id + " runs in"
		}
		r.finds = append(r.finds, f)
		return to
	})
}

func (r *envRewriter) values(in []string) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = r.value(v)
	}
	return out
}

// valueMap rewrites in's values in key order, so the findings come in a stable order.
func (r *envRewriter) valueMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for _, k := range slices.Sorted(maps.Keys(in)) {
		out[k] = r.value(in[k])
	}
	return out
}

// cwdDropped is the finding that target id, which has no working-directory setting, drops s's cwd.
func cwdDropped(id string, s module.MCPServer) target.Finding {
	return target.Finding{Severity: target.SeverityWarn, Target: id, Kind: "mcp", Artifact: s.Name, Class: target.ClassDetail,
		Code: "mcp-cwd-dropped", Text: fmt.Sprintf("%s has no working-directory setting; cwd %q dropped", id, s.Cwd)}
}

// opencodeServer renders one server in opencode.json's shape: local
// {type:"local",command:[cmd,…args],environment}; remote {type:"remote",url,headers}.
// ${VAR} becomes {env:VAR}; ${VAR:-default} loses its default.
func opencodeServer(id string, s module.MCPServer, ctx target.PlanContext) (map[string]any, []target.Finding) {
	r := &envRewriter{id: id, server: s.Name, ctx: ctx, to: func(name string) string { return "{env:" + name + "}" }}
	v := map[string]any{}
	if s.Transport == module.TransportStdio {
		v["type"], v["command"] = "local", append([]string{r.value(s.Command)}, r.values(s.Args)...)
		if len(s.Env) > 0 {
			v["environment"] = r.valueMap(s.Env)
		}
		if s.Cwd != "" {
			r.finds = append(r.finds, cwdDropped(id, s))
		}
		return v, r.finds
	}
	v["type"], v["url"] = "remote", r.value(s.URL)
	if len(s.Headers) > 0 {
		v["headers"] = r.valueMap(s.Headers)
	}
	return v, r.finds
}

// envServer renders one server as Cursor's mcp.json and Devin's mcp_config.json read it: stdio
// {command,args,env}; remote {url,headers}. ${VAR} becomes ${env:VAR}, the only environment
// reference either reads, and ${VAR:-default} loses its default; neither has a cwd.
func envServer(id string, s module.MCPServer, ctx target.PlanContext) (map[string]any, []target.Finding) {
	r := &envRewriter{id: id, server: s.Name, ctx: ctx, to: func(name string) string { return "${env:" + name + "}" }}
	v := map[string]any{}
	if s.Transport == module.TransportStdio {
		v["command"] = r.value(s.Command)
		if len(s.Args) > 0 {
			v["args"] = r.values(s.Args)
		}
		if len(s.Env) > 0 {
			v["env"] = r.valueMap(s.Env)
		}
		if s.Cwd != "" {
			r.finds = append(r.finds, cwdDropped(id, s))
		}
		return v, r.finds
	}
	v["url"] = r.value(s.URL)
	if len(s.Headers) > 0 {
		v["headers"] = r.valueMap(s.Headers)
	}
	return v, r.finds
}

// tomlServers sets m's MCP servers as tables under env.Entry.Pointer in the TOML file
// env.Entry.File, in the entry's shape. Like servers, it resolves the file only when a server
// will be written. A module's server values are strings, which TOML holds, so none reaches the
// plan op unstorable.
func tomlServers(env Env, m *module.Module) ([]plan.Intent, []target.Finding, error) {
	var out []plan.Intent
	var finds []target.Finding
	file := ""
	for _, s := range m.MCPServers {
		if !module.Supports(s.Targets, env.ID) {
			continue
		}
		_, f, ok := target.Admit(env.ID, env.Caps, env.Ctx, "mcp", s.Name, module.Doc{})
		if finds = append(finds, f...); !ok {
			continue
		}
		if env.Entry.Shape != "codex" {
			return nil, nil, fmt.Errorf("%s: no TOML server shape %s", env.ID, env.Entry.Shape)
		}
		v, sf, ok := codexServer(env.ID, s, env.Ctx)
		if finds = append(finds, sf...); !ok {
			continue
		}
		value, err := json.Marshal(v)
		if err != nil {
			return nil, nil, err
		}
		if file == "" {
			if file, err = Resolve(env.ID, env.Entry.File, env.Ctx.Root); err != nil {
				return nil, nil, err
			}
		}
		out = append(out, plan.Intent{Target: env.ID, Kind: "mcp", Name: s.Name, Op: plan.OpSetTOML, Path: file, Pointer: env.Entry.Pointer + "/" + s.Name, Value: value})
	}
	return out, finds, nil
}

// codexServer renders one server as a Codex [mcp_servers.<name>] table: stdio {command, args,
// env, env_vars, cwd}; streamable HTTP {url, http_headers, env_http_headers,
// bearer_token_env_var}. Codex expands no ${VAR}: an env value that is exactly ${KEY} is
// forwarded by name (env_vars), a header that is exactly ${VAR} or Authorization "Bearer ${VAR}"
// (the scheme in any case) is read from the environment, and any other reference is written as is, with a warning that
// names where it is but not its value, which may be a secret. ok is false for an SSE server,
// which Codex cannot reach.
func codexServer(id string, s module.MCPServer, ctx target.PlanContext) (map[string]any, []target.Finding, bool) {
	at := target.Finding{Target: id, Kind: "mcp", Artifact: s.Name, Class: target.ClassDetail, AuthorHint: true}
	if s.Transport == module.TransportSSE {
		f := at
		f.Severity, f.Code = target.SeveritySkip, id+"/sse-unsupported"
		f.Text = id + " connects to MCP servers over stdio or streamable HTTP, not SSE"
		f.Hint = "give the server a streamable HTTP endpoint (type: http)"
		return nil, []target.Finding{f}, false
	}
	var finds []target.Finding
	whole := func(v string) (string, bool) {
		sub := envRef.FindStringSubmatch(v)
		if sub == nil || sub[0] != v || sub[2] != "" {
			return "", false
		}
		return sub[1], true
	}
	// literal passes v through, warning when it holds an environment reference. name is the
	// variable Codex would read the whole value from, or "" for a field it reads from nowhere.
	literal := func(where, name, v string) string {
		if envRef.MatchString(v) {
			f := at
			f.Severity, f.Code = target.SeverityWarn, id+"/env-reference-literal"
			f.Text = fmt.Sprintf("%s does not expand environment references; %s holds one and is written as is", id, untrusted.Text(where, untrusted.MaxName))
			f.Hint = fmt.Sprintf("%s cannot read %s from its environment: write the value literally, or pass it through env", id, untrusted.Text(where, untrusted.MaxName))
			if name != "" {
				f.Hint = fmt.Sprintf("make the value exactly ${%s} for %s to read %s from its environment", untrusted.Text(name, untrusted.MaxName), id, untrusted.Text(name, untrusted.MaxName))
			}
			finds = append(finds, f)
		}
		return v
	}
	v := map[string]any{}
	if s.Transport == module.TransportStdio {
		v["command"] = literal("command", "", target.Expand(s.Command, ctx))
		if len(s.Args) > 0 {
			args := make([]string, len(s.Args))
			for i, a := range s.Args {
				args[i] = literal("args", "", target.Expand(a, ctx))
			}
			v["args"] = args
		}
		env, forward := map[string]string{}, []string{}
		for _, k := range slices.Sorted(maps.Keys(s.Env)) {
			val := target.Expand(s.Env[k], ctx)
			if name, ok := whole(val); ok && name == k {
				forward = append(forward, k)
				continue
			}
			env[k] = literal("env "+k, k, val)
		}
		if len(env) > 0 {
			v["env"] = env
		}
		if len(forward) > 0 {
			v["env_vars"] = forward
		}
		if s.Cwd != "" {
			v["cwd"] = literal("cwd", "", target.Expand(s.Cwd, ctx))
		}
		return v, finds, true
	}
	v["url"] = literal("url", "", target.Expand(s.URL, ctx))
	headers, fromEnv := map[string]string{}, map[string]string{}
	for _, k := range slices.Sorted(maps.Keys(s.Headers)) {
		val := target.Expand(s.Headers[k], ctx)
		if name, ok := whole(val); ok {
			fromEnv[k] = name
			continue
		}
		if scheme, rest, found := strings.Cut(val, " "); found && strings.EqualFold(scheme, "bearer") && strings.EqualFold(k, "Authorization") {
			if name, ok := whole(rest); ok {
				v["bearer_token_env_var"] = name
				continue
			}
		}
		headers[k] = literal("header "+k, "NAME", val)
	}
	if len(headers) > 0 {
		v["http_headers"] = headers
	}
	if len(fromEnv) > 0 {
		v["env_http_headers"] = fromEnv
	}
	return v, finds, true
}
