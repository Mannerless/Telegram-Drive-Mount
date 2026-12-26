//go:build linux

package trash

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestXdgTrashCrossDeviceFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	srcDir := t.TempDir()
	src := filepath.Join(srcDir, "crossdev.txt")
	wantContent := "cross-device payload"
	if err := os.WriteFile(src, []byte(wantContent), 0o640); err != nil {
		t.Fatalf("write source: %v", err)
	}

	origRename := renameFile
	renameFile = func(oldpath, newpath string) error {
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
	}
	t.Cleanup(func() { renameFile = origRename })

	if err := xdgTrash(src); err != nil {
		t.Fatalf("xdgTrash EXDEV fallback failed: %v", err)
	}

	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("expected source file to be removed, got err=%v", err)
	}

	trashed := filepath.Join(home, ".local", "share", "Trash", "files", "crossdev.txt")
	got, err := os.ReadFile(trashed)
	if err != nil {
		t.Fatalf("read trashed file: %v", err)
	}
	if string(got) != wantContent {
		t.Fatalf("trashed content = %q, want %q", string(got), wantContent)
	}
	st, err := os.Stat(trashed)
	if err != nil {
		t.Fatalf("stat trashed file: %v", err)
	}
	if st.Mode().Perm() != 0o640 {
		t.Fatalf("trashed mode = %o, want 640", st.Mode().Perm())
	}

	infoPath := filepath.Join(home, ".local", "share", "Trash", "info", "crossdev.txt.trashinfo")
	infoBytes, err := os.ReadFile(infoPath)
	if err != nil {
		t.Fatalf("read trashinfo: %v", err)
	}
	if !strings.Contains(string(infoBytes), "Path="+src) {
		t.Fatalf("trashinfo missing original path: %s", string(infoBytes))
	}
}

func TestMoveFileCrossDeviceCopyFailureKeepsSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(src, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	origRename := renameFile
	renameFile = func(oldpath, newpath string) error {
		return &os.LinkError{Op: "rename", Old: oldpath, New: newpath, Err: syscall.EXDEV}
	}
	t.Cleanup(func() { renameFile = origRename })

	badDst := filepath.Join(dir, "missing-subdir", "keep.txt")
	if err := moveFile(src, badDst); err == nil {
		t.Fatalf("expected error when destination directory does not exist")
	}
	got, err := os.ReadFile(src)
	if err != nil || string(got) != "keep me" {
		t.Fatalf("source should remain intact on copy failure: got=%q err=%v", string(got), err)
	}
}
