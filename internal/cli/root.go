// Package cli is lola's cobra wiring: command groups, kref-style help and aliases, output and
// error contracts, and prompts. Behavior lives in engine; this package only adapts it.
package cli

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/market"
	"github.com/trevor-vaughan/lola-go/internal/paths"
	"github.com/trevor-vaughan/lola-go/internal/target"
	"github.com/trevor-vaughan/lola-go/internal/targets"
	"github.com/trevor-vaughan/lola-go/internal/untrusted"
)

// version is stamped at build time with -ldflags "-X .../internal/cli.version=<v>".
var version = "dev"

// Exit codes beyond 0 (success), 1 (an error) and 128+n (killed by signal n); 2 is unused, kept
// for usage errors.
const (
	// exitNeedsAnswer: lola changed nothing because the run needs something only the user can
	// give: --trust kinds, consent, -y, or --force over a conflict.
	exitNeedsAnswer = 3
	// exitDeclined: the user declined or cancelled (a No, q in a picker or form, Ctrl+C).
	exitDeclined = 4
	// exitPartial: the run finished and printed its report, but left records as they are
	// (errLeftRecords), as lola migrate does for those it cannot migrate.
	exitPartial = 5
)

// ErrAborted means the user declined or cancelled a prompt: exit 4, "✗ cancelled — nothing was
// changed". A Prompter returns it for Ctrl+C and Quit; end of input is errStdinEnded, a refusal.
var ErrAborted = errors.New("aborted")

// flagError is cobra's refusal of a command line's flags. They fail while the flags are parsed, so
// a --json after the bad flag was never read: Execute looks for it in the command line itself.
type flagError struct{ error }

func (e *flagError) Unwrap() error { return e.error }

// abortedError is a cancelled prompt whose command says what the cancel left as it was: exit 4,
// with its message printed after "✗ " in place of "cancelled — nothing was changed".
type abortedError struct{ msg string }

func (e *abortedError) Error() string        { return e.msg }
func (e *abortedError) Is(target error) bool { return target == ErrAborted }

// quitError is a quit the user asked for with q, as against Ctrl+C or a No: exit 4, "✗ cancelled —
// nothing was changed", as every cancel prints, but in color when the forms that took the q are. A
// command that words its own cancel (abortedError) keeps its wording for a quit too, as it says what
// the cancel left as it was.
type quitError struct{ color bool }

func (e *quitError) Error() string        { return "cancelled — nothing was changed" }
func (e *quitError) Is(target error) bool { return target == ErrAborted }

// Command group ids, in display order.
const (
	groupCore       = "core"
	groupStore      = "store"
	groupAdditional = "additional"
)

// app holds per-invocation state shared by every command. newPrompter builds the Prompter
// the install flow asks.
type app struct {
	getenv      func(string) string
	reg         targets.Registry // built-in and user targets, loaded once by NewRootCmd
	json        bool
	plain       bool
	scopeFlag   string   // --scope
	user        bool     // --user
	project     bool     // --project
	root        string   // -C/--root
	noPager     bool     // --no-pager
	display     []string // the run's output flags (outputFlags), which engine() gives the engine as Engine.Display
	termOut     bool     // stdout is a terminal whatever it is (WithTerminals)
	termErr     bool     // stderr is a terminal whatever it is (WithTerminals)
	eng         *engine.Engine
	contexts    []engine.ScopeContext // the scopes' contexts the run printed (printContext); nil before any
	newPrompter func(*cobra.Command) Prompter
	// queryBackground asks the terminal for its background color; nil is terminalBackground.
	// Specs fake the terminal's answer with it.
	queryBackground func(*cobra.Command) (color.Color, error)
	pace            pace                                 // how the progress line draws (WithProgressPace)
	line            *progressLine                        // the progress line app.progress shows, nil when none
	knownSeed       func() ([]market.KnownMarket, error) // the known marketplaces; nil for the ones lola ships
	argv            []string                             // the run's arguments (WithArgs, else os.Args[1:]); flag coaching reads what pflag never parsed from it
	argvGiven       bool                                 // WithArgs set argv
	reserved        map[string][]string                  // by noun, the words its commands answer to (engine.Reserved)
	notes           []engine.Notice                      // the verb-wins note of the run (noteVerbWins), until it prints
	after           func(time.Duration) <-chan time.Time // lola install --watch's clock (WithWatchClock); nil is time.After
}

