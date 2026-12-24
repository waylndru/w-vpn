package desktop

import "os"

// OpenLog opens a log to add to. One that has grown past max becomes
// path + ".1", in place of the one before.
func OpenLog(path string, max int64) (*os.File, error) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > max {
		_ = os.Rename(path, path+".1")
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}
