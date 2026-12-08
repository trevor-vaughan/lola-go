package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/migrate"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

func (a *app) migrateCmd() *cobra.Command {
	var dry, yes, force, keep bool
	var trust trustFlag
	var mapRoots, mapTargets []string
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Move from the Python lola: install its modules with lola and clean up",
		Long: "Install, with lola, every module the Python lola ($LOLA_HOME, else ~/.lola) installed for\n" +
			"claude-code, gemini-cli, opencode, cursor, copilot or openclaw, at the same scopes, and clean up after it.\n" +
			"\n" +
			"A file the Python lola recorded is copied into the trash ($XDG_STATE_HOME/lola/trash/<time>/)\n" +
			"before lola installs over it, or moved there when lola does not write it; restoring is a move\n" +
			"back. Its enabled marketplaces are registered with lola market. What lola cannot migrate is\n" +
			"listed, never changed; symlinks and git-tracked files are kept. Its home goes to the trash\n" +
			"last. From another machine, --map-root and --map-target say where its projects and\n" +
			"assistants are now.\n" +
			"\n" +
			"lola migrate shows the plan and asks (default No); off a terminal it needs -y. A branch or\n" +
			"unpinned source installs at its current head: what changed there since the Python lola installed\n" +
			"it is marked in the plan, and installed only on a yes on a terminal or with --trust=entries. Hook\n" +
			"consent is asked on a terminal; --trust=<kinds> answers it. --force also overwrites other files in\n" +
			"the way and moves files git tracks; it answers the question as -y does, never consent.",
		Example: "  lola migrate --dry-run\n  lola migrate\n  lola migrate -y --keep-python\n" +
			"  lola migrate --map-root /Users/alice=/home/alice --map-target claude-code=opencode",
		GroupID: groupAdditional,
		// Arguments reach RunE so that a kind written after a bare --trust is coached
		// (trust.parse); any other is refused as cobra.NoArgs refuses it.
		Args:              cobra.ArbitraryArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, args []string) error {
			kinds, err := trust.parse(cmd, args, "migrate", "module")
			if err != nil {
				return err
			}
			if err := cobra.NoArgs(cmd, args); err != nil {
				return err
			}
			eng, err := a.engine()
			if err != nil {
				return err
			}
			opts := migrate.Options{KeepPython: keep}
			opts.Force, opts.DryRun, opts.ForceRun, opts.Display, opts.Trust, opts.Unseen = force, true, forceRun(cmd, nil), outputFlags(cmd), kinds, trust.unseen
			if opts.Roots, err = migrate.ParseRootMaps(mapRoots); err != nil {
				return err
			}
			if opts.Targets, err = migrate.ParseTargetMaps(eng, mapTargets); err != nil {
				return err
			}
			home, err := migrate.Home(a.getenv, eng.Paths.Home)
			if err != nil {
				return err
			}
			st, err := migrate.Load(home, eng.Paths.Home)
			if err != nil {
				return err
			}
			progress, clearProgress := a.progress(cmd)
			defer clearProgress()
			pr := a.prompter(cmd)
			flags := opts // as the flags map, before any answer
			var mapped mapAnswers
			var p *migrate.Plan
			var remap, changed string // changed: what the plan installs that changed upstream, one per line
			for back := false; ; back = true {
				opts = flags
				var answered int // the mapping questions answered, which q at Migrate? asks before dropping
				if pr.Interactive() && !yes {
					if answered, err = askMappings(pr, eng, st, &opts, &mapped, back); err != nil {
						return err
					}
				}
				opts.Progress = progress.Step
				if p, err = migrate.NewPlan(cmd.Context(), eng, st, opts); err != nil {
					return err
				}
				remap = remapRun(cmd, opts, p)
				preview, err := migrate.Migrate(cmd.Context(), eng, p, opts)
				clearProgress()
				if err != nil {
					return err
				}
				changed = changedUpstream(preview)
				opts.Progress = nil // the run's questions and hooks draw on the same line
				preview.Remap = remap
				if dry || preview.Nothing {
					if err := a.emit(cmd, func(w io.Writer, s style) { printMigration(w, s, preview) }, migrationDocument(preview)); err != nil {
						return err
					}
					if !dry && leavesRecords(preview) {
						return errLeftRecords
					}
					return nil
				}
				// --force answers the question, as -y does; never the hooks' consent.
				if yes || force {
					break
				}
				show := func(w io.Writer, s style) { printMigration(w, s, preview) }
				err = a.confirm(cmd, nil, "Migrate?", Nav{Back: answered > 0, Answered: answered}, migrationDocument(preview), show)
				if errors.Is(err, ErrBack) {
					continue // the last mapping question again, every answer kept
				}
				if err != nil {
					return err
				}
				break
			}
			if changed != "" && !kinds.Covers(engine.TrustEntries) && !yes && pr.Interactive() {
				// -y and --force never answer this: only --trust=entries or a yes here does.
				show := func(w io.Writer, _ style) {
					fmt.Fprint(w, "These changed upstream since you installed them, or the Python lola never had them:\n"+changed)
				}
				ok, err := askYes(pr, Question{Show: show, Prompt: "Install them?", Trust: engine.TrustEntries})
				if err != nil {
					return err
				}
				if !ok {
					return ErrAborted
				}
				opts.AcceptChanged = true
			}
			opts.DryRun = false
			opts.Receipt, opts.Rerun = a.receipt(cmd, kinds, yes), trustRun(cmd, nil) // --force never answers consent
			a.hookOptions(cmd, &opts.Options)
			res, err := migrate.Migrate(cmd.Context(), eng, p, opts)
			if ce, ok := errors.AsType[*migrate.ChangedError](err); ok {
				return errs.WithHints(ce, "see what changed: "+fixedRun(cmd, nil, 0, "dry-run", "yes")+" -n",
					"migrate it, trusting what changed: "+fixedRun(cmd, nil, kinds|engine.TrustEntries))
			}
			if res == nil {
				return err
			}
			res.Remap = remap
			if emitErr := a.emit(cmd, func(w io.Writer, s style) { printMigration(w, s, res) }, migrationDocument(res)); emitErr != nil {
				return emitErr
			}
			if err == nil && leavesRecords(res) {
				return errLeftRecords
			}
			return err
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&dry, "dry-run", "n", false, "print the plan and write nothing")
	f.BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	f.BoolVar(&force, "force", false, "replace files in the way, move git-tracked ones (trashed); never answers consent")
	addTrustFlag(cmd, &trust, "migrate", "trust without asking: entries, scripts, hooks, runtime-hooks, all")
	f.BoolVar(&keep, "keep-python", false, "install and replace with backup, but move nothing else to the trash")
	f.StringArrayVar(&mapRoots, "map-root", nil, "find missing paths below OLD at the same place below NEW (OLD=NEW; repeatable)")
	f.StringArrayVar(&mapTargets, "map-target", nil, "install OLD's modules for NEW instead: OLD=NEW[,NEW] (repeatable)")
	_ = cmd.RegisterFlagCompletionFunc("map-root", cobra.NoFileCompletions)
	_ = cmd.RegisterFlagCompletionFunc("map-target", cobra.NoFileCompletions)
	return cmd
}

