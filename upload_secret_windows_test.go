package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteLocalAccessReplacesPreviousRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local-access.dpapi")
	for _, url := range []string{"http://127.0.0.1:1234/old/", "http://127.0.0.1:5678/new/"} {
		if err := writeLocalAccess(path, url); err != nil {
			t.Fatal(err)
		}
		encrypted, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(encrypted) == url {
			t.Fatal("local access file contained a plaintext URL")
		}
		if got, err := decryptToken(string(encrypted)); err != nil || got != url {
			t.Fatal("local access file did not contain the current listener URL")
		}
	}
}
