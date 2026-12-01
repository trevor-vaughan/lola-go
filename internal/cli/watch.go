package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/spf13/cobra"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/plan"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// watchedFolder is the folder lola install --watch polls: the run's one argument, a local
// directory, installed for real with human output. Anything else is refused with the runs that
// do what was meant: the run without --watch, and the watch without what --watch cannot do. The
// source is checked first, so no hint keeps a flag that --watch refuses.
func (a *app) watchedFolder(cmd *cobra.Command, args []string, f installFlags, cwd string) (engine.WatchedFolder, error) {
	cannot := []string{"json", "dry-run", "at"} // the flags --watch refuses
	switch {
	case len(args) == 0:
		return engine.WatchedFolder{}, errs.WithHints(errors.New("--watch needs the module directory to watch, as in lola install <dir> --watch"),
			"usage: lola install <dir> --watch [-t target]",
			"example: "+runWithout(cmd, []string{"./my-module"}, cannot...))
	case len(args) > 1:
		var hints []string
		for _, arg := range args {
			if _, ok, err := engine.WatchFolder(arg, f.path, cwd); err == nil && ok {
				hints = append(hints, runWithout(cmd, []string{arg}, cannot...))
			}
		}
		return engine.WatchedFolder{}, errs.WithHints(fmt.Errorf("--watch watches one module directory, and %d sources were given", len(args)),
			append(hints, runWithout(cmd, args, "watch"))...)
	}
	folder, ok, err := engine.WatchFolder(args[0], f.path, cwd)
	if err != nil {
		return engine.WatchedFolder{}, err
	}
	if !ok {
		return engine.WatchedFolder{}, errs.WithHints(fmt.Errorf("--watch watches a local module directory, and %s is none: "+
			"a cached module's name, an @market/module, an archive or a git URL", untrusted.Text(args[0], untrusted.MaxName)),
			runWithout(cmd, args, "watch"))
	}
	refuse := func(msg string) (engine.WatchedFolder, error) {
		return engine.WatchedFolder{}, errs.WithHints(errors.New(msg), runWithout(cmd, args, cannot...), runWithout(cmd, args, "watch"))
	}
	switch {
	case a.json:
		return refuse("--watch prints each install as it happens, which --json cannot")
	case f.dry:
		return refuse("--watch installs each change it sees, and -n writes nothing")
	case len(f.at) > 0:
		return refuse("--watch installs each version it sees, and --at installs only one")
	}
	return folder, nil
}

// watch installs the run's request again each time the folder it installed from settles after a
// change (engine.Watch), until a signal, or a question cancelled, ends it. On stderr it says what
// it watches, prints a line per module for each install (and under -v its report), the error of an
// install that fails, after which it goes on, and a summary when it ends.
func (fl *installFlow) watch(folder engine.WatchedFolder, since string) error {
	w, out := fl.cmd.ErrOrStderr(), fl.a.style(fl.cmd)
	s := style{color: !fl.a.plain && fl.a.color(w), bold: fl.a.bold(w), plain: fl.a.plain, verbose: given(fl.cmd, "verbose"), width: out.width}
	where := untrusted.Text(folder.Dir, len(folder.Dir))
	fmt.Fprintln(w, s.info("watching "+where+" for changes; ctrl+c stops"))
	runs, failed := 0, 0
	installed := map[string]string{} // the digest of each module the last successful re-install installed
	err := engine.Watch(fl.cmd.Context(), engine.WatchRequest{Folder: folder, Since: since, After: fl.a.after,
		Run: func(ctx context.Context) error {
			runs++
			res, err := fl.rerun(ctx)
			switch {
			case err == nil:
				printRerun(w, s, res)
				fl.dropSuperseded(w, s, res, installed)
			case errors.Is(err, ErrAborted):
				// exits 4; what the installs before it changed stays
				return &abortedError{"cancelled — nothing changed in this install"}
			case ctx.Err() != nil:
				return err // a signal exits as the signal would
			default:
				failed++
				writeError(w, err, false, s.width)
			}
			return nil
		}})
	fmt.Fprintln(w, s.info(fmt.Sprintf("stopped watching %s: %s, %d failed", where, counted(runs, "re-install"), failed)))
	return err
}

