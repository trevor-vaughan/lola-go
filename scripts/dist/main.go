// Command dist builds the release HEAD is tagged with into dist/: for linux, darwin and windows
// on amd64 and arm64, lola_<X.Y.Z>_<os>_<arch>.tar.gz (.zip on windows) holding the binary,
// LICENSE, README.md and third_party/liquid/LICENSE (the vendored liquid's notice, path kept),
// and, beside the archives, a copy of scripts/install.sh and SHA256SUMS over every other file in
// dist/. It refuses unless HEAD carries exactly one vX.Y.Z tag, annotated, and the work tree is
// clean (what .gitignore ignores, such as dist/, does not count). The same commit and Go
// toolchain give the same bytes on every run and every OS: entries sorted, owned by uid and gid
// 0, stamped with the tagged commit's time, and gzip headers with no name or time. That holds for
// an LF checkout with no Go build variables set (GOFLAGS, GOAMD64, GOARM64, GOEXPERIMENT, go env
// -w settings). Run it through `task release:dist`.
package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trevor-vaughan/lola-go/internal/errs"
)

// versionFlag stamps the version, as `task build` does (.taskfiles/go.yml).
const versionFlag = "-X github.com/trevor-vaughan/lola-go/internal/cli.version="

// releaseTag matches a release tag; keep identical to RELEASE_TAG_RE in scripts/release-bump.sh.
var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// platforms are the GOOS/GOARCH pairs a release ships.
var platforms = [][2]string{
	{"darwin", "amd64"}, {"darwin", "arm64"},
	{"linux", "amd64"}, {"linux", "arm64"},
	{"windows", "amd64"}, {"windows", "arm64"},
}

// file is one archive entry.
type file struct {
	name string
	mode fs.FileMode
	data []byte
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		for _, hint := range errs.Hints(err) {
			fmt.Fprintln(os.Stderr, "  hint:", hint)
		}
		os.Exit(1)
	}
}

// run builds the release at HEAD of the repository holding the working directory into its dist/.
func run() error {
	top, err := git(".", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	root := strings.TrimSpace(top)
	tag, when, err := taggedRelease(root)
	if err != nil {
		return err
	}
	var docs []file
	for _, name := range []string{"LICENSE", "README.md", "third_party/liquid/LICENSE"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return fmt.Errorf("reading %s for the archives: %w", name, err)
		}
		docs = append(docs, file{name: name, mode: 0o644, data: data})
	}
	dist := filepath.Join(root, "dist")
	if err := os.RemoveAll(dist); err != nil {
		return err
	}
	if err := os.Mkdir(dist, 0o755); err != nil {
		return err
	}
	build, err := os.MkdirTemp("", "lola-dist-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(build) }()
	for _, p := range platforms {
		goos, goarch := p[0], p[1]
		bin, ext, write := "lola", ".tar.gz", writeTarGz
		if goos == "windows" {
			bin, ext, write = "lola.exe", ".zip", writeZip
		}
		out := filepath.Join(build, goos+"_"+goarch, bin)
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags", versionFlag+tag, "-o", out, "./cmd/lola")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
		cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("go build for %s/%s: %w", goos, goarch, err)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			return err
		}
		name := fmt.Sprintf("lola_%s_%s_%s%s", strings.TrimPrefix(tag, "v"), goos, goarch, ext)
		var buf bytes.Buffer
		if err := write(&buf, append([]file{{name: bin, mode: 0o755, data: data}}, docs...), when); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dist, name), buf.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "✓", name)
	}
	script, err := os.ReadFile(filepath.Join(root, "scripts", "install.sh"))
	if err != nil {
		return err
	}
	//nolint:gosec // G703: dist is under the repository root git reports, as the archives' paths are
	if err := os.WriteFile(filepath.Join(dist, "install.sh"), script, 0o755); err != nil {
		return err
	}
	if err := writeSums(dist); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "✓ %s built into dist/\n", tag)
	return nil
}