// changedUpstream lists what r's installs bring that changed upstream since the Python lola
// installed it (migrate.Install.Changed), one "  module kind/name" line each; "" for none.
func changedUpstream(r *migrate.Result) string {
	var b strings.Builder
	for _, d := range r.Destinations {
		for _, in := range d.Installs {
			for _, c := range in.ChangedUpstream {
				fmt.Fprintf(&b, "  %s %s\n", strings.Join(in.PythonModules, ","), c)
			}
		}
	}
	return b.String()
}

// mapAnswers are askMappings' answers, kept from one run of it to the next: the roots it asks
// about, each one's answer ("" skips it), and the assistants answered for each missing one.
type mapAnswers struct {
	roots   []migrate.RootSuggestion
	answers []string
	picked  map[string][]string
}

// askMappings asks, on a terminal, where each root that missing project paths of the Python lola
// share is on this machine, then which assistants install the records of each assistant this
// machine lacks, adding each answer to opts and keeping it in m. What the flags map is not
// asked; an empty root or no assistant skips that group, and an assistant is asked only when one
// is on your PATH. The assistants are asked after the roots: a project found again may have its
// assistant set up. Going back from a question (Esc) asks the one before again, as answered; from
// the first assistant question, the last root's, after which the assistants are worked out again.
// With last (Migrate? gone back from) it starts at the last question, every answer in m kept.
// It returns how many questions were answered.
func askMappings(pr Prompter, eng *engine.Engine, st *migrate.State, opts *migrate.Options, m *mapAnswers, last bool) (int, error) {
	flagRoots, flagTargets := opts.Roots, opts.Targets
	if m.picked == nil {
		m.roots, _ = migrate.Suggest(eng, st, *opts)
		m.answers = make([]string, len(m.roots))
		for i := range m.roots {
			m.answers[i] = m.roots[i].New
		}
		m.picked = map[string][]string{}
	}
	roots, answers := m.roots, m.answers
	i := 0
	if last {
		i = len(roots) // the roots stand as answered; the last assistant question, else the last root's
	}
	for {
		for i < len(roots) {
			s := roots[i]
			to, err := pr.MigrateRoot(MigrateRootStep{Old: untrusted.Text(s.Old, untrusted.MaxName), Suggest: s.New, Value: answers[i],
				Records: len(s.Records), Nav: Nav{Back: i > 0, Answered: i}})
			if errors.Is(err, ErrBack) && i > 0 {
				i--
				continue
			}
			if err != nil {
				return 0, err
			}
			answers[i] = to
			i++
		}
		opts.Roots = slices.Clone(flagRoots)
		for k, s := range roots {
			if answers[k] != "" {
				opts.Roots = append(opts.Roots, migrate.RootMap{Old: s.Old, New: filepath.Clean(answers[k])})
			}
		}
		_, missing := migrate.Suggest(eng, st, *opts)
		missing = slices.DeleteFunc(missing, func(s migrate.TargetSuggestion) bool { return len(s.Detected) == 0 })
		if last && len(missing) == 0 {
			last, i = false, len(roots)-1
			continue
		}
		first := 0
		if last {
			first = len(missing) - 1
		}
		last = false
		back, err := askTargets(pr, eng, missing, len(roots), m.picked, first)
		if back {
			i = len(roots) - 1
			continue
		}
		if err != nil {
			return 0, err
		}
		opts.Targets = maps.Clone(flagTargets)
		for _, s := range missing {
			if ids := m.picked[s.Old]; len(ids) > 0 {
				opts.Targets[s.Old] = ids
			}
		}
		return len(roots) + len(missing), nil
	}
}

