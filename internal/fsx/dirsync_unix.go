//go:build !windows

package fsx

import (
	"errors"
	"os"
)

// SyncDir fsyncs the directory dir, so a rename into it survives a crash.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
