package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/cli"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

// watching is a lola install --watch run on its own goroutine, its clock ticked by the spec: the
// clock hands out one unbuffered channel, so the watch takes a tick only while it waits.
type watching struct {
	ticks          chan time.Time
	mu             sync.Mutex
	waits          int // the times the watch waited on its clock
	sent           int // the ticks it took
	cancel         context.CancelCauseFunc
	done           chan int
	stdout, stderr bytes.Buffer
}

func watch(p cli.Prompter, args ...string) *watching {
	w := &watching{ticks: make(chan time.Time), done: make(chan int, 1)}
	ctx, cancel := context.WithCancelCause(context.Background())
	w.cancel = cancel
	DeferCleanup(func() { cancel(nil) })
	opts := []cli.Option{cli.WithArgs(args), cli.WithWatchClock(func(time.Duration) <-chan time.Time {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.waits++
		return w.ticks
	})}
	if p != nil {
		opts = append(opts, cli.WithPrompter(p))
	}
	root, err := cli.NewRootCmd(os.Getenv, opts...)
	Expect(err).NotTo(HaveOccurred())
	root.SetOut(&w.stdout)
	root.SetErr(&w.stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)
	root.SetContext(ctx)
	go func() {
		defer GinkgoRecover()
		w.done <- cli.Execute(root)
	}()
	return w
}

// tick hands the watch n ticks, failing if it ended instead.
func (w *watching) tick(n int) {
	for range n {
		select {
		case w.ticks <- time.Time{}:
			w.sent++
		case code := <-w.done:
			w.done <- code
			Fail(fmt.Sprintf("the watch ended (exit %d) before its clock ticked:\n%s", code, w.stderr.String()))
		case <-time.After(10 * time.Second):
			Fail("the watch took no tick in 10s")
		}
	}
}

// poll lets the watch poll n times and returns once it waits again: what those polls did,
// installs and output included, is done.
func (w *watching) poll(n int) {
	w.tick(n)
	Eventually(func() int {
		w.mu.Lock()
		defer w.mu.Unlock()
		return w.waits
	}).WithTimeout(10 * time.Second).Should(BeNumerically(">", w.sent))
}

// printed is the watch's stderr so far; call it after poll.
func (w *watching) printed() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stderr.String()
}

// stop interrupts the watch as ctrl+c does (cli.NotifyContext's cause) and returns how it ended.
func (w *watching) stop() result {
	w.cancel(cli.Interrupted{Signal: syscall.SIGINT})
	return w.end()
}

// end waits for the watch to end on its own.
func (w *watching) end() result {
	var code int
	Eventually(w.done).WithTimeout(10 * time.Second).Should(Receive(&code))
	return result{out: w.stdout.String(), err: w.stderr.String(), code: code}
}

// cancelling answers as scripted until cancel is set, then cancels the next question as ctrl+c
// does.
type cancelling struct {
	*scripted
	cancel atomic.Bool
}

func (c *cancelling) Ask(q cli.Question) (rune, error) {
	if c.cancel.Load() {
		return 0, cli.ErrAborted
	}
	return c.scripted.Ask(q)
}

