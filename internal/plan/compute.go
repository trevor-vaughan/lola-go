package plan

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/fsx"
	"github.com/trevor-vaughan/lola-go/internal/ledger"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// Request is everything Compute needs. Roots are keyed by target id.
type Request struct {
	Roots   map[string]string
	Ledger  *ledger.Ledger // observed state; never mutated
	Changes []ModuleChange
	Force   bool
	// ForceRun is the command that repeats the run with --force, the hint of a refusal --force
	// would override; "" gives that refusal no hint.
	ForceRun string
	// KeepEdits leaves a hand-edited file or member an owner's removal would delete in place and
	// forgets it, instead of refusing; KeepRun is the command that repeats the run so, which a
	// refusal of such an edit hints before ForceRun ("" for none).
	KeepEdits bool
	KeepRun   string
	// Replace lists unowned destinations the plan overwrites instead of refusing (Replaceable).
	Replace []Replaceable
}

// Plan is a checked set of changes plus the ledger that results from applying them. Dirs are
// the resolved directories its deletions leave empty, each before its parent: Apply removes
// those that are still empty directories once the files are gone.
type Plan struct {
	Steps  []Step
	Files  []FileChange
	Dirs   []string
	Ledger *ledger.Ledger
}

// content kinds of a destination file, which decide how "empty" is judged.
const (
	contentFile = iota
	contentJSON
	contentTOML
)

type file struct {
	target, logical string
	res             fsx.Resolved
	exists          bool
	orig, cur       []byte
	mode, origMode  fs.FileMode
	content         int
	touched, del    bool
	created         bool // listed in ledger.Created, or created by this plan
}

type planner struct {
	req       Request
	files     map[string]*file
	order     []string
	owners    map[string]string          // artifact ID → module that keeps owning it
	releasing map[string]ledger.Artifact // artifact ID → old artifact of an owner being replanned
	claimed   map[string]string          // artifact ID → owner desiring it in this plan
	arrays    map[ledger.FileRef]bool    // JSON arrays lola created: recorded, or created by this plan
	desired   map[string][]ledger.Artifact
	gone      map[string]string // destination (sharedKey) → target of the drop that removes it
	steps     []Step
	conflicts []Conflict
}

// owned is one replanned owner's old artifacts, keyed by artifact ID.
type owned struct {
	owner string
	old   map[string]ledger.Artifact
}

