package module

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"

	"go.yaml.in/yaml/v3"
)

// adapter converts one plugin format into a lola manifest. It runs only on
// fetched content, in cache add and check, and its result is written down by Normalize, so a
// cached module never needs it again.
type adapter interface {
	// manifest is the file, relative to the module root, whose presence selects the adapter.
	manifest() string
	// read converts the format's manifest in dir. ok is false when the file is not this
	// format's manifest after all; warnings say why, and detection moves on.
	read(dir string) (lf *lolaFile, warnings []string, ok bool, err error)
}

// adapters lists the format adapters in detection precedence (ADR #243 §4).
func adapters() []adapter { return []adapter{agentPlugins{}, claudePlugin{}} }

// FormatManifests lists every manifest Detect reads: the lola manifests, then each adapter's.
func FormatManifests() []string {
	out := ManifestNames()
	for _, a := range adapters() {
		out = append(out, a.manifest())
	}
	return out
}

// Detect reads the module rooted at freshly fetched content: from its lola manifest, else the
// first plugin manifest an adapter accepts, else its native layout. Every
// lower-precedence manifest present is recorded as shadowed, with a warning, unless it is a
// plugin manifest that says nothing the winner does not (a plugin published for several tools).
func Detect(dir, fallbackName string, known []string) (*Module, error) {
	return detect(dir, fallbackName, known, adapters())
}

// detect is Detect with the adapters given; without any it is Load.
func detect(dir, fallbackName string, known []string, as []adapter) (*Module, error) {
	m := &Module{Format: "native", Name: fallbackName}
	lf, err := readLolaFile(dir, m)
	if err != nil {
		return nil, err
	}
	for _, a := range as {
		switch _, err := os.Lstat(filepath.Join(dir, a.manifest())); {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return nil, ioFail(a.manifest(), err)
		}
		if lf != nil {
			if !agrees(dir, lf, a) {
				m.Shadowed = append(m.Shadowed, a.manifest())
				m.Warnings = append(m.Warnings, ShadowWarning(m.Manifest, a.manifest()))
			}
			continue
		}
		got, warnings, ok, err := a.read(dir)
		if err != nil {
			return nil, err
		}
		m.Warnings = append(m.Warnings, warnings...)
		if ok {
			lf, m.Manifest = got, a.manifest()
		}
	}
	if lf != nil {
		if err := m.apply(lf); err != nil {
			return nil, err
		}
	}
	return build(dir, m, known)
}

// agrees reports whether a's manifest in dir, shadowed by winner, says nothing winner does not:
// it lists winner's components exactly (an unlisted kind is discovered, so absence is not
// silence), and every other field it sets but format, winner sets alike, maps key by key. A
// manifest a cannot read does not agree.
func agrees(dir string, winner *lolaFile, a adapter) bool {
	shadowed, _, ok, err := a.read(dir)
	if err != nil || !ok {
		return false
	}
	var enc [2]map[string]any
	for i, lf := range []*lolaFile{winner, shadowed} {
		b, err := yaml.Marshal(lf)
		if err != nil || yaml.Unmarshal(b, &enc[i]) != nil {
			return false
		}
	}
	w, s := enc[0], enc[1]
	if !reflect.DeepEqual(w["components"], s["components"]) {
		return false
	}
	delete(s, "format")
	delete(s, "components")
	return within(s, w)
}

// within reports whether s is in w: each key of a map s is in map w with a value within it, and
// any other value equals w.
func within(s, w any) bool {
	sm, ok := s.(map[string]any)
	if !ok {
		return reflect.DeepEqual(s, w)
	}
	wm, ok := w.(map[string]any)
	if !ok {
		return false
	}
	for k, v := range sm {
		if wv, ok := wm[k]; !ok || !within(v, wv) {
			return false
		}
	}
	return true
}
