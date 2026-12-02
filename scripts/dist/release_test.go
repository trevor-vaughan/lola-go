package main

import (
	"os"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/trevor-vaughan/lola-go/internal/errs"
	"github.com/trevor-vaughan/lola-go/internal/testenv"
)

var _ = Describe("the tagged release at HEAD", func() {
	var repo string
	mustGit := func(args ...string) {
		GinkgoHelper()
		out, err := git(repo, args...)
		Expect(err).NotTo(HaveOccurred(), out)
	}
	BeforeEach(func() {
		repo = filepath.Join(testenv.Isolate(), "repo")
		Expect(os.MkdirAll(repo, 0o755)).To(Succeed())
		GinkgoT().Setenv("GIT_AUTHOR_DATE", "2026-01-02T03:04:05+00:00")
		GinkgoT().Setenv("GIT_COMMITTER_DATE", "2026-01-02T03:04:05+00:00")
		mustGit("init", "-q")
		Expect(os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("/dist/\n"), 0o644)).To(Succeed())
		mustGit("add", ".gitignore")
		mustGit("commit", "-q", "-m", "chore: init")
	})

	It("returns the annotated vX.Y.Z tag and the tagged commit's time", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		tag, when, err := taggedRelease(repo)
		Expect(err).NotTo(HaveOccurred())
		Expect(tag).To(Equal("v1.2.3"))
		Expect(when).To(BeTemporally("==", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)))
	})

	It("ignores what .gitignore ignores, such as an earlier dist/", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		Expect(os.MkdirAll(filepath.Join(repo, "dist"), 0o755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(repo, "dist", "stale.txt"), []byte("x"), 0o644)).To(Succeed())
		_, _, err := taggedRelease(repo)
		Expect(err).NotTo(HaveOccurred())
	})

	It("refuses HEAD with no vX.Y.Z tag, whatever other tags it carries", func() {
		mustGit("tag", "-a", "work", "-m", "work")
		mustGit("tag", "-a", "v1.2", "-m", "not a release")
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("HEAD carries no vX.Y.Z tag")))
		Expect(errs.Hints(err)).To(ConsistOf("task release:bump"))
	})

	It("refuses a release tag on an earlier commit", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		mustGit("commit", "-q", "--allow-empty", "-m", "fix: later")
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("HEAD carries no vX.Y.Z tag")))
	})

	It("refuses a lightweight release tag", func() {
		mustGit("tag", "v1.2.3")
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("v1.2.3 is a lightweight tag")))
		Expect(errs.Hints(err)).To(ConsistOf("git tag -d v1.2.3 && task release:bump -- 1.2.3"))
	})

	It("refuses two release tags on HEAD", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		mustGit("tag", "-a", "v1.2.4", "-m", "lola v1.2.4")
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("HEAD carries more than one release tag (v1.2.3, v1.2.4)")))
		Expect(errs.Hints(err)).To(ConsistOf("git tag -d v1.2.4"))
	})

	It("refuses a work tree with an untracked file", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		Expect(os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x"), 0o644)).To(Succeed())
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("the work tree is not clean")))
		Expect(errs.Hints(err)).To(ConsistOf("git status"))
	})

	It("refuses a work tree with a modified tracked file", func() {
		mustGit("tag", "-a", "v1.2.3", "-m", "lola v1.2.3")
		Expect(os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("/dist/\n/bin/\n"), 0o644)).To(Succeed())
		_, _, err := taggedRelease(repo)
		Expect(err).To(MatchError(ContainSubstring("the work tree is not clean")))
	})
})
