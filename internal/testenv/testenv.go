// Package testenv isolates specs from the developer's home, XDG dirs and git config.
package testenv

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/onsi/ginkgo/v2"
)

// Isolate points HOME, every XDG base dir and git's config/identity at a fresh temp dir for
// the current spec, clears LOLA_HOME (the Python lola's home) and returns that dir. PATH
// becomes <dir>/bin, where a spec may put fake assistant binaries, followed by a separate temp
// dir that symlinks only the tools specs and their hook scripts run (specTools). Sharing no directory with the developer's PATH means a
// real assistant is never found, wherever it is installed. The working directory becomes the
// empty <dir>/cwd. Values are restored after the spec.
func Isolate() string {
	t := ginkgo.GinkgoT()
	root := t.TempDir()
	tools := t.TempDir() // outside root, which specs may hash or walk
	search := []string{filepath.Join(root, "bin"), tools}
	realTools := map[string]string{} // resolved now: t.Setenv below replaces PATH
	for _, tool := range specTools {
		if p, err := exec.LookPath(tool); err == nil {
			realTools[tool] = p
		}
	}
	env := map[string]string{
		"HOME":                filepath.Join(root, "home"),
		"PATH":                strings.Join(search, string(os.PathListSeparator)),
		"XDG_CONFIG_HOME":     filepath.Join(root, "config"),
		"XDG_CACHE_HOME":      filepath.Join(root, "cache"),
		"XDG_STATE_HOME":      filepath.Join(root, "state"),
		"XDG_DATA_HOME":       filepath.Join(root, "data"),
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_SYSTEM":   os.DevNull,
		"GIT_AUTHOR_NAME":     "lola-test",
		"GIT_AUTHOR_EMAIL":    "lola-test@invalid",
		"GIT_COMMITTER_NAME":  "lola-test",
		"GIT_COMMITTER_EMAIL": "lola-test@invalid",
		"NO_COLOR":            "1",
		"LOLA_COLOR":          "",
		"LOLA_HOME":           "", // the Python lola's home, which lola migrate reads
		"COLUMNS":             "", // a width would cut human output's long cells
		"LINES":               "", // a height would open the viewer on WithTerminals' buffers
		"LOLA_PAGER":          "", // the caller's pager would page WithTerminals' output
		"NO_PAGER":            "",
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	// Specs run from a git hook or `git rebase --exec` inherit variables that point git at the
	// caller's repository, so a fixture's git commands would write into it. These are `git
	// rev-parse --local-env-vars`, plus GIT_NAMESPACE and GIT_CEILING_DIRECTORIES.
	for _, k := range []string{"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
		"GIT_OBJECT_DIRECTORY", "GIT_DIR", "GIT_WORK_TREE", "GIT_IMPLICIT_WORK_TREE", "GIT_GRAFT_FILE", "GIT_INDEX_FILE",
		"GIT_NO_REPLACE_OBJECTS", "GIT_REPLACE_REF_BASE", "GIT_PREFIX", "GIT_SHALLOW_FILE", "GIT_COMMON_DIR",
		"GIT_NAMESPACE", "GIT_CEILING_DIRECTORIES"} {
		t.Setenv(k, "") // restores the caller's value after the spec
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("testenv: %v", err)
		}
	}
	// git commit and fetch start a detached `git maintenance run --auto` that outlives them and
	// takes locks in .git, racing specs that snapshot a repository or remove its temp dir.
	// The environment carries it past ServeGitTLS, which replaces GIT_CONFIG_GLOBAL.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "maintenance.auto")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	for _, dir := range []string{"home", "bin"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatalf("testenv: %v", err)
		}
	}
	for tool, p := range realTools {
		if err := os.Symlink(p, filepath.Join(tools, tool)); err != nil {
			t.Fatalf("testenv: %v", err)
		}
	}
	// The package directory sits below the developer's checkout; a .lola/ in it or a parent
	// would make every spec a project one.
	cwd := filepath.Join(root, "cwd") // empty, so no relative name a spec uses resolves to a fixture
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatalf("testenv: %v", err)
	}
	t.Chdir(cwd)
	return root
}

