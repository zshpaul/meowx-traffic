package main

import "os"

// syncFile flushes a temporary file to stable storage before atomic rename.
// Tests replace it to verify sync ordering and failure handling.
var syncFile = func(f *os.File) error {
	return f.Sync()
}

// writeFileAtomic writes data to path+".tmp", syncs it to disk, closes it, and
// atomically renames it over path. On any error, the temporary file is removed
// and path is left unchanged.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = syncFile(f); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// isAllZero reports whether a non-empty byte slice contains only NUL bytes,
// which can occur on NTFS after an unclean shutdown without fsync.
func isAllZero(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