// askTargets asks askMappings' assistant questions for missing, from the first-th, after answered
// root questions, preselecting what picked holds and keeping each answer there. back is set when
// the user went back from the first question to the roots (Esc).
func askTargets(pr Prompter, eng *engine.Engine, missing []migrate.TargetSuggestion, answered int, picked map[string][]string, first int) (back bool, err error) {
	for j := first; j < len(missing); {
		s := missing[j]
		modules := map[string]bool{}
		for _, r := range s.Records {
			modules[r.Module] = true
		}
		supported := slices.ContainsFunc(eng.Targets, func(t target.Target) bool { return t.ID() == s.Old })
		prev, again := picked[s.Old]
		ids, err := pr.MigrateTargets(MigrateTargetStep{Old: untrusted.Text(s.Old, untrusted.MaxName), Supported: supported, Modules: len(modules),
			Options: s.Detected, Again: again, Preselect: prev, Nav: Nav{Back: answered+j > 0, Answered: answered + j}})
		switch {
		case errors.Is(err, ErrBack) && j > 0:
			j--
			continue
		case errors.Is(err, ErrBack) && answered > 0:
			return true, nil
		case err != nil:
			return false, err
		}
		picked[s.Old] = ids
		j++
	}
	return false, nil
}

// remapRun is the run again with every map it used, from its flags or its questions, and the
// --map-root and --map-target flags that map what p leaves for want of this machine's paths or
// assistants: each missing root to your home, each missing assistant to
// those on your PATH. It keeps the run's other flags but -y and --trust, as every hint repeating a
// run does; "" when no flag would map anything.
func remapRun(cmd *cobra.Command, opts migrate.Options, p *migrate.Plan) string {
	var more []string
	for _, s := range p.RootSuggestions {
		more = append(more, "--map-root", untrusted.Text(s.Old, untrusted.MaxName)+"="+untrusted.Text(s.New, untrusted.MaxName))
	}
	for _, s := range p.TargetSuggestions {
		if len(s.Detected) > 0 {
			more = append(more, "--map-target", untrusted.Text(s.Old, untrusted.MaxName)+"="+strings.Join(s.Detected, ","))
		}
	}
	if len(more) == 0 {
		return ""
	}
	var kept []string
	for _, m := range opts.Roots {
		kept = append(kept, "--map-root", untrusted.Text(m.Old, untrusted.MaxName)+"="+untrusted.Text(m.New, untrusted.MaxName))
	}
	for _, old := range slices.Sorted(maps.Keys(opts.Targets)) {
		kept = append(kept, "--map-target", untrusted.Text(old, untrusted.MaxName)+"="+strings.Join(opts.Targets[old], ","))
	}
	drop := append(slices.Clone(consentFlags), "map-root", "map-target")
	return runWithout(cmd, nil, drop...) + " " + errs.ShellJoin(append(kept, more...))
}

