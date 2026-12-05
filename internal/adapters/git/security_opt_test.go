package git

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

func TestIsNetworkCommandWithConfigFlags(t *testing.T) {
	if !isNetworkCommand([]string{"-c", "fetch.parallel=0", "fetch", "--all", "--prune"}) {
		t.Fatal("expected fetch with leading -c flag to be recognized as network command")
	}
	if isNetworkCommand([]string{"-c", "core.quotepath=false", "status", "--porcelain"}) {
		t.Fatal("expected status with leading -c flag not to be recognized as network command")
	}
}

func TestGetDiffRejectsUntrackedBinaryAndLargeFiles(t *testing.T) {
	dir := t.TempDir()
	a := NewGitCLIAdapter()

	binPath := filepath.Join(dir, "blob.bin")
	if err := os.WriteFile(binPath, []byte{0x89, 'P', 'N', 'G', 0x00, 0x01}, 0600); err != nil {
		t.Fatal(err)
	}
	out, err := a.GetDiff(dir, domain.FileStatus{Name: "blob.bin", Untracked: true})
	if err != nil {
		t.Fatalf("unexpected error for binary untracked file: %v", err)
	}
	if !strings.Contains(out, "Binary file") {
		t.Fatalf("expected binary file notice, got %q", out)
	}

	largePath := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(largePath, bytes.Repeat([]byte("a"), maxUntrackedDiffSize+1024), 0600); err != nil {
		t.Fatal(err)
	}
	out, err = a.GetDiff(dir, domain.FileStatus{Name: "big.txt", Untracked: true})
	if err != nil {
		t.Fatalf("unexpected error for large untracked file: %v", err)
	}
	if !strings.Contains(out, "too large") {
		t.Fatalf("expected large file notice, got %q", out)
	}
}

func TestValidateStashIndexRejectsNegative(t *testing.T) {
	a := NewGitCLIAdapter()
	dir := t.TempDir()
	if _, err := a.ApplyStash(dir, -1); err == nil {
		t.Fatal("expected negative stash index to fail")
	}
	if _, err := a.DropStash(dir, -2); err == nil {
		t.Fatal("expected negative stash index to fail")
	}
}
