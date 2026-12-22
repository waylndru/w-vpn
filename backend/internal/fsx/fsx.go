// Package fsx writes files so that a power cut never leaves a broken one
// under the real name: the router has no battery and its disk is USB flash.
package fsx

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Save streams r into dest: a temp file, flushed to the disk, then renamed.
// Fewer than min bytes is an error (an error page instead of the file). If
// dest already holds the same content it is only touched and changed is false.
func Save(dest string, mode os.FileMode, r io.Reader, min int64) (changed bool, err error) {
	tmp := dest + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return false, err
	}
	defer os.Remove(tmp) // no-op once renamed
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), r)
	if err == nil && n < min {
		err = fmt.Errorf("file too small (%d bytes)", n)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return false, err
	}
	if sameContent(dest, n, h.Sum(nil)) {
		now := time.Now()
		_ = os.Chtimes(dest, now, now)
		return false, nil
	}
	if err := os.Rename(tmp, dest); err != nil {
		return false, err
	}
	// the rename itself has to reach the disk too
	if d, err := os.Open(filepath.Dir(dest)); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return true, nil
}

// SaveBytes is Save for content in memory; an unchanged file costs no write.
func SaveBytes(dest string, mode os.FileMode, data []byte) error {
	if old, err := os.ReadFile(dest); err == nil && bytes.Equal(old, data) {
		return nil
	}
	_, err := Save(dest, mode, bytes.NewReader(data), 0)
	return err
}

func sameContent(path string, size int64, sum []byte) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Size() != size {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false
	}
	return bytes.Equal(h.Sum(nil), sum)
}