// migrationLabel names a migration destination in human output.
func migrationLabel(d *migrate.DestResult) string {
	if d.Root == "" {
		return "user scope"
	}
	return "project " + d.Root
}

// destColumn names a destination in --plain output.
func destColumn(d *migrate.DestResult) string {
	if d.Root == "" {
		return target.User.String()
	}
	return d.Root
}

// errLeftRecords ends a run that finished with records left as they are: Execute maps it to
// exitPartial and prints nothing, the report having said what stays.
var errLeftRecords = errors.New("records left as they are")

// migrationDocument is r as --json prints it: its top-level unmappable and not_migrated list every
// left record, those nested in a destination too, which keep their own copy. Human and --plain
// output print r itself, each record once under its destination.
func migrationDocument(r *migrate.Result) *migrate.Result {
	doc := *r
	doc.Unmappable = append([]migrate.Unmapped{}, r.Unmappable...)
	doc.NotMigrated = append([]migrate.Item{}, r.NotMigrated...)
	for _, d := range r.Destinations {
		doc.Unmappable = append(doc.Unmappable, d.Unmappable...)
		doc.NotMigrated = append(doc.NotMigrated, d.NotMigrated...)
	}
	return &doc
}

// leavesRecords reports whether r has records lola-go cannot migrate, which stay in the Python
// lola's installed.yml. Files of a migrated record that stay (r.NotMigrated) do not count.
func leavesRecords(r *migrate.Result) bool {
	return r.Summary.Left > 0
}

