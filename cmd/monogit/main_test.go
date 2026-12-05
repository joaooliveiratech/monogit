package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallRebaseTodoRejectsSymlinks(t *testing.T) {
	dir := t.TempDir()
	realSrc := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(realSrc, []byte("pick abc1234 msg\n"), 0600); err != nil {
		t.Fatal(err)
	}
	linkSrc := filepath.Join(dir, "link.txt")
	if err := os.Symlink(realSrc, linkSrc); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "todo.txt")

	if err := installRebaseTodo(linkSrc, []string{dst}); err == nil {
		t.Fatal("expected symlink source to be rejected")
	}

	if err := installRebaseTodo(realSrc, []string{dst}); err != nil {
		t.Fatalf("expected regular source to succeed, got %v", err)
	}

	linkDst := filepath.Join(dir, "link-dst.txt")
	if err := os.Symlink(dst, linkDst); err != nil {
		t.Fatal(err)
	}
	if err := installRebaseTodo(realSrc, []string{linkDst}); err == nil {
		t.Fatal("expected symlink destination to be rejected")
	}
}
