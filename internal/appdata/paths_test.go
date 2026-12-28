package appdata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolve(t *testing.T) {
	for _, binary := range []string{"MeowX Traffic.exe", "probe-guard.exe"} {
		t.Run(binary, func(t *testing.T) {
			install := t.TempDir()
			local := t.TempDir()
			exe := filepath.Join(install, binary)
			legacy := Paths{InstallDir: install, DataDir: filepath.Join(local, Name)}
			if got, err := resolve(exe, local); err != nil || got != legacy {
				t.Fatalf("legacy paths = %+v, %v", got, err)
			}
			if _, err := resolve(exe, ""); err == nil {
				t.Fatal("missing LOCALAPPDATA accepted without a portable directory")
			}
			data := filepath.Join(install, "data")
			if err := os.Mkdir(data, 0700); err != nil {
				t.Fatal(err)
			}
			portable := Paths{InstallDir: install, DataDir: data, Portable: true}
			for _, env := range []string{local, ""} {
				if got, err := resolve(exe, env); err != nil || got != portable {
					t.Fatalf("portable paths = %+v, %v", got, err)
				}
			}
		})
	}
}

func TestResolveRejectsFileAtPortablePath(t *testing.T) {
	install := t.TempDir()
	if err := os.WriteFile(filepath.Join(install, "data"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolve(filepath.Join(install, "MeowX Traffic.exe"), t.TempDir()); err == nil {
		t.Fatal("file at portable path silently fell back to user data")
	}
}