// Compute diffs the desired intents against the ledger and the disk. It returns a
// *ConflictError (with hints) when any destination is unsafe to touch, and a plain error
// for unreadable or unparseable files.
func Compute(req Request) (*Plan, error) {
	p := &planner{req: req, files: map[string]*file{}, owners: map[string]string{}, releasing: map[string]ledger.Artifact{},
		claimed: map[string]string{}, arrays: map[ledger.FileRef]bool{}, desired: map[string][]ledger.Artifact{}, gone: map[string]string{}}
	for _, r := range req.Ledger.Created {
		if r.Key != "" {
			p.arrays[r] = true
		}
	}
	var replanned []owned
	var intents [][]Intent
	for _, c := range req.Changes {
		o := owned{owner: c.Name, old: map[string]ledger.Artifact{}}
		if e := req.Ledger.Modules[c.Name]; e != nil {
			for _, a := range e.Artifacts {
				if slices.Contains(c.Targets, a.Target) {
					o.old[a.ID()] = a
				}
			}
		}
		replanned, intents = append(replanned, o), append(intents, c.Intents)
	}

	for _, o := range replanned {
		maps.Copy(p.releasing, o.old)
	}
	for name, e := range req.Ledger.Modules {
		for _, a := range e.Artifacts {
			if _, ok := p.releasing[a.ID()]; !ok {
				p.owners[a.ID()] = name
			}
		}
	}

	// Pass 1: every desired intent, so ownership can move between replanned owners. Every owner's
	// destinations its targets already hold are planned before any new one, so a destination
	// another target wants is known to be kept, whichever module keeps it.
	held, rest := make([][]Intent, len(replanned)), make([][]Intent, len(replanned))
	for i, o := range replanned {
		for _, in := range intents[i] {
			ins, err := expand(in)
			if err != nil {
				return nil, err
			}
			for _, x := range ins {
				a, err := artifact(x)
				if _, ok := o.old[a.ID()]; err == nil && ok {
					held[i] = append(held[i], x)
					continue
				}
				rest[i] = append(rest[i], x)
			}
		}
	}
	for _, phase := range [][][]Intent{held, rest} {
		for i, o := range replanned {
			for _, x := range phase[i] {
				if err := p.want(o.owner, x); err != nil {
					return nil, err
				}
			}
		}
	}
	// Pass 2: orphans — old artifacts nobody claimed.
	for _, o := range replanned {
		ids := make([]string, 0, len(o.old))
		for id := range o.old {
			if _, ok := p.claimed[id]; !ok {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			if err := p.drop(o.owner, o.old[id]); err != nil {
				return nil, err
			}
		}
	}
	// Check for symlink aliasing: multiple logical destinations resolving to the same real file
	// Iterate in p.order for determinism.
	absToFirstKey := make(map[string]string) // abs → first key seen
	for _, key := range p.order {
		f := p.files[key]
		if f.touched {
			if firstKey, ok := absToFirstKey[f.res.Abs]; ok {
				// This abs was seen before with a different logical path
				other := p.files[firstKey]
				p.conflicts = append(p.conflicts, Conflict{Target: f.target, Path: f.logical,
					Reason:    fmt.Sprintf("resolves to the same file as %s %s (via symlink); refusing to write it twice", other.target, other.logical),
					Forceable: false, SameAs: other.target, Claimant: p.claimed[ledger.Artifact{Target: f.target, Path: f.logical}.ID()]})
			} else {
				absToFirstKey[f.res.Abs] = key
			}
		}
	}
	if err := p.conflictError(); err != nil {
		return nil, err
	}
	return p.finish()
}

// expand turns a CopyTree into one WriteFile per regular file and one per Overlay file, mode
// 0644, refusing an Overlay path that leaves the tree. Reads go through os.Root, so nothing
// outside Src can be reached even if the tree changes during the walk.
func expand(in Intent) (out []Intent, err error) {
	if in.Op != OpCopyTree {
		return []Intent{in}, nil
	}
	for _, f := range in.Overlay {
		if !filepath.IsLocal(f.Path) {
			return nil, fmt.Errorf("%s: overlay file %q is not a path inside the tree", in.Path, f.Path)
		}
	}
	root, err := os.OpenRoot(in.Src)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "." {
			return err
		}
		if slices.Contains(in.Exclude, p) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, Intent{Target: in.Target, Kind: in.Kind, Name: in.Name, Op: OpWriteFile, Path: path.Join(in.Path, p),
			Data: data, Mode: fsx.NormalizeMode(fi.Mode())})
		return nil
	})
	for _, f := range in.Overlay {
		out = append(out, Intent{Target: in.Target, Kind: in.Kind, Name: in.Name, Op: OpWriteFile, Path: path.Join(in.Path, f.Path), Data: f.Data, Mode: 0o644})
	}
	return out, err
}