// printMigration renders a migration: per destination what is installed, replaced, moved,
// kept, reported and, after a run, whether it migrated or failed; then the Python home and the trash.
// Every string from the Python lola's state was made safe to print by migrate.
func printMigration(w io.Writer, s style, r *migrate.Result) {
	if s.plain {
		printMigrationPlain(w, s, r)
		return
	}
	switch {
	case r.Nothing && leavesRecords(r):
		fmt.Fprintln(w, "nothing more to migrate; what lola leaves as it is, and what to do about it, follows")
	case r.Nothing:
		fmt.Fprintln(w, "nothing to migrate")
	case r.DryRun:
		fmt.Fprintln(w, planHeader(s))
	}
	for _, d := range r.Destinations {
		printHeading(w, s, migrationLabel(d)+":")
		for _, in := range d.Installs {
			line := in.Module
			if line == "" || !slices.Equal(in.PythonModules, []string{in.Module}) {
				line = strings.TrimSpace(line + " (Python lola: " + strings.Join(in.PythonModules, ", ") + ")")
			}
			line += " (" + strings.Join(in.Targets, ", ") + ") from " + in.Source
			if in.Status == migrate.InstallAlready {
				line = "already migrated: " + line
			} else {
				line = "install " + line
			}
			fmt.Fprintln(w, "  "+line)
			for _, c := range in.ChangedUpstream {
				fmt.Fprintln(w, "    "+s.warn(c+" changed upstream since you installed it"))
			}
		}
		for _, st := range d.Steps {
			fmt.Fprintln(w, "    "+stepLine(s, st))
		}
		printMigrationRuns(w, s, d)
		printMCPServers(w, d.Modules, nil)
		for _, m := range d.Replaced {
			where := "the trash"
			if m.Trash != "" {
				where = m.Trash
			}
			fmt.Fprintf(w, "  %-7s %s (backed up to %s)\n", "replace", shownPath(m), where)
		}
		for _, m := range d.Moved {
			where := "the trash"
			if m.Trash != "" {
				where = m.Trash
			}
			fmt.Fprintf(w, "  %-7s %s to %s\n", "move", m.Path, where)
		}
		for _, k := range d.Kept {
			fmt.Fprintf(w, "  %-7s %s: %s\n", "keep", k.Path, k.Reason)
		}
		printReported(w, "  ", d.NotMigrated, d.Unmappable, s.width)
		for _, f := range d.Findings {
			if f.Severity == target.SeverityInfo && f.Hint == "" {
				continue
			}
			if line := findingLine(s, f); line != "" {
				fmt.Fprintln(w, "  "+line)
			}
		}
		inner := s // each line is indented two more: so is the width its notices wrap to
		inner.width = max(s.width-2, 0)
		for _, n := range d.Notices {
			fmt.Fprintln(w, "  "+strings.ReplaceAll(noticeLine(inner, n), "\n", "\n  "))
		}
		switch d.Status {
		case migrate.StatusMigrated:
			fmt.Fprintln(w, s.ok("migrated "+migrationLabel(d)))
		case migrate.StatusNothing:
			what := "nothing migrated at "
			if r.DryRun {
				what = "nothing to migrate at "
			}
			fmt.Fprintln(w, s.warn(fmt.Sprintf("%s%s: %d record(s) left as they are", what, migrationLabel(d), len(d.Unmappable))))
		case migrate.StatusFailed:
			fmt.Fprintln(w, s.bad("failed "+migrationLabel(d)+": "+d.Error))
			printHints(w, "    ", d.Hints, s.width)
		}
	}
	printReported(w, "", r.NotMigrated, r.Unmappable, s.width)
	printSummary(w, s, r)
	printMigratedMarkets(w, s, r.Markets)
	for _, warn := range r.Warnings {
		fmt.Fprintln(w, s.warn(warn))
	}
	home := "the Python lola's home " + r.Home.Path
	if r.Home.Action != migrate.HomeNone {
		printHeading(w, s, "python home:")
	}
	switch {
	case r.Home.Action == migrate.HomeMove && r.Home.Trash != "":
		fmt.Fprintln(w, s.ok(home+" moved to "+r.Home.Trash))
	case r.Home.Action == migrate.HomeMove:
		fmt.Fprintln(w, s.info(home+" moves to the trash"))
	case r.Home.Action == migrate.HomeKeep:
		fmt.Fprintln(w, s.info(home+" stays: "+r.Home.Reason))
	}
	if r.Trash != "" {
		fmt.Fprintln(w, "trash: "+r.Trash)
	}
	printNextSteps(w, s, r)
}

// printHeading starts a section of the report: a blank line, then title, bold when color is on.
func printHeading(w io.Writer, s style, title string) {
	fmt.Fprintln(w)
	fmt.Fprintln(w, s.paint("1", title))
}

