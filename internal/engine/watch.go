package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/trevor-vaughan/lola-go/internal/source"
)

// WatchInterval is how often lola install --watch reads its folder's signature, and how long a
// changed signature must hold before the install runs again.
const WatchInterval = 500 * time.Millisecond

// WatchedFolder is the local directory source lola install --watch polls (WatchFolder).
type WatchedFolder struct {
	// Dir is the folder as the install resolves it (links evaluated), which the CLI names.
	Dir  string
	spec source.Spec
}

// WatchFolder resolves arg, an install argument, and --path to the folder source a watch polls.
// ok is false when arg is no local directory: a cached module's name, an @market/module address,
// an archive or a git URL. err is source.Parse's refusal of arg.
func WatchFolder(arg, path, cwd string) (WatchedFolder, bool, error) {
	spec, ok, err := source.Parse(arg, cwd)
	if err != nil || !ok || spec.Kind != source.KindFolder {
		return WatchedFolder{}, false, err
	}
	spec.Path = path
	return WatchedFolder{Dir: spec.Location, spec: spec}, true, nil
}

// Signature digests the path, size, modification time and mode of every file a fetch of the
// folder reads (source.FolderFiles), following links as the fetch does. A file gone between the
// listing and its stat signs as gone; a folder that cannot be listed signs as that error, so its
// loss settles like any change and the install that follows reports it.
func (w WatchedFolder) Signature(ctx context.Context) string {
	root, files, err := source.FolderFiles(ctx, w.spec)
	if err != nil {
		return "unlisted: " + err.Error()
	}
	h := sha256.New()
	for _, f := range files {
		rel := filepath.ToSlash(f)
		fi, err := os.Stat(filepath.Join(root, f))
		if err != nil {
			fmt.Fprintf(h, "%s\x00gone\x00", rel)
			continue
		}
		fmt.Fprintf(h, "%s\x00%d\x00%d\x00%s\x00", rel, fi.Size(), fi.ModTime().UnixNano(), fi.Mode())
	}
	return hex.EncodeToString(h.Sum(nil))
}

// WatchRequest is a watch of Folder. Since is its Signature taken before the install the watch
// follows, so a change made while that install ran is installed after it. After is the clock,
// time.After when nil. Run is one install of the watched request: it reports a run that failed
// itself and returns nil to go on watching; an error it returns ends the watch.
type WatchRequest struct {
	Folder WatchedFolder
	Since  string
	After  func(time.Duration) <-chan time.Time
	Run    func(context.Context) error
}

// Watch polls req.Folder every WatchInterval and calls req.Run once its signature differs from
// the one last installed and is the same as at the poll before, so a save made of several writes
// installs once. A run's signature counts as installed whether the run succeeded or not, so a
// failure is not retried until the folder changes again. Watch returns ctx's cause when ctx ends,
// or the error Run returns.
func Watch(ctx context.Context, req WatchRequest) error {
	after := req.After
	if after == nil {
		after = time.After
	}
	installed, last := req.Since, req.Since
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-after(WatchInterval):
		}
		now := req.Folder.Signature(ctx)
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		if now != installed && now == last {
			if err := req.Run(ctx); err != nil {
				return err
			}
			installed = now
		}
		last = now
	}
}