// Option configures the command tree.
type Option func(*app)

// WithPrompter makes install ask p instead of the terminal; specs script the install flow
// with it.
func WithPrompter(p Prompter) Option {
	return func(a *app) { a.newPrompter = func(*cobra.Command) Prompter { return p } }
}

// WithArgs makes lola run args, not os.Args[1:]. Flag coaching reads an unknown flag's value from
// them, since pflag stops at the flag and no error carries it.
func WithArgs(args []string) Option {
	return func(a *app) { a.argv, a.argvGiven = args, true }
}

// WithKnownSeed makes lola market list and enable the known marketplaces seed returns, in place of
// the ones it ships; specs enable a local fixture, which the shipped list's loader would refuse.
func WithKnownSeed(seed func() ([]market.KnownMarket, error)) Option {
	return func(a *app) { a.knownSeed = seed }
}

// WithTerminals makes lola treat stdout and stderr as terminals when out and errw say so, which
// decides paging; specs page through a fake pager, or the viewer, with it.
func WithTerminals(out, errw bool) Option {
	return func(a *app) { a.termOut, a.termErr = out, errw }
}

// WithProgressPace makes the progress line wait delay before its first draw and every between
// draws, in place of 300ms and 100ms; specs draw every step at once with zeros.
func WithProgressPace(delay, every time.Duration) Option {
	return func(a *app) { a.pace = pace{delay: delay, every: every} }
}

// WithWatchClock makes lola install --watch wait on after between polls, in place of time.After;
// specs tick it by hand.
func WithWatchClock(after func(time.Duration) <-chan time.Time) Option {
	return func(a *app) { a.after = after }
}

var cobraOnce sync.Once

// setupCobra sets cobra's process-wide globals exactly once.
func setupCobra() {
	cobraOnce.Do(func() {
		cobra.EnableCommandSorting = false
		cobra.AddTemplateFunc("aliasedPad", aliasedPad)
		cobra.AddTemplateFunc("aliasedFlagUsages", aliasedFlagUsages)
	})
}