// artifact is the ledger record of what in desires, without its hash. An array member is
// recorded in canonical JSON: a string as Value, any other value as Member.
func artifact(in Intent) (ledger.Artifact, error) {
	a := ledger.Artifact{Target: in.Target, Kind: in.Kind, Name: in.Name, Path: in.Path, Key: in.Pointer}
	switch toml := fsx.IsTOML(in.Path); {
	case in.Op == OpSetTOML && !toml:
		return a, fmt.Errorf("%s %s: set-toml needs a .toml file", in.Path, in.Pointer)
	case (in.Op == OpSetJSON || in.Op == OpAddJSONMember) && toml:
		return a, fmt.Errorf("%s %s: %s cannot edit a .toml file", in.Path, in.Pointer, in.Op)
	}
	if in.Op != OpAddJSONMember {
		return a, nil
	}
	c, err := fsx.CanonicalJSON(in.Member)
	if err != nil {
		return a, fmt.Errorf("%s %s: member: %w", in.Path, in.Pointer, err)
	}
	if c[0] != '"' {
		a.Member = c
		return a, nil
	}
	if err := json.Unmarshal(c, &a.Value); err != nil || a.Value == "" {
		return a, fmt.Errorf("%s %s: member: an empty string", in.Path, in.Pointer)
	}
	return a, nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// hashOf hashes what currently occupies a destination; "" means absent. elem, canonical JSON,
// names an owned element of the array at key; a key in a TOML file names a table.
func hashOf(content []byte, exists bool, path, key string, elem []byte) (string, error) {
	switch {
	case !exists:
		return "", nil
	case elem != nil:
		found, err := fsx.JSONHasMember(content, key, elem)
		if err != nil || !found {
			return "", err
		}
		return sum(elem), nil
	case key != "" && fsx.IsTOML(path):
		v, found, err := fsx.TOMLGet(content, key)
		if err != nil || !found {
			return "", err
		}
		return sum(v), nil
	case key != "":
		v, found, err := fsx.JSONGet(content, key)
		if err != nil || !found {
			return "", err
		}
		return sum(v), nil
	default:
		return sum(content), nil
	}
}

// Observe returns the hash of what currently occupies a's destination under root ("" when
// it is absent), comparable with a.SHA256.
func Observe(root string, a ledger.Artifact) (string, error) {
	res, err := fsx.Resolve(root, a.Path)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(res.Abs)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	h, err := hashOf(b, true, a.Path, a.Key, a.Element())
	if err != nil {
		return "", fmt.Errorf("%s: %w", a.Path, err)
	}
	return h, nil
}

// fileKey names the file logical of target. Targets with the same root share one entry, so the
// edits several targets make to one file (.mcp.json for claude-code and copilot) land in one copy.
func (p *planner) fileKey(target, logical string) string {
	return p.req.Roots[target] + "\x00" + logical
}

func (p *planner) file(target, logical string) (*file, error) {
	key := p.fileKey(target, logical)
	if f := p.files[key]; f != nil {
		return f, nil
	}
	root, ok := p.req.Roots[target]
	if !ok {
		return nil, fmt.Errorf("no scope root for target %q", target)
	}
	res, err := fsx.Resolve(root, logical)
	if err != nil {
		return nil, err
	}
	f := &file{target: target, logical: logical, res: res, mode: 0o644}
	f.created = slices.ContainsFunc(p.req.Ledger.Created, func(r ledger.FileRef) bool { return p.sameFile(r, target, logical) })
	b, err := os.ReadFile(res.Abs)
	switch {
	case err == nil:
		fi, err := os.Stat(res.Abs)
		if err != nil {
			return nil, err
		}
		f.exists, f.orig, f.cur = true, b, b
		f.mode, f.origMode = fi.Mode().Perm(), fi.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	p.files[key] = f
	p.order = append(p.order, key)
	return f, nil
}

// unparseable is the error for a destination lola cannot read or edit as it must.
func unparseable(logical string, err error) error {
	if _, ok := errors.AsType[*fsx.TOMLRefusal](err); ok {
		return errs.WithHints(fmt.Errorf("%s: %w", logical, err),
			"write each server as its own [mcp_servers.<name>] table, then retry (--force does not override this)")
	}
	return errs.WithHints(fmt.Errorf("%s: %w", logical, err),
		"lola never rewrites a file it cannot parse; fix it by hand and retry (--force does not override this)")
}

func (p *planner) hash(f *file, key string, elem []byte) (string, error) {
	h, err := hashOf(f.orig, f.exists, f.logical, key, elem)
	if err != nil {
		return "", unparseable(f.logical, err)
	}
	return h, nil
}

func desiredHash(in Intent, a ledger.Artifact) (string, error) {
	switch in.Op {
	case OpSetJSON, OpSetTOML:
		c, err := fsx.CanonicalJSON(in.Value)
		if err != nil {
			return "", fmt.Errorf("%s %s: %w", in.Path, in.Pointer, err)
		}
		return sum(c), nil
	case OpAddJSONMember:
		return sum(a.Element()), nil
	default:
		return sum(in.Data), nil
	}
}

// shown is an artifact's array element as a conflict shows it: the string, or canonical JSON.
func shown(a ledger.Artifact) string {
	if a.Member != nil {
		return string(a.Member)
	}
	return a.Value
}

func (p *planner) conflict(a ledger.Artifact, reason string, forceable bool) {
	p.conflicts = append(p.conflicts, Conflict{Target: a.Target, Path: a.Path, Key: a.Key, Value: shown(a), Reason: reason, Forceable: forceable})
}

// want plans one desired intent, following the conflict matrix. The previous
// artifact may come from another replanned owner: ownership then moves without a conflict. A
// destination claimed twice in one operation is a conflict, also when one module claims it
// twice.
func (p *planner) want(owner string, in Intent) error {
	art, err := artifact(in)
	if err != nil {
		return err
	}
	id := art.ID()
	var prev *ledger.Artifact
	if a, ok := p.releasing[id]; ok {
		prev = &a
	}
	if prev == nil {
		prev = p.handedOver(art)
	}
	if other, ok := p.claimed[id]; ok {
		// One module claiming a destination twice would otherwise be written by its last claim.
		reason := fmt.Sprintf("provided twice by module %q; its author must rename one of the two", owner)
		if other != owner {
			reason = fmt.Sprintf("also provided by module %q in this operation; only one of the two can install it, and --force cannot override that", other)
		}
		p.conflict(art, reason, false)
		return nil
	}
	p.claimed[id] = owner
	if other, ok := p.owners[id]; ok && other != owner {
		p.conflict(art, fmt.Sprintf("wanted by module %q, owned by module %q; --force cannot override it", owner, other), false)
		p.conflicts[len(p.conflicts)-1].Owner, p.conflicts[len(p.conflicts)-1].Claimant = other, owner
		return nil
	}
	f, err := p.file(in.Target, in.Path)
	if err != nil {
		return err
	}
	cur, err := p.hash(f, in.Pointer, art.Element())
	if err != nil {
		return err
	}
	want, err := desiredHash(in, art)
	if err != nil {
		return err
	}
	art.SHA256 = want
	if f.res.Outside {
		art.Resolved = f.res.Abs
	}
	if o := p.desiredAt(art); o != nil {
		return p.share(owner, in.Name, art, *o, prev)
	}
	if o := p.kept(art); o != nil {
		if o.SHA256 != want || cur == want {
			return p.share(owner, in.Name, art, *o, prev)
		}
		// The keeper's file is missing or hand-edited: plan it as its owner would.
		if prev == nil {
			prev = o
		}
	}
	p.desired[owner] = append(p.desired[owner], art)

	step, err := stepOf(owner, art)
	if err != nil {
		return err
	}
	step.Name = in.Name

	// Detect mode-only changes
	desiredMode := fsx.NormalizeMode(in.Mode)
	modeDiffers := in.Op == OpWriteFile && f.exists && fsx.NormalizeMode(f.origMode) != desiredMode

	switch {
	case cur == want && prev != nil && !modeDiffers:
		return nil // already in the desired state
	case cur == want && art.Member != nil:
		// A string member is a reference lola may share; any other member, such as a hook
		// group, is the user's own configuration, which owning would delete on uninstall.
		step.Action, step.Forced = ActionAdopt, "unowned"
		p.conflict(art, "exists and was not written by lola; owning it would remove it on uninstall", true)
	case cur == want && !modeDiffers:
		// Adopting an identical file the request lists as replaceable takes it over just as
		// overwriting it would, so the step says so.
		replace, err := p.replaceable(in)
		if err != nil {
			return err
		}
		step.Action, step.Replaced = ActionAdopt, replace
	case cur == want && modeDiffers:
		step.Action = ActionUpdate
		step.Note = "mode changed"
	case cur == "" && prev != nil && art.Member != nil && !p.req.Force:
		// A non-string member is identified by its content, so one the user removed is
		// usually one the user edited; writing it again would run both copies (a hook group).
		// It stays owned but absent until --force restores it.
		step.Action, step.Note = ActionAbsent, "missing; --force restores it"
		p.steps = append(p.steps, step)
		return nil
	case cur == "":
		step.Action = ActionCreate
		if prev != nil {
			step.Note = "was missing; rewritten"
			if art.Member != nil {
				step.Forced = "missing"
			}
		}
	case prev != nil && cur == prev.SHA256:
		step.Action = ActionUpdate
	case prev != nil:
		step.Action, step.Forced = ActionUpdate, "hand-edited"
		p.conflict(art, "hand-edited since lola wrote it", true)
	default:
		replace, err := p.replaceable(in)
		if err != nil {
			return err
		}
		step.Action = ActionUpdate
		if replace {
			step.Replaced = true
			break
		}
		step.Forced = "unowned"
		p.conflict(art, "exists and was not written by lola", true)
	}
	if f.res.Outside {
		step.Via = f.res.Abs
	}
	p.steps = append(p.steps, step)
	if step.Action == ActionAdopt {
		return nil
	}
	return p.edit(f, in, art)
}

// replaceable reports whether the request lists in's unowned destination as replaceable and
// no symbolic link lies between the target's root and it.
func (p *planner) replaceable(in Intent) (bool, error) {
	if !slices.ContainsFunc(p.req.Replace, func(r Replaceable) bool { return r.covers(in.Target, in.Path, in.Pointer) }) {
		return false, nil
	}
	linked, err := fsx.Linked(p.req.Roots[in.Target], in.Path)
	return err == nil && !linked, err
}

// sameDestination reports whether o, on another target with the same root, occupies a's
// destination: one file several targets read (.mcp.json for claude-code and copilot, a skill in
// .agents/skills for agents and codex).
func (p *planner) sameDestination(a, o ledger.Artifact) bool {
	ra, okA := p.req.Roots[a.Target]
	ro, okO := p.req.Roots[o.Target]
	return okA && okO && o.Target != a.Target && ra == ro && o.Path == a.Path && o.Key == a.Key && bytes.Equal(o.Element(), a.Element())
}

// sameFile reports whether r records the whole file logical of target: on target itself, or
// on another target with the same root.
func (p *planner) sameFile(r ledger.FileRef, target, logical string) bool {
	if r.Key != "" || r.Path != logical {
		return false
	}
	ra, okR := p.req.Roots[r.Target]
	return r.Target == target || okR && ra == p.req.Roots[target]
}

// sharedKey names a destination whatever target reaches it: the resolved file, key and element.
func sharedKey(f *file, a ledger.Artifact) string {
	return f.res.Abs + "\x00" + a.Key + "\x00" + string(a.Element())
}

// handedOver is an artifact on another target at art's destination that this plan releases and
// nobody has claimed again: art takes the file over from it, as its owner. nil when there is none.
func (p *planner) handedOver(art ledger.Artifact) *ledger.Artifact {
	for _, name := range slices.Sorted(maps.Keys(p.req.Ledger.Modules)) {
		for _, o := range p.req.Ledger.Modules[name].Artifacts {
			_, released := p.releasing[o.ID()]
			if _, claimed := p.claimed[o.ID()]; released && !claimed && p.sameDestination(art, o) {
				return &o
			}
		}
	}
	return nil
}

// kept is an artifact on another target at a's destination that the ledger records and no
// change of this plan releases; nil when there is none.
func (p *planner) kept(a ledger.Artifact) *ledger.Artifact {
	for _, name := range slices.Sorted(maps.Keys(p.req.Ledger.Modules)) {
		for _, o := range p.req.Ledger.Modules[name].Artifacts {
			if _, released := p.releasing[o.ID()]; !released && p.sameDestination(a, o) {
				return &o
			}
		}
	}
	return nil
}

// desiredAt is an artifact on another target at a's destination that a module desires in this
// plan; nil when there is none.
func (p *planner) desiredAt(a ledger.Artifact) *ledger.Artifact {
	for _, owner := range slices.Sorted(maps.Keys(p.desired)) {
		if i := slices.IndexFunc(p.desired[owner], func(o ledger.Artifact) bool { return p.sameDestination(a, o) }); i >= 0 {
			return &p.desired[owner][i]
		}
	}
	return nil
}

// sharer is the target of another artifact at a's destination that stays owned once the plan
// is applied (desired by it, or kept by the ledger and released by no change); "" for none.
func (p *planner) sharer(a ledger.Artifact) string {
	if o := p.desiredAt(a); o != nil {
		return o.Target
	}
	if o := p.kept(a); o != nil {
		return o.Target
	}
	return ""
}

// share records art, whose destination o, on another target, already holds (owned and kept, or
// desired in this plan), as owned by both without writing it twice. One destination cannot hold
// two contents.
func (p *planner) share(owner, name string, art, o ledger.Artifact, prev *ledger.Artifact) error {
	if o.SHA256 != art.SHA256 {
		p.conflict(art, fmt.Sprintf("also written for %s with different content; one destination cannot hold both", o.Target), false)
		return nil
	}
	p.desired[owner] = append(p.desired[owner], art)
	if prev != nil && prev.SHA256 == art.SHA256 {
		return nil
	}
	step, err := stepOf(owner, art)
	if err != nil {
		return err
	}
	step.Name, step.Action, step.Note = name, ActionAdopt, "written for "+o.Target
	p.steps = append(p.steps, step)
	return nil
}

// forget plans dropping a from the ledger without touching its file.
func (p *planner) forget(owner string, a ledger.Artifact, note string) error {
	step, err := stepOf(owner, a)
	if err != nil {
		return err
	}
	if f := p.files[p.fileKey(a.Target, a.Path)]; f != nil && f.res.Outside {
		step.Via = f.res.Abs
	}
	step.Action, step.Note = ActionForget, note
	p.steps = append(p.steps, step)
	return nil
}

func (p *planner) edit(f *file, in Intent, art ledger.Artifact) error {
	var err error
	switch in.Op {
	case OpSetJSON:
		f.content = contentJSON
		f.cur, err = fsx.JSONSet(f.cur, in.Pointer, in.Value)
	case OpSetTOML:
		f.content = contentTOML
		if f.cur, err = fsx.TOMLSet(f.cur, in.Pointer, in.Value); err != nil {
			return tomlSetError(in, err)
		}
	case OpAddJSONMember:
		f.content = contentJSON
		var created bool
		f.cur, created, err = fsx.JSONAddMember(f.cur, in.Pointer, art.Element())
		if created {
			p.arrays[ledger.FileRef{Target: in.Target, Path: in.Path, Key: in.Pointer}] = true
		}
	default:
		f.cur = in.Data
		f.mode = fsx.NormalizeMode(in.Mode)
	}
	if err != nil {
		return unparseable(in.Path, err)
	}
	if !f.exists && in.Op != OpWriteFile {
		f.created = true
	}
	f.touched, f.del = true, false
	return nil
}

// tomlSetError is the error of a TOMLSet the file's read in hash let through: a read-back
// failure, which carries its own hints, or a module's server value TOML cannot hold, which is
// the module's to fix, not the user's file.
func tomlSetError(in Intent, err error) error {
	if len(errs.Hints(err)) > 0 {
		return fmt.Errorf("%s: %w", in.Path, err)
	}
	name := in.Pointer
	if tokens, terr := fsx.JSONPointerTokens(in.Pointer); terr == nil && len(tokens) > 0 {
		name = tokens[len(tokens)-1]
	}
	return errs.WithHints(fmt.Errorf("%s %s: %w", in.Path, in.Pointer, err),
		"the module's server "+untrusted.Text(name, untrusted.MaxName)+
			" holds a value TOML cannot store; lola writes TOML strings, booleans, 64-bit integers, arrays and tables")
}

// stepOf is the plan step for artifact a of owner. A non-string member is shown as written
// (fsx.ReadableJSON), not as the canonical JSON the ledger records.
func stepOf(owner string, a ledger.Artifact) (Step, error) {
	step := Step{Module: owner, Target: a.Target, Kind: a.Kind, Path: a.Path, Key: a.Key, Value: a.Value}
	if a.Member != nil {
		m, err := fsx.ReadableJSON(a.Member)
		if err != nil {
			return step, fmt.Errorf("%s %s: member: %w", a.Path, a.Key, err)
		}
		step.Member = m
	}
	return step, nil
}

// drop plans the removal of an artifact nobody desires any more.
func (p *planner) drop(owner string, a ledger.Artifact) error {
	f, err := p.file(a.Target, a.Path)
	if err != nil {
		return err
	}
	if t := p.sharer(a); t != "" {
		return p.forget(owner, a, "still installed for "+t)
	}
	if t, ok := p.gone[sharedKey(f, a)]; ok && t != a.Target {
		return p.forget(owner, a, "removed for "+t)
	}
	cur, err := p.hash(f, a.Key, a.Element())
	if err != nil {
		return err
	}
	step, err := stepOf(owner, a)
	if err != nil {
		return err
	}
	if f.res.Outside {
		step.Via = f.res.Abs
	}
	switch {
	case cur == "":
		return p.forget(owner, a, "already gone")
	case cur != a.SHA256 && p.req.KeepEdits:
		step.Action, step.Note = ActionKeep, "hand-edited"
		p.steps = append(p.steps, step)
		return nil
	case cur != a.SHA256:
		step.Forced = "hand-edited"
		p.conflict(a, "hand-edited since lola wrote it; deleting it would lose your edits", true)
	}
	step.Action = ActionDelete
	p.gone[sharedKey(f, a)] = a.Target
	p.steps = append(p.steps, step)
	switch {
	case a.Element() != nil:
		f.content = contentJSON
		dropEmpty := p.arrays[ledger.FileRef{Target: a.Target, Path: a.Path, Key: a.Key}]
		f.cur, err = fsx.JSONRemoveMember(f.cur, a.Key, a.Element(), dropEmpty)
	case a.Key != "" && fsx.IsTOML(a.Path):
		// hash read the file already; a TOMLDelete error is a read-back failure with its own hints.
		f.content = contentTOML
		f.cur, err = fsx.TOMLDelete(f.cur, a.Key)
	case a.Key != "":
		f.content = contentJSON
		f.cur, err = fsx.JSONDelete(f.cur, a.Key)
	default:
		f.del = true
	}
	if err != nil {
		return fmt.Errorf("%s: %w", a.Path, err)
	}
	f.touched = true
	return nil
}

// conflictError returns nil when the plan may proceed: no conflicts, or only forceable ones
// under --force.
func (p *planner) conflictError() error {
	if len(p.conflicts) == 0 {
		return nil
	}
	forceable := !slices.ContainsFunc(p.conflicts, func(c Conflict) bool { return !c.Forceable })
	if forceable && p.req.Force {
		return nil
	}
	// Only --force has a command here: a conflict it cannot override says what to do in its
	// reason, and the engine hints the uninstall of a destination's owner (Conflict.Owner).
	ce := &ConflictError{Conflicts: p.conflicts, Overridable: forceable && p.req.ForceRun != ""}
	if !ce.Overridable {
		return ce
	}
	var hints []string
	if p.req.KeepRun != "" {
		hints = append(hints, p.req.KeepRun)
	}
	return errs.WithHints(ce, append(hints, p.req.ForceRun)...)
}

func (p *planner) finish() (*Plan, error) {
	out := &Plan{Steps: p.steps, Ledger: p.req.Ledger.Clone()}
	created := map[ledger.FileRef]bool{}
	for _, r := range p.req.Ledger.Created {
		created[r] = true
	}
	for _, key := range p.order {
		f := p.files[key]
		ref := ledger.FileRef{Target: f.target, Path: f.logical}
		if f.touched && !f.del && f.created {
			empty := false
			switch f.content {
			case contentJSON:
				e, err := fsx.JSONIsEmptyObject(f.cur)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", f.logical, err)
				}
				empty = e
			case contentTOML:
				empty = len(bytes.TrimSpace(f.cur)) == 0
			}
			f.del = empty
		}
		if f.touched {
			// Another target with the same root names the same file: this one now speaks for it.
			for r := range created {
				if p.sameFile(r, f.target, f.logical) {
					delete(created, r)
				}
			}
			created[ref] = f.created && !f.del
		}
		if !f.touched || (!f.del && f.exists && bytes.Equal(f.cur, f.orig) && (f.content != contentFile || f.mode == fsx.NormalizeMode(f.origMode))) {
			continue
		}
		if f.del && !f.exists {
			continue
		}
		out.Files = append(out.Files, FileChange{Target: f.target, Logical: f.logical, Abs: f.res.Abs, Root: p.req.Roots[f.target],
			Outside: f.res.Outside, Delete: f.del, Data: f.cur, Mode: f.mode})
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Abs < out.Files[j].Abs })
	for ref := range p.arrays {
		keep, err := p.arrayRemains(ref)
		if err != nil {
			return nil, err
		}
		created[ref] = keep
	}
	for i := range out.Files {
		if out.Files[i].Delete {
			out.Files[i].Data, out.Files[i].Mode = nil, 0
		}
	}
	p.updateLedger(out.Ledger, created)
	sort.SliceStable(out.Steps, func(i, j int) bool {
		a, b := out.Steps[i], out.Steps[j]
		return a.Module+"\x00"+a.Target+"\x00"+a.Path+"\x00"+a.Key < b.Module+"\x00"+b.Target+"\x00"+b.Path+"\x00"+b.Key
	})
	if err := p.emptied(out); err != nil {
		return nil, err
	}
	return out, nil
}

