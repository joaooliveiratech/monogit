package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

func TestValidateRebaseItem(t *testing.T) {
	tests := []struct {
		name  string
		item  domain.RebaseItem
		valid bool
	}{
		{"pick", domain.RebaseItem{Hash: "abc1234", Action: "pick", Message: "feat: x"}, true},
		{"empty action defaults to pick", domain.RebaseItem{Hash: "abc1234", Message: "feat: x"}, true},
		{"bad hash", domain.RebaseItem{Hash: "zzz", Action: "pick"}, false},
		{"unknown action", domain.RebaseItem{Hash: "abc1234", Action: "exec"}, false},
		{"newline injects a todo line", domain.RebaseItem{
			Hash:    "abc1234",
			Action:  "pick",
			Message: "x\nexec touch /tmp/pwned",
		}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRebaseItem(tt.item)
			if tt.valid && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if !tt.valid && err == nil {
				t.Error("expected the item to be rejected")
			}
		})
	}
}

func TestSequenceEditorCommandQuotesPaths(t *testing.T) {
	got := sequenceEditorCommand("/tmp/dir with space/todo'; touch pwned; '.txt")

	if strings.Contains(got, "; touch pwned") && !strings.Contains(got, `'"'"'`) {
		t.Errorf("path was not quoted: %s", got)
	}
	if !strings.HasSuffix(got, "'") {
		t.Errorf("quoted path is not terminated: %s", got)
	}
}

func TestGetStatusFilesKeepsRenamedTarget(t *testing.T) {
	// git status --porcelain -z emits "R  <new>\0<old>\0" for renames.
	raw := "R  b.txt\x00a.txt\x00 M c.txt\x00"

	files := parseStatusFiles(raw)

	if len(files) != 2 {
		t.Fatalf("got %d files, want 2: %+v", len(files), files)
	}
	if files[0].Name != "b.txt" {
		t.Errorf("rename resolved to %q, want the new path %q", files[0].Name, "b.txt")
	}
	if files[1].Name != "c.txt" {
		t.Errorf("second entry = %q, want %q", files[1].Name, "c.txt")
	}
}

func TestParseRepositorySnapshotStatusConsumesRenameOrigPath(t *testing.T) {
	// In porcelain=v2 -z, '2 ' rename records are followed by an extra NUL-terminated <origPath>.
	raw := strings.Join([]string{
		"# branch.head main",
		"2 R. N... 100644 100644 100644 aaa bbb R100 new.go",
		"? fake-untracked-orig.go",
		"1 .M N... 100644 100644 100644 aaa bbb real.go",
		"",
	}, "\x00")

	snap, err := parseRepositorySnapshotStatus(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if snap.Branch != "main" {
		t.Errorf("branch = %q, want main", snap.Branch)
	}
	if snap.UntrackedCount != 0 {
		t.Errorf("untrackedCount = %d, want 0 (origPath was misparsed)", snap.UntrackedCount)
	}
	if snap.ModifiedCount != 2 {
		t.Errorf("modifiedCount = %d, want 2", snap.ModifiedCount)
	}
}

func TestStashFilesAndDiffIncludeUntrackedAndPopRestores(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	dir := t.TempDir()

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	run("init")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test User")

	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("line1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "tracked.txt")
	run("commit", "-m", "initial")

	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("line1\nline2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("hello untracked\n"), 0600); err != nil {
		t.Fatal(err)
	}

	adapter := NewGitCLIAdapter()
	if _, err := adapter.Stash(dir, "MonoGit Stash"); err != nil {
		t.Fatalf("Stash failed: %v", err)
	}

	stashes, err := adapter.GetStashes(dir)
	if err != nil || len(stashes) != 1 {
		t.Fatalf("GetStashes = (%+v, %v), want 1 stash", stashes, err)
	}

	files, err := adapter.GetStashFiles(dir, 0)
	if err != nil {
		t.Fatalf("GetStashFiles failed: %v", err)
	}
	if !slices.Contains(files, "tracked.txt") || !slices.Contains(files, "untracked.txt") {
		t.Fatalf("GetStashFiles = %v, want both tracked.txt and untracked.txt", files)
	}

	trackedDiff, err := adapter.GetStashFileDiff(dir, 0, "tracked.txt")
	if err != nil || !strings.Contains(trackedDiff, "+line2") {
		t.Fatalf("GetStashFileDiff(tracked.txt) = (%q, %v), want diff containing +line2", trackedDiff, err)
	}

	untrackedDiff, err := adapter.GetStashFileDiff(dir, 0, "untracked.txt")
	if err != nil || !strings.Contains(untrackedDiff, "+hello untracked") {
		t.Fatalf("GetStashFileDiff(untracked.txt) = (%q, %v), want diff containing +hello untracked", untrackedDiff, err)
	}

	if _, err := adapter.PopStash(dir, 0); err != nil {
		t.Fatalf("PopStash failed: %v", err)
	}

	gotTracked, err := os.ReadFile(filepath.Join(dir, "tracked.txt"))
	if err != nil || string(gotTracked) != "line1\nline2\n" {
		t.Fatalf("tracked.txt after pop = (%q, %v), want line1\\nline2\\n", string(gotTracked), err)
	}
	gotUntracked, err := os.ReadFile(filepath.Join(dir, "untracked.txt"))
	if err != nil || string(gotUntracked) != "hello untracked\n" {
		t.Fatalf("untracked.txt after pop = (%q, %v), want hello untracked\\n", string(gotUntracked), err)
	}
}