// NewRootCmd builds the full command tree. It loads the target registry first and returns
// targets.Load's error when a user spec cannot be loaded. getenv is injected so tests control the
// environment; nothing reads os.Getenv directly.
func NewRootCmd(getenv func(string) string, opts ...Option) (*cobra.Command, error) {
	setupCobra()
	// The registry is loaded before the tree, whose flag help lists its ids. Paths that cannot be
	// resolved hold no user specs; a.engine reports why when a command needs them.
	p, perr := paths.Resolve(getenv)
	if perr != nil {
		p = paths.Paths{}
	}
	reg, err := targets.Load(p)
	if err != nil {
		return nil, err
	}
	a := &app{getenv: getenv, reg: reg, pace: pace{delay: 300 * time.Millisecond, every: 100 * time.Millisecond}}
	for _, o := range opts {
		o(a)
	}
	// lola --version is an alias of lola version, on the root alone; with arguments the root
	// refuses them as the unknown command they are.
	var showVersion bool
	runRoot := func(cmd *cobra.Command, args []string) error {
		if showVersion && len(args) == 0 {
			return a.printVersion(cmd)
		}
		return a.groupRunE(cmd, args)
	}
	root := &cobra.Command{
		Use:   "lola",
		Short: "Install AI-assistant skills, commands, agents, MCP servers and instructions",
		Long: "lola installs a module once and renders it into each assistant's native layout,\n" +
			"tracking exactly what it wrote so it can render again or uninstall cleanly.",
		Example:           "  lola install ./my-module -t claude-code\n  lola list\n  lola uninstall my-module -y",
		SilenceErrors:     true,
		SilenceUsage:      true,
		Args:              cobra.ArbitraryArgs,
		RunE:              runRoot,
		ValidArgsFunction: aliasCompletions,
		// cobra only defaults this inside its own lookup; groupRunE calls SuggestionsFor directly.
		SuggestionsMinimumDistance: 2,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if a.json && a.plain {
				return errs.WithHints(errors.New("--json and --plain cannot be combined"), "pick one output format")
			}
			a.display = outputFlags(cmd)
			if a.eng != nil { // an Args rule built it before the output flags were known
				a.eng.Display = a.display
			}
			if !a.json && !a.plain {
				for _, id := range a.reg.IDs() {
					if f := a.reg.Replaced(id); f != "" {
						fmt.Fprintf(cmd.ErrOrStderr(), "note: %s uses your target spec %s in place of lola's built-in\n", id, untrusted.Text(f, untrusted.MaxName))
					}
				}
			}
			return nil
		},
	}
	if a.argvGiven {
		root.SetArgs(a.argv)
	} else {
		a.argv = os.Args[1:]
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.Flags().BoolVar(&showVersion, "version", false, "print lola's version: lola version")
	pf := root.PersistentFlags()
	pf.BoolVar(&a.json, "json", false, "print machine-readable JSON")
	pf.BoolVar(&a.plain, "plain", false, "print tab-separated lines without color")
	pf.StringVarP(&a.scopeFlag, "scope", "s", "", "act on this scope: project, user or both (also project,user)")
	_ = root.RegisterFlagCompletionFunc("scope", cobra.FixedCompletions([]string{"project", "user", "both"}, cobra.ShellCompDirectiveNoFileComp))
	pf.BoolVar(&a.project, "project", false, "act on project scope: --scope project")
	pf.BoolVar(&a.user, "user", false, "act on user scope (your home directory): --scope user")
	pf.StringVarP(&a.root, "root", "C", "", "the project at this directory; implies project scope")
	_ = root.RegisterFlagCompletionFunc("root", completeDirs)
	pf.BoolVar(&a.noPager, "no-pager", false, "print without lola's viewer or a pager")

	root.AddGroup(
		&cobra.Group{ID: groupCore, Title: "Core:"},
		&cobra.Group{ID: groupStore, Title: "Cache:"},
		&cobra.Group{ID: groupAdditional, Title: "Additional:"},
	)
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		hints := []string{"see: " + cmd.CommandPath() + " --help"}
		// pflag: "unknown shorthand flag: 'V' in -V"; the version flag has no shorthand.
		if cmd == cmd.Root() && strings.HasPrefix(err.Error(), "unknown shorthand flag: 'V' in") {
			hints = append([]string{"lola has no -V; the flag is --version: lola --version"}, hints...)
		}
		// pflag: "flag needs an argument: --ref" (or "'a' in -a" for a shorthand).
		if name, ok := strings.CutPrefix(err.Error(), "flag needs an argument: --"); ok {
			if f := cmd.Flags().Lookup(name); f != nil {
				hints = append([]string{"--" + name + " takes a value: " + f.Usage}, hints...)
			}
		}
		return errs.WithHints(&flagError{err}, hints...)
	})
	a.addCoreCommands(root)
	a.addStoreCommands(root)
	a.addMiscCommands(root)
	marketNoun, _, err := root.Find([]string{"market"})
	if err != nil || marketNoun == root {
		panic("lola has no market command to reserve the words of")
	}
	profileNoun, _, err := root.Find([]string{"profile"})
	if err != nil || profileNoun == root {
		panic("lola has no profile command to reserve the words of")
	}
	a.reserved = map[string][]string{"market": reservedWords(marketNoun, engine.CoachedMarketWords()...), "profile": reservedWords(profileNoun)}
	a.installHelp(root)
	a.offerSplits(root)
	a.carryContext(root)
	checkFlagAliases(root)
	return root, nil
}

// engine returns the engine, resolving XDG paths on first use.
func (a *app) engine() (*engine.Engine, error) {
	if a.eng == nil {
		p, err := paths.Resolve(a.getenv)
		if err != nil {
			return nil, err
		}
		a.eng = engine.New(p, a.reg)
		a.eng.Display = a.display
		a.eng.KnownSeed = a.knownSeed
		a.eng.Reserved = a.reserved
	}
	return a.eng, nil
}

// scopeRequest is what the scope flags say, for the engine to resolve from cwd: -C/--root
// becomes an absolute directory, which must exist.
func (a *app) scopeRequest(cwd string, interactive bool) (engine.ScopeRequest, error) {
	req := engine.ScopeRequest{Scope: a.scopeFlag, User: a.user, Project: a.project, Cwd: cwd, Interactive: interactive}
	if a.root == "" {
		return req, nil
	}
	dir, err := filepath.Abs(a.root)
	if err != nil {
		return req, err
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return req, fmt.Errorf("-C %s: not a directory", untrusted.Text(a.root, untrusted.MaxName))
	}
	req.ProjectDir = dir
	return req, nil
}

