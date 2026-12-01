package engine_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/engine"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("the folder a watch reads", func() {
	var dir string
	ctx := context.Background()
	BeforeEach(func() {
		var err error
		dir, err = filepath.EvalSymlinks(testenv.Isolate())
		Expect(err).NotTo(HaveOccurred())
		dir = filepath.Join(dir, "mod")
		writeTree(dir, map[string]string{"lola.yml": "name: example\n", "commands/ship.md": "Ship\n"})
	})

	It("is a local directory, named as the install resolves it", func() {
		folder, ok, err := engine.WatchFolder("mod", "", filepath.Dir(dir))
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeTrue())
		Expect(folder.Dir).To(Equal(dir))
	})

	DescribeTable("is no other install argument",
		func(arg string) {
			Expect(os.WriteFile(filepath.Join(filepath.Dir(dir), "mod.tar.gz"), []byte("not read"), 0o644)).To(Succeed())
			_, ok, err := engine.WatchFolder(arg, "", filepath.Dir(dir))
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeFalse())
		},
		Entry("a cached module's name", "example"),
		Entry("an @market/module address", "@acme/review"),
		Entry("an archive", "mod.tar.gz"),
		Entry("a git URL", "https://example.com/acme/review.git"),
	)

	It("signs each file's path, size, modification time and mode, and nothing else", func() {
		folder, _, err := engine.WatchFolder(dir, "", "/")
		Expect(err).NotTo(HaveOccurred())
		before := folder.Signature(ctx)
		Expect(before).To(Equal(folder.Signature(ctx)), "an unchanged folder signs the same")
		Expect(os.WriteFile(filepath.Join(dir, "commands", "ship.md"), []byte("Ship\n"), 0o644)).To(Succeed())
		ship := filepath.Join(dir, "commands", "ship.md")
		t := time.Now().Add(time.Hour)
		Expect(os.Chtimes(ship, t, t)).To(Succeed())
		Expect(folder.Signature(ctx)).NotTo(Equal(before), "the same bytes written later sign differently")
	})

	It("signs a folder it cannot list as that error, so its loss reads as a change", func() {
		folder, _, err := engine.WatchFolder(dir, "", "/")
		Expect(err).NotTo(HaveOccurred())
		before := folder.Signature(ctx)
		Expect(os.RemoveAll(dir)).To(Succeed())
		gone := folder.Signature(ctx)
		Expect(gone).To(HavePrefix("unlisted: "))
		Expect(gone).NotTo(Equal(before))
		Expect(folder.Signature(ctx)).To(Equal(gone), "a lasting error signs the same, so it settles")
	})

	It("signs a file's mode", func() {
		if runtime.GOOS == "windows" {
			Skip("Windows has no execute bit")
		}
		folder, _, err := engine.WatchFolder(dir, "", "/")
		Expect(err).NotTo(HaveOccurred())
		before := folder.Signature(ctx)
		Expect(os.Chmod(filepath.Join(dir, "commands", "ship.md"), 0o755)).To(Succeed())
		Expect(folder.Signature(ctx)).NotTo(Equal(before))
	})
})

// watchClock is a Watch's clock the spec turns by hand. After hands out one unbuffered channel, so
// the watch takes a tick only while it waits, and records each wait.
type watchClock struct {
	ticks chan time.Time
	mu    sync.Mutex
	asked []time.Duration // the interval of each wait, in order
	sent  int             // the ticks the watch took
}

func (c *watchClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, d)
	return c.ticks
}

func (c *watchClock) waits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.asked...)
}

// tick hands the watch n ticks; done fails the spec if the watch ended instead.
func (c *watchClock) tick(n int, done <-chan error) {
	for range n {
		select {
		case c.ticks <- time.Time{}:
			c.sent++
		case err := <-done:
			Fail(fmt.Sprintf("the watch ended before its clock ticked: %v", err))
		case <-time.After(10 * time.Second):
			Fail("the watch took no tick in 10s")
		}
	}
}

// poll lets the watch poll n times and returns once it waits again: what those polls did is done.
func (c *watchClock) poll(n int, done <-chan error) {
	c.tick(n, done)
	Eventually(func() int { return len(c.waits()) }).WithTimeout(10 * time.Second).Should(BeNumerically(">", c.sent))
}