// printNextSteps closes the report with everything the user can act on, each once: the consent a
// run skipped, the paths it could not map, what keeps the Python home, and why a destination
// failed. The inline lines say where each came from; a long report buries them, this does not.
func printNextSteps(w io.Writer, s style, r *migrate.Result) {
	var steps []string
	add := func(step string) {
		if !slices.Contains(steps, step) {
			steps = append(steps, step)
		}
	}
	for _, d := range r.Destinations {
		for _, f := range d.Findings {
			if f.Hint != "" && strings.HasSuffix(f.Code, "-declined") {
				add(f.Hint)
			}
		}
		if d.Status == migrate.StatusFailed {
			for _, h := range d.Hints {
				add(h)
			}
		}
	}
	if r.Remap != "" {
		add("map what this machine lacks: " + r.Remap)
	}
	if r.Home.Action == migrate.HomeKeep {
		for _, h := range r.Home.Hints {
			add(h)
		}
	}
	if len(steps) == 0 {
		return
	}
	printHeading(w, s, "next steps:")
	for _, step := range steps {
		fmt.Fprintln(w, s.info(step))
	}
}

// printSummary counts the Python lola's records by outcome, when it has any: on a
// dry run what would migrate, after a run what did and what failed; and those already migrated
// and those left as they are.
func printSummary(w io.Writer, s style, r *migrate.Result) {
	n := r.Summary
	if n.Migrated+n.Already+n.Left+n.Failed == 0 {
		return
	}
	parts := []string{fmt.Sprintf("%d migrated", n.Migrated)}
	if r.DryRun {
		parts[0] = fmt.Sprintf("%d to migrate", n.Migrated)
	}
	if n.Already > 0 {
		parts = append(parts, fmt.Sprintf("%d already migrated", n.Already))
	}
	parts = append(parts, fmt.Sprintf("%d left as they are", n.Left))
	if n.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", n.Failed))
	}
	printHeading(w, s, "summary:")
	fmt.Fprintln(w, "records: "+strings.Join(parts, ", "))
}

// printMigratedMarkets lists what becomes of the Python lola's marketplaces, each one
// not registered with its reason and hints.
func printMigratedMarkets(w io.Writer, s style, ms []migrate.Market) {
	if len(ms) == 0 {
		return
	}
	printHeading(w, s, "marketplaces:")
	for _, m := range ms {
		from := m.Source
		if m.Path != "" {
			from += " path " + m.Path
		}
		switch m.Status {
		case migrate.MarketRegister:
			fmt.Fprintln(w, "  register "+m.Market+" from "+from)
		case migrate.MarketRegistered:
			fmt.Fprintln(w, "  "+s.ok("registered "+m.Market+" from "+from))
		case migrate.MarketAlready:
			fmt.Fprintln(w, "  already registered: "+m.Market+" from "+from)
		case migrate.MarketSkipped:
			fmt.Fprintln(w, "  not registered: "+m.Name+" ("+m.URL+"): "+m.Reason)
		case migrate.MarketFailed:
			fmt.Fprintln(w, "  "+s.bad("failed "+m.Name+" ("+m.URL+"): "+m.Reason))
		}
		printHints(w, "      ", m.Hints, s.width)
	}
}

// shownPath is a replaced path, with the JSON pointer of an MCP entry.
func shownPath(m migrate.Moved) string {
	if m.Key != "" {
		return m.Path + " " + m.Key
	}
	return m.Path
}

// printReported lists what is never migrated and the records lola cannot migrate, each with
// its hint.
func printReported(w io.Writer, indent string, items []migrate.Item, unmapped []migrate.Unmapped, width int) {
	for _, it := range items {
		line := "not migrated: " + it.What + " " + it.Path
		if it.Marker != "" {
			line += " " + it.Marker
		}
		fmt.Fprintf(w, "%s%s\n", indent, line)
		printHints(w, indent+"    ", it.Hints, width)
	}
	for _, u := range unmapped {
		line := "unmappable " + u.Module + " (" + u.Assistant
		if indent == "" && u.ProjectPath != "" {
			line += " at " + u.ProjectPath
		}
		fmt.Fprintf(w, "%s%s): %s\n", indent, line, u.Reason)
		printHints(w, indent+"    ", u.Hints, width)
	}
}