// homeLike matches a path below a home directory as Unix systems lay them out.
var homeLike = regexp.MustCompile(`^(/home/|/Users/|/root(/|$))`)

// OutsideHome points TMPDIR at /tmp for the current spec when it lies below a home directory,
// so a later Isolate (or TempDir) yields a path no home-directory rule matches. For specs that
// need a root that is not home-shaped, whatever the developer's TMPDIR. It skips the spec where
// there is no /tmp to use. Values are restored after the spec.
func OutsideHome() {
	t := ginkgo.GinkgoT()
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil || !homeLike.MatchString(tmp) {
		return
	}
	if fi, err := os.Stat("/tmp"); err != nil || !fi.IsDir() {
		ginkgo.Skip("TMPDIR is below a home directory and there is no /tmp to use instead")
	}
	t.Setenv("TMPDIR", "/tmp")
}

// ServeGit serves the bare repositories below root over loopback HTTP, with git's own
// http-backend, for the current spec, and returns the base URL: root/x.git is cloned from
// <url>/x.git. The backend reads no global or system git config. Call it after Isolate.
func ServeGit(root string) string {
	return ServeGitWith(root, nil)
}

// ServeGitWith is ServeGit that calls seen, when set, with every request before serving it, on
// the server's goroutine: a spec counts the requests lola makes, or looks at the file system
// while a fetch is in flight.
func ServeGitWith(root string, seen func(*http.Request)) string {
	srv := httptest.NewServer(gitBackend(root, seen))
	ginkgo.GinkgoT().Cleanup(srv.Close)
	return srv.URL
}

// gitBackend is git's http-backend over the bare repositories below root, reading no global or
// system git config, calling seen, when set, with every request first.
func gitBackend(root string, seen func(*http.Request)) http.Handler {
	t := ginkgo.GinkgoT()
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		t.Fatalf("testenv: git --exec-path: %v", err)
	}
	h := &cgi.Handler{Path: filepath.Join(strings.TrimSpace(string(out)), "git-http-backend"), Env: []string{
		"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_SYSTEM=" + os.DevNull}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen(r)
		}
		h.ServeHTTP(w, r)
	})
}

// specHost is the name ServeGitTLS serves at: a reserved name (RFC 6761 .test), which no
// resolver answers, so only the spec's own git config can lead it anywhere.
const specHost = "lola.test"

// ServeGitTLS is ServeGitWith over https, at https://lola.test:<port>: lola refuses remote
// profiles that name a host by an IP address, localhost, or plain http, so specs of remote profiles serve their repositories this way. The server's
// certificate is made for the spec, for lola.test alone. A git config of the spec's own, which
// GIT_CONFIG_GLOBAL points git at for the spec (lola passes it on), resolves lola.test to the
// server on loopback (http.curloptResolve) and trusts the certificate (http.sslCAInfo); no lola
// code knows the server is a spec's, or needs a loopback exception. Isolate's GIT_CONFIG_GLOBAL
// of /dev/null comes back after the spec.
func ServeGitTLS(root string, seen func(*http.Request)) string {
	t := ginkgo.GinkgoT()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("testenv: %v", err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: specHost}, DNSNames: []string{specHost},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("testenv: %v", err)
	}
	dir := t.TempDir()
	ca := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("testenv: %v", err)
	}
	srv := httptest.NewUnstartedServer(gitBackend(root, seen))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12} // DevSkim: ignore DS112852 - a minimum-version floor (TLS 1.3 still negotiates) on a test server
	srv.StartTLS()
	t.Cleanup(srv.Close)
	_, port, _ := strings.Cut(strings.TrimPrefix(srv.URL, "https://"), ":")
	config := filepath.Join(dir, "gitconfig")
	body := "[http]\n\tcurloptResolve = " + specHost + ":" + port + ":127.0.0.1\n\tsslCAInfo = " + ca + "\n"
	if err := os.WriteFile(config, []byte(body), 0o600); err != nil {
		t.Fatalf("testenv: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	return "https://" + specHost + ":" + port
}

// specTools are the programs specs, fake assistants and hook scripts invoke through PATH.
var specTools = []string{"sh", "git", "sleep", "touch", "cat", "mkdir", "rm", "cp", "env"}