var _ = Describe("watching a module folder", func() {
	var (
		dir    string
		clock  *watchClock
		runs   int // written by Run on the watch's goroutine, read after poll
		runErr error
		done   chan error
		ctx    context.Context
		cancel context.CancelCauseFunc
		watch  sync.WaitGroup // the watch's goroutine, so one spec's watch is over before the next resets runs
	)
	BeforeEach(func() {
		dir = filepath.Join(testenv.Isolate(), "mod")
		writeTree(dir, map[string]string{"lola.yml": "name: example\n", "commands/ship.md": "Ship\n"})
		clock, runs, runErr, done = &watchClock{ticks: make(chan time.Time)}, 0, nil, make(chan error, 1)
		//nolint:fatcontext // a fresh root context per spec, not one nested in the last
		ctx, cancel = context.WithCancelCause(context.Background())
		DeferCleanup(func() { cancel(nil); watch.Wait() })
	})
	start := func(path string) {
		folder, ok, err := engine.WatchFolder(dir, path, filepath.Dir(dir))
		Expect(err).NotTo(HaveOccurred())
		Expect(ok).To(BeTrue())
		since := folder.Signature(ctx)
		watch.Go(func() {
			defer GinkgoRecover()
			done <- engine.Watch(ctx, engine.WatchRequest{Folder: folder, Since: since, After: clock.After,
				Run: func(context.Context) error { runs++; return runErr }})
		})
	}
	ship := func() string { return filepath.Join(dir, "commands", "ship.md") }

	It("polls every 500 ms and runs nothing while the folder is as it was", func() {
		start("")
		clock.poll(3, done)
		Expect(runs).To(BeZero())
		Expect(engine.WatchInterval).To(Equal(500 * time.Millisecond))
		Expect(clock.waits()).To(HaveEach(engine.WatchInterval))
	})

	It("runs once a change has held for one interval, not on the poll that first sees it, and not again until the next change", func() {
		start("")
		writeTree(dir, map[string]string{"commands/ship.md": "Ship it\n"})
		clock.poll(1, done)
		Expect(runs).To(BeZero(), "the first poll that sees the change waits for it to hold")
		clock.poll(1, done)
		Expect(runs).To(Equal(1))
		clock.poll(3, done)
		Expect(runs).To(Equal(1))
		writeTree(dir, map[string]string{"commands/new.md": "New\n"})
		clock.poll(2, done)
		Expect(runs).To(Equal(2))
	})

	It("waits while the folder keeps changing, as an editor's save in several writes does", func() {
		start("")
		tmp := filepath.Join(dir, "commands", ".ship.md.swp")
		Expect(os.WriteFile(tmp, []byte("Ship it now\n"), 0o644)).To(Succeed())
		clock.poll(1, done)
		Expect(os.Rename(tmp, ship())).To(Succeed())
		clock.poll(1, done)
		Expect(runs).To(BeZero(), "the folder changed again since the last poll")
		clock.poll(1, done)
		Expect(runs).To(Equal(1), "one install for the whole save")
	})

	DescribeTable("sees every change a fetch would copy",
		func(change func()) {
			start("")
			change()
			clock.poll(2, done)
			Expect(runs).To(Equal(1))
		},
		Entry("a file added", func() { writeTree(dir, map[string]string{"commands/new.md": "New\n"}) }),
		Entry("a file removed", func() { Expect(os.Remove(ship())).To(Succeed()) }),
		Entry("a file resized", func() { writeTree(dir, map[string]string{"commands/ship.md": "Ship it now\n"}) }),
		Entry("a file written again, same size", func() {
			t := time.Now().Add(time.Hour)
			Expect(os.Chtimes(ship(), t, t)).To(Succeed())
		}),
		Entry("a file made executable", func() {
			if runtime.GOOS == "windows" {
				Skip("Windows has no execute bit")
			}
			Expect(os.Chmod(ship(), 0o755)).To(Succeed())
		}),
		Entry("the folder removed", func() { Expect(os.RemoveAll(dir)).To(Succeed()) }),
	)

	DescribeTable("ignores what a fetch would not copy",
		func(inGit bool, change func()) {
			if inGit {
				writeTree(dir, map[string]string{".gitignore": "build/\n"})
				gitIn(dir, "init", "-q")
				gitIn(dir, "add", "-A")
				gitIn(dir, "-c", "user.name=lola-test", "-c", "user.email=lola-test@invalid", "commit", "-qm", "init")
			}
			start("")
			change()
			clock.poll(3, done)
			Expect(runs).To(BeZero())
		},
		Entry("node_modules", false, func() { writeTree(dir, map[string]string{"node_modules/x/index.js": "x\n"}) }),
		Entry("a gitignored file", true, func() { writeTree(dir, map[string]string{"build/out.txt": "out\n"}) }),
		Entry(".git, as a commit changes it", true, func() {
			gitIn(dir, "-c", "user.name=lola-test", "-c", "user.email=lola-test@invalid", "commit", "-q", "--allow-empty", "-m", "empty")
		}),
	)

	It("watches only the module root --path picks", func() {
		writeTree(dir, map[string]string{"plugins/review/commands/a.md": "A\n", "other/b.md": "B\n"})
		start("plugins/review")
		writeTree(dir, map[string]string{"other/b.md": "B changed\n"})
		clock.poll(3, done)
		Expect(runs).To(BeZero())
		writeTree(dir, map[string]string{"plugins/review/commands/a.md": "A changed\n"})
		clock.poll(2, done)
		Expect(runs).To(Equal(1))
	})

	It("ends with the error Run returns", func() {
		runErr = errors.New("cancelled at a question")
		start("")
		writeTree(dir, map[string]string{"commands/new.md": "New\n"})
		clock.tick(2, done)
		Eventually(done).WithTimeout(10 * time.Second).Should(Receive(MatchError("cancelled at a question")))
		Expect(runs).To(Equal(1))
	})

	It("ends with its context's cause when it ends during a run, running nothing more", func() {
		folder, _, err := engine.WatchFolder(dir, "", filepath.Dir(dir))
		Expect(err).NotTo(HaveOccurred())
		since := folder.Signature(ctx)
		watch.Go(func() {
			defer GinkgoRecover()
			done <- engine.Watch(ctx, engine.WatchRequest{Folder: folder, Since: since, After: clock.After,
				Run: func(context.Context) error { runs++; cancel(errors.New("interrupt")); return nil }})
		})
		writeTree(dir, map[string]string{"commands/new.md": "New\n"})
		clock.tick(2, done)
		Eventually(done).WithTimeout(10 * time.Second).Should(Receive(MatchError("interrupt")))
		Expect(runs).To(Equal(1))
	})

	It("ends with its context's cause while it waits, running nothing", func() {
		start("")
		clock.poll(1, done)
		cancel(errors.New("interrupt"))
		Eventually(done).WithTimeout(10 * time.Second).Should(Receive(MatchError("interrupt")))
		Expect(runs).To(BeZero())
	})
})
