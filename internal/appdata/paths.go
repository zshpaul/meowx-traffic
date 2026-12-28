package appdata

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const Name = "MeowX Traffic"

type Paths struct {
	DataDir    string
	InstallDir string
	Portable   bool
}

// Resolve selects an existing data directory beside the executable, or the
// per-user directory used by existing installations.
func Resolve() (Paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return Paths{}, err
	}
	return resolve(exe, os.Getenv("LOCALAPPDATA"))
}

func resolve(exe, local string) (Paths, error) {
	p := Paths{InstallDir: filepath.Dir(exe)}
	dir := filepath.Join(p.InstallDir, "data")
	info, err := os.Stat(dir)
	switch {
	case err == nil:
		if !info.IsDir() {
			return Paths{}, fmt.Errorf("portable data path is not a directory: %s", dir)
		}
		p.DataDir, p.Portable = dir, true
	case errors.Is(err, os.ErrNotExist):
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
			return Paths{}, fmt.Errorf("cannot resolve portable data directory: %s", dir)
		}
		if !filepath.IsAbs(local) {
			return Paths{}, errors.New("LOCALAPPDATA must be an absolute path")
		}
		p.DataDir = filepath.Join(local, Name)
	default:
		return Paths{}, err
	}
	return p, nil
}