// scope is the one scope of a command that never asks for it: the scope flags, which must name
// one scope, else the nearest parent with .lola/, else the current directory.
func (a *app) scope(cmd *cobra.Command, eng *engine.Engine) (engine.Scope, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return engine.Scope{}, err
	}
	if a.scopeFlag == "" && !a.user && !a.project && a.root == "" {
		return engine.Scope{Kind: target.Project, ProjectDir: engine.FindProject(cwd)}, nil
	}
	req, err := a.scopeRequest(cwd, false)
	if err != nil {
		return engine.Scope{}, err
	}
	req.Command = commandWords(cmd)
	res, err := eng.ResolveScope(req)
	if err != nil {
		return engine.Scope{}, err
	}
	return res.Scopes[0].Scope, nil
}

// jsonRequested reports whether args ask for JSON output, for failures that come before flags are
// parsed.
func jsonRequested(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool { return arg == "--json" || arg == "--json=true" })
}

// StartupError prints err, which stopped lola before any command could run, per the output
// contract (JSON when args ask for it) and returns the exit code.
func StartupError(w io.Writer, err error, args []string) int {
	writeError(w, err, jsonRequested(args), 0)
	return 1
}

// Execute runs root and maps the outcome to an exit code: 0 on success, 3 on a refusal that
// needs the user's answer (errs.ErrNeedsAnswer; printed per the output contract), 4 on a declined
// or cancelled prompt, 5 on a run that finished with records left (errLeftRecords; nothing more
// is printed), 1 on any other error (printed likewise), and 128 plus the signal's number on an
// error after a signal cancelled root's context (NotifyContext), printing nothing but the error
// of an update that wrote profiles it did not apply.
func Execute(root *cobra.Command) int {
	err := root.Execute()
	// "json" is registered on the root by NewRootCmd, so GetBool only fails if that registration
	// is removed; report errors in the human format rather than hide the real error behind it.
	asJSON, flagErr := root.PersistentFlags().GetBool("json")
	if flagErr != nil {
		asJSON = false
	}
	if errors.As(err, new(*flagError)) && jsonRequested(os.Args[1:]) {
		asJSON = true
	}
	// An error's hints wrap to the terminal, as a command's do (style.width), unless --plain.
	width := 0
	if plain, err := root.PersistentFlags().GetBool("plain"); err == nil && !plain && isTTY(root.OutOrStdout()) && isTTY(root.ErrOrStderr()) {
		if cols, _, err := term.GetSize(int(root.ErrOrStderr().(*os.File).Fd())); err == nil {
			width = cols
		}
	}
	var quit *quitError
	var sig Interrupted
	switch {
	case err == nil:
		return 0
	case errors.As(err, &quit):
		fmt.Fprintln(root.ErrOrStderr(), style{color: quit.color}.bad(quit.Error()))
		return exitDeclined
	case errors.As(err, new(*abortedError)):
		fmt.Fprintln(root.ErrOrStderr(), style{}.bad(err.Error()))
		return exitDeclined
	case errors.Is(err, ErrAborted):
		fmt.Fprintln(root.ErrOrStderr(), style{}.bad((&quitError{}).Error()))
		return exitDeclined
	case errors.Is(err, errLeftRecords):
		return exitPartial
	case root.Context() != nil && errors.As(context.Cause(root.Context()), &sig):
		if u, ok := errors.AsType[*updateError](err); ok && u.doc.UpdatedText() != "" {
			writeError(root.ErrOrStderr(), err, asJSON, width)
		}
		return 128 + int(sig.Signal)
	}
	writeError(root.ErrOrStderr(), err, asJSON, width)
	switch {
	case errors.Is(err, errs.ErrNeedsAnswer):
		return exitNeedsAnswer
	case errors.Is(err, engine.ErrConsentDeclined): // a No to a consent question: printed as the refusal it is
		return exitDeclined
	}
	return 1
}

// groupRunE makes a command group fail on unknown subcommands instead of printing help and
// exiting 0, and print help when run bare.
func (a *app) groupRunE(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return a.showHelp(cmd, helpShort)
	}
	hints := []string{"see: " + cmd.CommandPath() + " --help"}
	if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
		hints = append([]string{"did you mean: " + cmd.CommandPath() + " " + s[0]}, hints...)
	}
	return errs.WithHints(fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath()), hints...)
}
