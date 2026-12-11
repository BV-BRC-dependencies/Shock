package util

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func writeFile(t *testing.T, path string, content string) {
	if err := ioutil.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	b, err := ioutil.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(b)
}

func deviceOf(t *testing.T, path string) uint64 {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	return uint64(st.Dev)
}

func TestMoveFileSameFilesystem(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	dst := filepath.Join(dir, "dst")
	writeFile(t, src, "payload")

	if err := MoveFile(src, dst); err != nil {
		t.Fatalf("MoveFile: %v", err)
	}
	if got := readFile(t, dst); got != "payload" {
		t.Errorf("destination content = %q, want %q", got, "payload")
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source still present after move (err = %v)", err)
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Errorf("a .part file was left behind by a same-filesystem move")
	}
}

// The reason this helper exists: os.Rename returns EXDEV across a filesystem
// boundary, which is what a temp directory on local disk and a data directory
// on NFS produce on every single upload.
func TestMoveFileAcrossFilesystems(t *testing.T) {
	otherFS := "/dev/shm"
	if _, err := os.Stat(otherFS); err != nil {
		t.Skipf("no second filesystem available at %s", otherFS)
	}
	dstDir := t.TempDir()
	if deviceOf(t, otherFS) == deviceOf(t, dstDir) {
		t.Skipf("%s and %s are on the same device; nothing to test", otherFS, dstDir)
	}

	srcDir, err := ioutil.TempDir(otherFS, "shock-movefile-")
	if err != nil {
		t.Skipf("cannot create a directory on %s: %v", otherFS, err)
	}
	defer os.RemoveAll(srcDir)

	src := filepath.Join(srcDir, "src")
	dst := filepath.Join(dstDir, "dst")
	writeFile(t, src, "payload across devices")

	// Confirm the premise: a plain rename really does fail here.
	if err := os.Rename(src, dst); err == nil {
		t.Fatal("os.Rename unexpectedly succeeded across devices; test premise is wrong")
	}

	if err := MoveFile(src, dst); err != nil {
		t.Fatalf("MoveFile across filesystems: %v", err)
	}
	if got := readFile(t, dst); got != "payload across devices" {
		t.Errorf("destination content = %q", got)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source still present after cross-device move (err = %v)", err)
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Errorf("the staging .part file was not cleaned up")
	}
}

// A failed move must report the failure and leave the source alone, so the
// caller can abort rather than record metadata for a file that is not there.
func TestMoveFileReportsFailure(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	writeFile(t, src, "payload")
	dst := filepath.Join(dir, "no-such-directory", "dst")

	if err := MoveFile(src, dst); err == nil {
		t.Fatal("MoveFile into a nonexistent directory returned no error")
	}
	if got := readFile(t, src); got != "payload" {
		t.Errorf("source was damaged by the failed move: %q", got)
	}
	if _, err := os.Stat(dst + ".part"); !os.IsNotExist(err) {
		t.Errorf("a .part file was left behind by a failed move")
	}
}

func TestMoveFileMissingSource(t *testing.T) {
	dir := t.TempDir()
	if err := MoveFile(filepath.Join(dir, "absent"), filepath.Join(dir, "dst")); err == nil {
		t.Fatal("MoveFile of a nonexistent source returned no error")
	}
}