var _ = Describe("install --watch", func() {
	var tmp, proj, mod, ship string
	read := func(path string) string {
		b, err := os.ReadFile(path)
		Expect(err).NotTo(HaveOccurred())
		return string(b)
	}
	BeforeEach(func() {
		var err error
		tmp, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		proj, mod = filepath.Join(tmp, "proj"), filepath.Join(tmp, "mod")
		ship = filepath.Join(proj, ".claude", "commands", "ship.md")
		writeTree(mod, map[string]string{"lola.yml": "name: example\n", "commands/ship.md": "Ship $ARGUMENTS\n"})
		Expect(os.MkdirAll(filepath.Join(proj, ".claude"), 0o755)).To(Succeed())
		fakeAssistant(tmp, "claude", "2.1.287 (Claude Code)")
	})

	DescribeTable("refuses, writing nothing, unless it can watch one local module directory",
		func(setup, args []string, msg string, hints ...string) {
			other := filepath.Join(tmp, "other")
			writeTree(other, map[string]string{"lola.yml": "name: other\n", "commands/go.md": "Go\n"})
			sub := strings.NewReplacer("<mod>", mod, "<proj>", proj, "<other>", other).Replace
			fill := func(in []string) []string {
				out := make([]string, len(in))
				for i, s := range in {
					out[i] = sub(s)
				}
				return out
			}
			if setup != nil {
				Expect(lola(fill(setup)...).code).To(Equal(0))
			}
			r := lola(fill(args)...)
			Expect(r.code).To(Equal(1), r.err)
			Expect(r.err).To(ContainSubstring(sub(msg)))
			for _, h := range hints {
				Expect(r.err).To(ContainSubstring(sub(h)))
			}
			Expect(ship).NotTo(BeAnExistingFile())
		},
		Entry("install: start --watch flag--> refused (no source)", nil,
			[]string{"install", "--watch", "-C", "<proj>", "-t", "claude-code"},
			"--watch needs the module directory to watch, as in lola install <dir> --watch",
			"hint: usage: lola install <dir> --watch [-t target]",
			"hint: example: lola install ./my-module --root <proj> --target claude-code --watch\n"),
		Entry("install: start --watch flag--> refused (no source, with --json)", nil,
			[]string{"install", "--watch", "--json", "-C", "<proj>", "-t", "claude-code"},
			"--watch needs the module directory to watch",
			`"example: lola install ./my-module --root <proj> --target claude-code --watch"`),
		Entry("install: start --watch flag--> refused (two sources)", nil,
			[]string{"install", "<mod>", "<other>", "--watch", "-C", "<proj>", "-t", "claude-code"},
			"--watch watches one module directory, and 2 sources were given",
			"lola install <mod> --root <proj> --target claude-code --watch",
			"lola install <other> --root <proj> --target claude-code --watch",
			"lola install <mod> <other> --root <proj> --target claude-code\n"),
		Entry("install: start --watch flag--> refused (a cached module's name)", []string{"cache", "add", "<mod>"},
			[]string{"install", "example", "--watch", "-C", "<proj>", "-t", "claude-code"},
			"--watch watches a local module directory, and example is none: a cached module's name, an @market/module, an archive or a git URL",
			"lola install example --root <proj> --target claude-code\n"),
		Entry("install: start --watch flag--> refused (a git URL)", nil,
			[]string{"install", "https://example.com/acme/review.git", "--watch", "-C", "<proj>", "-t", "claude-code"},
			"and https://example.com/acme/review.git is none",
			"lola install https://example.com/acme/review.git --root <proj> --target claude-code\n"),
		Entry("install: start --watch flag--> refused (--json)", nil,
			[]string{"install", "<mod>", "--watch", "--json", "-C", "<proj>", "-t", "claude-code"},
			"--watch prints each install as it happens, which --json cannot",
			"lola install <mod> --root <proj> --target claude-code --watch",
			"lola install <mod> --json --root <proj> --target claude-code"),
		Entry("install: start --watch flag--> refused (-n)", nil,
			[]string{"install", "<mod>", "--watch", "-n", "-C", "<proj>", "-t", "claude-code"},
			"--watch installs each change it sees, and -n writes nothing",
			"lola install <mod> --root <proj> --target claude-code --watch",
			"lola install <mod> --dry-run --root <proj> --target claude-code\n"),
		Entry("install: start --watch flag--> refused (--at)", nil,
			[]string{"install", "<mod>", "--watch", "--at", "example=sha256:" + strings.Repeat("0", 64), "-C", "<proj>", "-t", "claude-code"},
			"--watch installs each version it sees, and --at installs only one",
			"lola install <mod> --root <proj> --target claude-code --watch",
			"lola install <mod> --at example=sha256:"+strings.Repeat("0", 64)+" --root <proj> --target claude-code\n"),
	)

	args := func(extra ...string) []string {
		return append([]string{"install", mod, "-C", proj, "-t", "claude-code", "--watch"}, extra...)
	}
	stopped := func(n, failed string) string {
		return "→ stopped watching " + mod + ": " + n + ", " + failed + " failed\n"
	}

	It("install: done --watch flag--> watching, until ctrl+c stops it", func() {
		w := watch(nil, args()...)
		w.poll(0)
		r := w.stop()
		Expect(r.code).To(Equal(130), r.err)
		Expect(ship).To(BeARegularFile())
		Expect(r.err).To(ContainSubstring("→ watching " + mod + " for changes; ctrl+c stops\n"))
		Expect(r.err).To(HaveSuffix(stopped("0 re-installs", "0")))
	})

	It("install: up to date --watch flag--> watching", func() {
		Expect(lola("install", mod, "-C", proj, "-t", "claude-code").code).To(Equal(0))
		w := watch(nil, args()...)
		w.poll(1)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it now\n"})
		w.poll(2)
		Expect(read(ship)).To(ContainSubstring("Ship it now"))
		r := w.stop()
		Expect(r.code).To(Equal(130), r.err)
		Expect(r.err).To(ContainSubstring("→ watching " + mod + " for changes; ctrl+c stops\n"))
		Expect(r.err).To(HaveSuffix("→ example: 1 change\n" + stopped("1 re-install", "0")))
	})

	It("install: watching --a change (stable for one interval)--> re-run", func() {
		w := watch(nil, args()...)
		w.poll(0)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it now\n"})
		w.poll(1)
		Expect(read(ship)).NotTo(ContainSubstring("Ship it now"), "the poll that first sees a change installs nothing")
		w.poll(1)
		Expect(read(ship)).To(ContainSubstring("Ship it now"))
		r := w.stop()
		Expect(r.err).To(HaveSuffix("→ example: 1 change\n" + stopped("1 re-install", "0")))
	})

	It("says a save that leaves the module's bytes as they were is already up to date", func() {
		w := watch(nil, args()...)
		w.poll(0)
		t := time.Now().Add(time.Hour)
		Expect(os.Chtimes(filepath.Join(mod, "commands", "ship.md"), t, t)).To(Succeed())
		w.poll(2)
		Expect(w.stop().err).To(HaveSuffix("→ example: already up to date\n" + stopped("1 re-install", "0")))
	})

	It("says an edit no assistant reads is a new version with nothing to write", func() {
		w := watch(nil, args()...)
		w.poll(0)
		writeTree(mod, map[string]string{"notes.txt": "for the author\n"})
		w.poll(2)
		Expect(w.stop().err).To(HaveSuffix("→ example: new version, nothing to write\n" + stopped("1 re-install", "0")))
	})

	It("install: watching --a change (still changing)--> watching", func() {
		w := watch(nil, args()...)
		w.poll(0)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it\n"})
		w.poll(1)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it now\n"})
		w.poll(1)
		Expect(read(ship)).NotTo(ContainSubstring("Ship it"), "the module changed again since the last poll")
		w.poll(1)
		Expect(read(ship)).To(ContainSubstring("Ship it now"))
		Expect(w.stop().err).To(HaveSuffix(stopped("1 re-install", "0")))
	})

	It("install: re-run --run (the install succeeds)--> watching, removing a component the module dropped without asking", func() {
		w := watch(nil, args()...)
		w.poll(0)
		Expect(os.Remove(filepath.Join(mod, "commands", "ship.md"))).To(Succeed())
		writeTree(mod, map[string]string{"commands/new.md": "New\n"})
		w.poll(2)
		Expect(ship).NotTo(BeAnExistingFile())
		Expect(filepath.Join(proj, ".claude", "commands", "new.md")).To(BeARegularFile())
		r := w.stop()
		Expect(r.code).To(Equal(130))
		Expect(r.err).To(HaveSuffix("→ example: 2 changes\n" + stopped("1 re-install", "0")))
	})

	It("install: re-run --run (the install fails)--> watching, and installs the next change", func() {
		w := watch(nil, args()...)
		w.poll(0)
		writeTree(mod, map[string]string{"lola.yml": "name: example\nbogus: 1\n"})
		w.poll(2)
		Expect(w.printed()).To(ContainSubstring("error: "))
		writeTree(mod, map[string]string{"lola.yml": "name: example\n", "commands/ship.md": "Ship it now\n"})
		w.poll(2)
		Expect(read(ship)).To(ContainSubstring("Ship it now"))
		r := w.stop()
		Expect(r.code).To(Equal(130))
		Expect(r.err).To(HaveSuffix("→ example: 1 change\n" + stopped("2 re-installs", "1")))
	})

	Context("with an install hook", func() {
		BeforeEach(func() {
			writeTree(mod, map[string]string{"lola.yml": "name: example\nhooks: {pre-install: scripts/setup.sh}\n",
				"scripts/setup.sh": "#!/bin/sh\necho setting up\n"})
		})

		It("install: re-run --no--> watching, asking again only on the next change", func() {
			sp := &scripted{consent: []bool{true, false}}
			w := watch(sp, args("-y")...)
			w.poll(0)
			writeTree(mod, map[string]string{"scripts/setup.sh": "#!/bin/sh\necho setting up again\n", "commands/ship.md": "Ship it now\n"})
			w.poll(4)
			Expect(read(ship)).NotTo(ContainSubstring("Ship it now"))
			r := w.stop()
			Expect(r.code).To(Equal(130), r.err)
			Expect(r.err).To(ContainSubstring("error: example has a pre-install hook, and lola runs hooks only with your consent"))
			Expect(r.err).To(HaveSuffix(stopped("1 re-install", "1")))
			Expect(sp.calls).To(Equal([]string{"consent:Run example's install hooks?", "consent:Run example's install hooks?"}))
		})

		It("counts an install hook that ran as a change, though the install writes no file", func() {
			sp := &scripted{consent: []bool{true, true}}
			w := watch(sp, args("-y")...)
			w.poll(0)
			writeTree(mod, map[string]string{"scripts/setup.sh": "#!/bin/sh\necho setting up again\n"})
			w.poll(2)
			r := w.stop()
			Expect(r.code).To(Equal(130), r.err)
			Expect(r.err).To(HaveSuffix("→ example: 1 change\n" + stopped("1 re-install", "0")))
		})

		It("install: re-run --ctrl+c (at a question, or q)--> cancelled, ending the watch with 4", func() {
			p := &cancelling{scripted: &scripted{consent: []bool{true}}}
			w := watch(p, args("-y")...)
			w.poll(0)
			p.cancel.Store(true)
			writeTree(mod, map[string]string{"scripts/setup.sh": "#!/bin/sh\necho setting up again\n", "commands/ship.md": "Ship it now\n"})
			w.tick(2)
			r := w.end()
			Expect(r.code).To(Equal(4), r.err)
			Expect(r.err).To(HaveSuffix(stopped("1 re-install", "0") + "✗ cancelled — nothing changed in this install\n"))
			Expect(read(ship)).NotTo(ContainSubstring("Ship it now"))
		})

		It("hints a consent that keeps --watch and pins no --at off a terminal", func() {
			r := lola(args()...)
			Expect(r.code).To(Equal(3), r.err)
			Expect(r.err).To(MatchRegexp(`then consent to it: lola install \S+ .*--watch`))
			Expect(r.err).NotTo(ContainSubstring("--at "))
		})
	})

	It("install: watching --ctrl+c--> stopped, with a summary", func() {
		w := watch(nil, args()...)
		w.poll(0)
		writeTree(mod, map[string]string{"commands/new.md": "New\n"})
		w.poll(2)
		r := w.stop()
		Expect(r.code).To(Equal(130), r.err)
		Expect(r.err).To(HaveSuffix(stopped("1 re-install", "0")))
	})

	It("prints each install's report under -v", func() {
		w := watch(nil, args("-v")...)
		w.poll(0)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it now\n"})
		w.poll(2)
		r := w.stop()
		_, after, found := strings.Cut(r.err, "→ example: 1 change\n")
		Expect(found).To(BeTrue(), r.err)
		report, _, _ := strings.Cut(after, "→ stopped watching")
		Expect(report).To(ContainSubstring("✓ update claude-code .claude/commands/ship.md\n"), "the report follows the line")
	})

	It("keeps the cache to the first run's version and the last re-install's", func() {
		versions := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "lola", "modules", "example", "versions")
		w := watch(nil, args()...)
		w.poll(0)
		for _, body := range []string{"Ship two", "Ship three", "Ship four"} {
			writeTree(mod, map[string]string{"commands/ship.md": body + "\n"})
			w.poll(2)
			Expect(read(ship)).To(ContainSubstring(body))
		}
		es, err := os.ReadDir(versions)
		Expect(err).NotTo(HaveOccurred())
		Expect(es).To(HaveLen(2), "the re-installs between them were dropped as each was superseded")
		Expect(w.stop().code).To(Equal(130))
	})

	It("settles when the module is its own install destination", func() {
		w := watch(nil, "install", mod, "-C", mod, "-t", "claude-code", "--watch")
		w.poll(4)
		writeTree(mod, map[string]string{"commands/ship.md": "Ship it now\n"})
		w.poll(6)
		Expect(w.printed()).To(ContainSubstring("→ example: 1 change\n"))
		settled := strings.Count(w.printed(), "→ example:")
		w.poll(6)
		Expect(strings.Count(w.printed(), "→ example:")).To(Equal(settled), "what the install wrote into the folder is installed at most once more, then nothing")
		Expect(w.stop().code).To(Equal(130))
	})
})