// emptied plans removing the directories out's deletions leave empty: each logical ancestor
// of a deleted file, below the directories directly under its target's root, that no file the
// plan writes lies in, is a directory (not a symbolic link) inside the resolved root and holds
// nothing but deleted files and directories removed too. A symbolic link is never removed, nor
// the directory it leads to, nor anything above it (which still holds it); a directory below it
// is, when it resolves inside the root, and none a link leads out of the root to.
// Each is a delete step, after the file steps, of the first module (by name) whose deleted file
// it held, and an entry of out.Dirs; both list a directory before its parent.
func (p *planner) emptied(out *Plan) error {
	owner := map[string]string{} // file (fileKey) → first module deleting it
	for _, st := range out.Steps {
		k := p.fileKey(st.Target, st.Path)
		if o, ok := owner[k]; st.Action == ActionDelete && (!ok || st.Module < o) {
			owner[k] = st.Module
		}
	}
	type candidate struct{ target, logical, root, module string }
	gone := map[string]bool{}        // the logical absolute paths the plan deletes
	kept := map[string]bool{}        // the logical absolute directories a file the plan writes lies in
	cands := map[string]*candidate{} // logical absolute directory → candidate
	for _, fc := range out.Files {
		if fc.Delete {
			continue
		}
		for d := path.Dir(fc.Logical); d != "."; d = path.Dir(d) {
			kept[filepath.Join(fc.Root, filepath.FromSlash(d))] = true
		}
	}
	for _, fc := range out.Files {
		if !fc.Delete {
			continue
		}
		gone[filepath.Join(fc.Root, filepath.FromSlash(fc.Logical))] = true
		m := owner[p.fileKey(fc.Target, fc.Logical)]
		// A directory directly under the root (.claude, .gemini, .opencode) is how lola detects an
		// assistant, and may be the user's own: it stays.
		for d := path.Dir(fc.Logical); d != "." && path.Dir(d) != "."; d = path.Dir(d) {
			abs := filepath.Join(fc.Root, filepath.FromSlash(d))
			if kept[abs] {
				continue
			}
			if c, ok := cands[abs]; ok {
				if m != "" && (c.module == "" || m < c.module) {
					c.module = m
				}
				continue
			}
			cands[abs] = &candidate{target: fc.Target, logical: d, root: fc.Root, module: m}
		}
	}
	// A directory sorts before its parent: "\xff" never occurs in a path and is above "/" and "\\".
	order := slices.Collect(maps.Keys(cands))
	slices.SortFunc(order, func(a, b string) int { return strings.Compare(a+"\xff", b+"\xff") })
	removed := map[string]bool{}
	tops := map[string]string{} // target root → its resolved path
	for _, abs := range order {
		c := cands[abs]
		fi, err := os.Lstat(abs)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			continue
		}
		res, err := fsx.Resolve(c.root, filepath.FromSlash(c.logical))
		if err != nil {
			return err
		}
		top, ok := tops[c.root]
		if !ok {
			r, err := fsx.Resolve(c.root, ".")
			if err != nil {
				return err
			}
			top, tops[c.root] = r.Abs, r.Abs
		}
		if res.Outside || res.Abs == top {
			continue
		}
		entries, err := os.ReadDir(abs)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(entries, func(en fs.DirEntry) bool {
			full := filepath.Join(abs, en.Name())
			return !gone[full] && !removed[full]
		}) {
			continue
		}
		removed[abs] = true
		out.Dirs = append(out.Dirs, res.Abs)
		out.Steps = append(out.Steps, Step{Action: ActionDelete, Module: c.module, Target: c.target, Kind: KindDirectory, Path: c.logical})
	}
	return nil
}

