package domain

import "testing"

func TestRepositoryStruct(t *testing.T) {
	r := Repository{
		Name: "test-repo",
		Path: "/path/to/test-repo",
	}

	if r.Name != "test-repo" {
		t.Errorf("expected test-repo, got %s", r.Name)
	}
}

func TestFileStatus(t *testing.T) {
	tests := []struct {
		name         string
		fs           FileStatus
		wantStaged   bool
		wantMod      bool
		wantUntr     bool
		wantDel      bool
		wantAdded    int
		wantDeleted  int
	}{
		{"staged", FileStatus{Name: "f1", Staged: true}, true, false, false, false, 0, 0},
		{"modified", FileStatus{Name: "f2", Modified: true}, false, true, false, false, 0, 0},
		{"untracked", FileStatus{Name: "f3", Untracked: true}, false, false, true, false, 0, 0},
		{"deleted", FileStatus{Name: "f4", Deleted: true, Modified: true, DeletedLines: 5}, false, true, false, true, 0, 5},
		{"with stats", FileStatus{Name: "f5", AddedLines: 10, DeletedLines: 2}, false, false, false, false, 10, 2},
		{"all", FileStatus{Name: "f6", Staged: true, Modified: true}, true, true, false, false, 0, 0},
		{"empty", FileStatus{}, false, false, false, false, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.fs.Staged != tt.wantStaged {
				t.Errorf("Staged = %v, want %v", tt.fs.Staged, tt.wantStaged)
			}
			if tt.fs.Modified != tt.wantMod {
				t.Errorf("Modified = %v, want %v", tt.fs.Modified, tt.wantMod)
			}
			if tt.fs.Untracked != tt.wantUntr {
				t.Errorf("Untracked = %v, want %v", tt.fs.Untracked, tt.wantUntr)
			}
			if tt.fs.Deleted != tt.wantDel {
				t.Errorf("Deleted = %v, want %v", tt.fs.Deleted, tt.wantDel)
			}
			if tt.fs.AddedLines != tt.wantAdded {
				t.Errorf("AddedLines = %v, want %v", tt.fs.AddedLines, tt.wantAdded)
			}
			if tt.fs.DeletedLines != tt.wantDeleted {
				t.Errorf("DeletedLines = %v, want %v", tt.fs.DeletedLines, tt.wantDeleted)
			}
		})
	}
}

func TestBranchInfo(t *testing.T) {
	b := BranchInfo{Name: "main", IsLocal: true, IsRemote: true, IsCurrent: true}
	if b.Name != "main" || !b.IsLocal || !b.IsRemote || !b.IsCurrent {
		t.Errorf("unexpected BranchInfo: %+v", b)
	}
}

func TestRepositoryDefaults(t *testing.T) {
	r := Repository{}
	if r.Name != "" || r.Path != "" {
		t.Error("empty Repository should have zero values")
	}
}
