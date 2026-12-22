package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestWriteFileAtomicSyncsBeforeRename(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")
	if err := os.WriteFile(target, []byte(`{"v":1}`), 0600); err != nil {
		t.Fatal(err)
	}

	origSync := syncFile
	t.Cleanup(func() { syncFile = origSync })

	synced := false
	syncFile = func(f *os.File) error {
		synced = true
		if f.Name() != target+".tmp" {
			t.Fatalf("expected temp file %q, got %q", target+".tmp", f.Name())
		}
		got, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `{"v":1}` {
			t.Fatalf("target changed before sync: %q", string(got))
		}
		return f.Sync()
	}

	if err := writeFileAtomic(target, []byte(`{"v":2}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !synced {
		t.Fatal("expected syncFile to be called before rename")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"v":2}` {
		t.Fatalf("unexpected target content: %q", string(got))
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file to be removed, stat err=%v", err)
	}
}

func TestWriteFileAtomicPreservesTargetOnSyncError(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")
	if err := os.WriteFile(target, []byte(`{"v":1}`), 0600); err != nil {
		t.Fatal(err)
	}

	origSync := syncFile
	t.Cleanup(func() { syncFile = origSync })
	syncErr := errors.New("sync failed")
	syncFile = func(*os.File) error { return syncErr }

	err := writeFileAtomic(target, []byte(`{"v":2}`), 0600)
	if !errors.Is(err, syncErr) {
		t.Fatalf("expected %v, got %v", syncErr, err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"v":1}` {
		t.Fatalf("target modified despite sync failure: %q", string(got))
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file cleanup on sync error, stat err=%v", err)
	}
}

func TestIsAllZero(t *testing.T) {
	if isAllZero(nil) || isAllZero([]byte{}) {
		t.Fatal("empty slice must not be reported as all-zero corruption")
	}
	if !isAllZero(make([]byte, 128)) {
		t.Fatal("expected NUL-filled slice to be detected")
	}
	b := make([]byte, 128)
	b[64] = '{'
	if isAllZero(b) {
		t.Fatal("non-zero slice reported as all-zero")
	}
}

func TestMonitorLoadAllZeroReportsCorruptionWithoutOverwrite(t *testing.T) {
	m := mon()
	m.file = filepath.Join(t.TempDir(), "history.json")
	corrupt := make([]byte, 1024)
	if err := os.WriteFile(m.file, corrupt, 0600); err != nil {
		t.Fatal(err)
	}
	err := m.load()
	if err == nil {
		t.Fatal("expected error for zero-filled history.json")
	}
	if !strings.Contains(err.Error(), "空字节") {
		t.Fatalf("expected all-zero diagnostic in error, got %q", err.Error())
	}
	after, readErr := os.ReadFile(m.file)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(after) != len(corrupt) || !isAllZero(after) {
		t.Fatal("expected original corrupted file to remain untouched")
	}
}

func TestPersistenceSaversCallSyncBeforeRename(t *testing.T) {
	dir := t.TempDir()
	origSync := syncFile
	t.Cleanup(func() { syncFile = origSync })

	var syncedFiles []string
	syncFile = func(f *os.File) error {
		syncedFiles = append(syncedFiles, filepath.Base(f.Name()))
		return f.Sync()
	}

	m := mon()
	m.file = filepath.Join(dir, "history.json")
	m.disk.Rows["k"] = &Row{App: "a", Down: 1}
	if err := m.save(); err != nil {
		t.Fatal(err)
	}

	st := loadStore(dir)
	if _, err := st.Update(func(s *Settings) { s.RetentionDays = 14 }); err != nil {
		t.Fatal(err)
	}

	u := newUploader(filepath.Join(dir, "upload-queue.json"), st)
	u.mu.Lock()
	err := u.saveLocked()
	u.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	var sendMu sync.Mutex
	q := newQuotaSync(dir, filepath.Join(dir, "config.json"), st, &sendMu)
	if err := q.save(); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"history.json.tmp",
		"settings.json.tmp",
		"upload-queue.json.tmp",
		"upload-queue.json.tmp",
		"quota-queue.json.tmp",
	}
	if !reflect.DeepEqual(syncedFiles, want) {
		t.Fatalf("syncedFiles=%v want=%v", syncedFiles, want)
	}
	for _, name := range []string{"history.json.tmp", "settings.json.tmp", "upload-queue.json.tmp", "quota-queue.json.tmp"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("leftover temp file %s: err=%v", name, err)
		}
	}
}

type fakeStartupRunner struct {
	ready []func()
	order *[]string
}

func (f *fakeStartupRunner) WhenReady(fn func()) {
	f.ready = append(f.ready, fn)
}

func (f *fakeStartupRunner) Run() error {
	*f.order = append(*f.order, "run")
	for _, fn := range f.ready {
		fn()
	}
	return nil
}

func (f *fakeStartupRunner) Quit() {
	*f.order = append(*f.order, "quit")
}

func TestRunStartupErrorDefersDialogUntilReady(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "startup-error.log")
	var order []string
	runner := &fakeStartupRunner{order: &order}
	var gotTitle, gotDetail string

	err := runStartupError(runner, logPath, "历史记录读取失败", "detail", func(title, detail string) {
		order = append(order, "dialog")
		gotTitle, gotDetail = title, detail
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"run", "dialog", "quit"}
	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order=%v want=%v", order, want)
	}
	if gotTitle != "历史记录读取失败" || gotDetail != "detail" {
		t.Fatalf("unexpected dialog args: %q %q", gotTitle, gotDetail)
	}
	logged, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logged), "历史记录读取失败") || !strings.Contains(string(logged), "detail") {
		t.Fatalf("unexpected startup log: %q", string(logged))
	}
}