// arrayRemains reports whether a JSON array lola created still exists once the plan is
// applied, so the ledger keeps remembering it.
func (p *planner) arrayRemains(ref ledger.FileRef) (bool, error) {
	f := p.files[p.fileKey(ref.Target, ref.Path)]
	switch {
	case f == nil || !f.touched:
		return true, nil
	case f.del:
		return false, nil
	}
	_, found, err := fsx.JSONGet(f.cur, ref.Key)
	if err != nil {
		return false, fmt.Errorf("%s: %w", f.logical, err)
	}
	return found, nil
}

// updateLedger records each change: the module keeps its artifacts, installed targets and their
// eras outside the change's targets, and takes the change's entry, artifacts and targets on them (every
// target it writes an artifact on among them, so the ledger loads again). A module
// left installed on no target leaves the ledger.
func (p *planner) updateLedger(l *ledger.Ledger, created map[ledger.FileRef]bool) {
	for _, c := range p.req.Changes {
		var kept []ledger.Artifact
		var keptTargets []string
		var keptEras map[string]string
		old := l.Modules[c.Name]
		if old != nil {
			for _, a := range old.Artifacts {
				if !slices.Contains(c.Targets, a.Target) {
					kept = append(kept, a)
				}
			}
			keptTargets = slices.DeleteFunc(old.InstalledTargets(), func(t string) bool { return slices.Contains(c.Targets, t) })
			for _, t := range keptTargets {
				if since, ok := old.Eras[t]; ok {
					if keptEras == nil {
						keptEras = map[string]string{}
					}
					keptEras[t] = since
				}
			}
		}
		all := append(kept, p.desired[c.Name]...)
		switch {
		case c.Entry != nil:
			e := *c.Entry
			e.Artifacts = all
			e.Targets = append(keptTargets, c.Entry.Targets...)
			for _, a := range p.desired[c.Name] {
				e.Targets = append(e.Targets, a.Target)
			}
			slices.Sort(e.Targets)
			e.Targets = slices.Compact(e.Targets)
			if len(keptEras) > 0 {
				maps.Copy(keptEras, c.Entry.Eras)
				e.Eras = keptEras
			}
			l.Modules[c.Name] = &e
		case len(kept) > 0 || len(keptTargets) > 0:
			old.Artifacts, old.Targets, old.Eras = kept, keptTargets, keptEras
		default:
			delete(l.Modules, c.Name)
		}
	}
	l.Created = l.Created[:0]
	for ref, ok := range created {
		if ok {
			l.Created = append(l.Created, ref)
		}
	}
	sort.Slice(l.Created, func(i, j int) bool { return l.Created[i].ID() < l.Created[j].ID() })
}