// printHints prints each hint on a line of its own, wrapped to width (hintLine).
func printHints(w io.Writer, indent string, hints []string, width int) {
	for _, h := range hints {
		fmt.Fprintln(w, hintLine(indent, h, width))
	}
}

// printMigrationPlain renders a migration as tab-separated lines: one per install, step,
// replacement, move, kept path, reported item and record, destination status, the summary
// (migrated, already, left and failed counts), marketplace (its status, Python name, lola name,
// source, path and reason), then the home, the trash, the run that maps what this machine lacks
// and, when there is nothing to do, "nothing".
// printMigrationRuns lists what a destination's install would run or ran: each module's runtime
// hooks in full, then its install hooks and scripts, each body in full unless shown before
// (printInstallHooks). What prints in full is what the shown record then holds, so the preview
// before Migrate? is what --trust consents to.
func printMigrationRuns(w io.Writer, s style, d *migrate.DestResult) {
	run := d.Run()
	for _, m := range run.Modules {
		if s.plain {
			printRuntimeHooks(w, s, m, true)
			continue
		}
		for _, l := range runtimeHookBlock(s, m, func(engine.RuntimeHook) bool { return true }, nil) {
			fmt.Fprintln(w, "  "+l)
		}
		for _, h := range m.RuntimeHooks {
			s.saw(h.ShownKey(m.Name))
		}
	}
	if s.plain {
		bodies := map[string]bool{}
		for _, m := range run.Modules {
			printPlainHooks(w, s, bodies, m)
		}
		printScripts(w, s, run.Scripts)
		return
	}
	printInstallHooks(w, s, run)
}

func printMigrationPlain(w io.Writer, s style, r *migrate.Result) {
	row := func(cols ...string) { fmt.Fprintln(w, strings.Join(cols, "\t")) }
	for _, d := range r.Destinations {
		at := destColumn(d)
		for _, in := range d.Installs {
			kind := "install"
			if in.Status == migrate.InstallAlready {
				kind = "already-migrated"
			}
			row(kind, at, in.Module, strings.Join(in.Targets, ","), in.Source)
			for _, c := range in.ChangedUpstream {
				row("changed-upstream", at, in.Module, c)
			}
		}
		for _, st := range d.Steps {
			row("step", at, stepLine(style{plain: true}, st))
		}
		printMigrationRuns(w, s, d)
		for _, m := range d.Replaced {
			row("replace", at, m.Path, m.Key, m.Trash)
		}
		for _, m := range d.Moved {
			row("move", at, m.Path, m.Key, m.Trash)
		}
		for _, k := range d.Kept {
			row("keep", at, k.Path, k.Reason)
		}
		for _, it := range d.NotMigrated {
			row("not-migrated", at, it.What, it.Path, it.Marker)
		}
		for _, u := range d.Unmappable {
			row("unmappable", at, u.Module, u.Assistant, u.Reason)
		}
		row("status", at, d.Status, d.Error)
	}
	for _, it := range r.NotMigrated {
		row("not-migrated", "", it.What, it.Path, it.Marker)
	}
	for _, u := range r.Unmappable {
		row("unmappable", u.ProjectPath, u.Module, u.Assistant, u.Reason)
	}
	row("summary", strconv.Itoa(r.Summary.Migrated), strconv.Itoa(r.Summary.Already), strconv.Itoa(r.Summary.Left), strconv.Itoa(r.Summary.Failed))
	for _, m := range r.Markets {
		row("market", m.Status, m.Name, m.Market, m.Source, m.Path, m.Reason)
	}
	row("home", r.Home.Action, r.Home.Path, r.Home.Reason, r.Home.Trash)
	if r.Trash != "" {
		row("trash", r.Trash)
	}
	if r.Remap != "" {
		row("remap", r.Remap)
	}
	if r.Nothing {
		row("nothing")
	}
}