// taggedRelease returns HEAD's release tag and its commit's time. It refuses unless HEAD carries
// exactly one vX.Y.Z tag, annotated, and the work tree is clean.
func taggedRelease(root string) (string, time.Time, error) {
	out, err := git(root, "tag", "--points-at", "HEAD")
	if err != nil {
		return "", time.Time{}, err
	}
	var tags []string
	for t := range strings.FieldsSeq(out) {
		if releaseTag.MatchString(t) {
			tags = append(tags, t)
		}
	}
	switch len(tags) {
	case 0:
		return "", time.Time{}, errs.WithHints(
			errors.New("HEAD carries no vX.Y.Z tag; a release builds only from its tag"),
			"task release:bump")
	case 1:
	default:
		return "", time.Time{}, errs.WithHints(
			fmt.Errorf("HEAD carries more than one release tag (%s); a release has one version", strings.Join(tags, ", ")),
			"git tag -d "+tags[len(tags)-1])
	}
	tag := tags[0]
	kind, err := git(root, "cat-file", "-t", "refs/tags/"+tag)
	if err != nil {
		return "", time.Time{}, err
	}
	if strings.TrimSpace(kind) != "tag" {
		return "", time.Time{}, errs.WithHints(
			fmt.Errorf("%s is a lightweight tag; a release tag is annotated and carries the release notes", tag),
			fmt.Sprintf("git tag -d %s && task release:bump -- %s", tag, strings.TrimPrefix(tag, "v")))
	}
	status, err := git(root, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", time.Time{}, err
	}
	if status != "" {
		return "", time.Time{}, errs.WithHints(
			errors.New("the work tree is not clean; a release builds only what its tag records"),
			"git status")
	}
	stamp, err := git(root, "log", "-1", "--format=%ct", "HEAD")
	if err != nil {
		return "", time.Time{}, err
	}
	secs, err := strconv.ParseInt(strings.TrimSpace(stamp), 10, 64)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("reading HEAD's commit time %q: %w", stamp, err)
	}
	return tag, time.Unix(secs, 0).UTC(), nil
}

// writeTarGz writes files as a gzip'd tar, sorted by name, whose bytes depend only on the files
// and mtime: USTAR headers owned by 0:0 with no user or group name, and a gzip header with no
// name or time.
func writeTarGz(w io.Writer, files []file, mtime time.Time) error {
	sorted := slices.Clone(files)
	slices.SortFunc(sorted, func(a, b file) int { return strings.Compare(a.name, b.name) })
	gz, err := gzip.NewWriterLevel(w, gzip.DefaultCompression)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(gz)
	for _, f := range sorted {
		hdr := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     f.name,
			Mode:     int64(f.mode),
			Size:     int64(len(f.data)),
			ModTime:  mtime,
			Format:   tar.FormatUSTAR,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := tw.Write(f.data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// writeZip writes files as a zip, sorted by name, deflated, stamped with mtime in UTC and keeping
// their modes.
func writeZip(w io.Writer, files []file, mtime time.Time) error {
	sorted := slices.Clone(files)
	slices.SortFunc(sorted, func(a, b file) int { return strings.Compare(a.name, b.name) })
	zw := zip.NewWriter(w)
	for _, f := range sorted {
		hdr := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: mtime.UTC()}
		hdr.SetMode(f.mode)
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := fw.Write(f.data); err != nil {
			return err
		}
	}
	return zw.Close()
}

// writeSums writes dir/SHA256SUMS, one "<sha256 hex>  <name>" line per other file in dir, sorted
// by name: the format sha256sum -c and shasum -a 256 -c read.
func writeSums(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var sums strings.Builder
	for _, e := range entries {
		if e.Name() == "SHA256SUMS" {
			continue
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file; dist/ holds only release files", e.Name())
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(data), e.Name())
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums.String()), 0o644)
}

// git runs git in dir and returns its stdout; a failure carries git's stderr.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