// dropSuperseded removes from the cache, for each module res installed, the version the previous
// re-install installed when res installed another and no head points to it any more
// (engine.DropSuperseded), and records res's digests in installed. Only a version a re-install
// installed is dropped, so the first run's version stays until a re-install installs it again
// (a revert) and another supersedes it then. A removal that fails is a warning; the watch goes on
// and lola cache clean removes the version later.
func (fl *installFlow) dropSuperseded(w io.Writer, s style, res *engine.InstallResult, installed map[string]string) {
	for _, m := range res.Modules {
		if m.Digest == "" {
			continue
		}
		if prev := installed[m.Name]; prev != "" && prev != m.Digest {
			dropped, err := fl.eng.DropSuperseded(m.Name, prev)
			if err != nil {
				fmt.Fprintln(w, s.warn(fmt.Sprintf("could not remove %s's superseded version from your cache: %v; lola cache clean removes it",
					untrusted.Text(m.Name, untrusted.MaxName), untrusted.CleanErr(err))))
			} else {
				for _, n := range dropped.Notices {
					fmt.Fprintln(w, s.warn(n.Text))
				}
			}
		}
		installed[m.Name] = m.Digest
	}
}

// rerun installs the request the first run resolved again, as -y would: the folder fetched as it
// is now, no review, the files it deletes confirmed. A consent question still asks on a terminal;
// off one it refuses with the usual hints.
func (fl *installFlow) rerun(ctx context.Context) (res *engine.InstallResult, err error) {
	staged, err := fl.eng.StageInstall()
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, staged.Close()) }()
	spec := fl.resolved
	spec.Staged = staged
	spec.Modules = slices.Clone(spec.Modules)
	for i := range spec.Modules {
		spec.Modules[i].Version = nil // the folder as it is now, not the version the first run's pickers listed
	}
	spec.DeletesConfirmed = true
	spec.ConfirmRemovals = func([]engine.Removal) (bool, error) { return true, nil }
	spec.Options.Receipt, spec.Options.Rerun = fl.a.receipt(fl.cmd, fl.f.trust, true), consentRun(fl.cmd, fl.hintArgs(fl.args))
	fl.a.hookOptions(fl.cmd, &spec.Options)
	var done func()
	spec.Options.Progress, done = fl.a.progress(fl.cmd)
	defer done()
	res, err = fl.eng.InstallAll(ctx, spec)
	done()
	if err != nil {
		err = fl.a.deletesRefusal(fl.cmd, err)
	}
	if errors.Is(err, engine.ErrDeclined) {
		return nil, ErrAborted
	}
	return res, err
}

// printRerun prints an install of the watch: a line per module it installed (not one an era sync
// rewrote) with the changes the install made to it, counted as installReport judges a module up to
// date: files written or deleted, entries edited, and install hooks that ran or failed. A module
// the install left as it was is already up to date; one with nothing to write says so, and whether
// its version is new. Under -v the install's report follows.
func printRerun(w io.Writer, s style, res *engine.InstallResult) {
	rep := installReport(res)
	type outcome struct{ upToDate, kept bool }
	var names []string
	counts, outcomes := map[string]int{}, map[string]*outcome{}
	scoped := map[[2]string]bool{} // the (module, scope) pairs the install installed
	for _, m := range res.Modules {
		if m.Rewritten {
			continue
		}
		o := outcomes[m.Name]
		if o == nil {
			names, o = append(names, m.Name), &outcome{upToDate: true, kept: true}
			outcomes[m.Name] = o
		}
		o.upToDate, o.kept = o.upToDate && rep.UpToDate(m), o.kept && m.Kept
		scoped[[2]string{m.Name, m.Scope}] = true
		for _, h := range m.Hooks {
			if h.Status == engine.HookRan || h.Status == engine.HookFailed {
				counts[m.Name]++
			}
		}
	}
	for _, st := range res.Steps {
		if scoped[[2]string{st.Module, st.Scope}] && st.Action != plan.ActionAbsent && st.Action != plan.ActionForget {
			counts[st.Module]++
		}
	}
	for _, ed := range res.Edits {
		if outcomes[ed.Module] != nil {
			counts[ed.Module]++
		}
	}
	for _, name := range names {
		line := counted(counts[name], "change")
		switch o := outcomes[name]; {
		case o.upToDate:
			line = "already up to date"
		case counts[name] > 0:
		case !o.kept:
			line = "new version, nothing to write"
		default:
			line = "nothing to write"
		}
		fmt.Fprintln(w, s.info(untrusted.Text(name, untrusted.MaxName)+": "+line))
	}
	if s.verbose {
		rep.Alone = true
		printReport(w, s, rep)
	}
}
