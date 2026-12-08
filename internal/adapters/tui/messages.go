package tui

import (
	"time"

	"github.com/joaooliveiratech/monogit/internal/domain"
)

type errMsg struct{ Err error }

func (e errMsg) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return ""
}

type repoScannedMsg struct{ repos []domain.Repository }
type startupReposMsg struct{ repos []domain.Repository }

type repoStatusMsg struct {
	index        int
	branch       string
	ahead        int
	behind       int
	dirty        bool
	modified     int
	untracked    int
	detached     bool
	hasUpstream  bool
	hasConflicts bool
	refresh      bool
	err          error
}

type repoDetailMsg struct {
	index          int
	path           string
	branch         string
	ahead          int
	behind         int
	dirty          bool
	detached       bool
	hasUpstream    bool
	hasConflicts   bool
	isStale        bool
	hasUnpushedTag bool
	modified       int
	untracked      int
	lastCommit     string
	log            string
	graph          bool
	err            error
}

type fetchDoneMsg struct {
	index  int
	output string
	err    error
}

type fetchAllResult struct {
	Index  int
	Name   string
	Output string
	Err    error
}

type fetchAllDoneMsg struct {
	results []fetchAllResult
	err     error
}

type pullDoneMsg struct {
	index  int
	output string
	err    error
}

type PullResult struct {
	Index  int
	Name   string
	Output string
	Err    error
}

type pullAllDoneMsg struct {
	results []PullResult
}

type pushDoneMsg struct {
	index  int
	output string
	err    error
}

type PushResult struct {
	Index  int
	Name   string
	Output string
	Err    error
}

type pushAllDoneMsg struct {
	results []PushResult
}

type commitDoneMsg struct {
	index    int
	repoPath string
	output   string
	err      error
}

type gitFilesMsg struct {
	repoPath string
	files    []domain.FileStatus
}

type gitDiffMsg struct {
	repoPath string
	fileName string
	diff     string
	err      error
}

type gitBranchesMsg struct {
	repoPath string
	branches []domain.BranchInfo
}

type stashDoneMsg struct {
	index    int
	repoPath string
	output   string
	err      error
}

type gitStashesMsg struct {
	repoPath string
	stashes  []domain.StashInfo
}

type stashApplyDoneMsg struct {
	index    int
	repoPath string
	output   string
	err      error
}

type stashDropDoneMsg struct {
	index    int
	repoPath string
	output   string
	err      error
}

type stashPopIndexDoneMsg struct {
	index    int
	repoPath string
	output   string
	err      error
}

type stashFilesMsg struct {
	repoPath string
	files    []string
}

type tickMsg time.Time

type refreshMsg struct{}

type nextStepMsg struct{}

type spinnerTickMsg struct{}
type splashTickMsg struct{}

type deleteBranchDoneMsg struct {
	index  int
	output string
	err    error
}

type deleteRemoteBranchDoneMsg struct {
	index  int
	output string
	err    error
}

type clearStatusMsg struct {
	id int
}

type checkoutBranchDoneMsg struct {
	index    int
	repoPath string
	branch   string
	err      error
}

type openBrowserMsg struct {
	url string
	err error
}

type openEditorMsg struct {
	editor string
	err    error
}

type openWorktreeTerminalMsg struct {
	path string
	err  error
}

type editorsDetectedMsg struct {
	editors []string
}
type tagDoneMsg struct {
	index  int
	output string
	err    error
}

type mergeDoneMsg struct {
	index  int
	branch string
	output string
	err    error
}

type conflictFilesMsg struct {
	repoPath string
	files    []domain.ConflictFile
}

type compactDiffMsg struct {
	repoPath string
	changes  []domain.CompactChange
}

type mergetoolDoneMsg struct {
	index  int
	path   string
	file   string
	output string
	err    error
}

type BulkCheckoutResult struct {
	Index  int
	Name   string
	Branch string
	Err    error
}

type checkoutAllDoneMsg struct {
	results []BulkCheckoutResult
}

type BulkStashResult struct {
	Index  int
	Name   string
	Output string
	Err    error
}

type stashAllDoneMsg struct {
	results []BulkStashResult
}

type configSavedMsg struct {
	err error
}

type cherryPickDoneMsg struct {
	index  int
	hash   string
	output string
	err    error
}

type revertDoneMsg struct {
	index  int
	hash   string
	output string
	err    error
}

type repoUnpushedTagMsg struct {
	index          int
	hasUnpushedTag bool
	err            error
}

type exportLogMsg struct {
	path string
	err  error
}

type rebaseCommitsMsg struct {
	repoPath string
	items    []domain.RebaseItem
	err      error
}

type rebaseDoneMsg struct {
	index  int
	output string
	err    error
}

type worktreePathResolvedMsg struct {
	repoPath string
	branch   string
	path     string
}

type clipboardCopiedMsg struct {
	err error
}

type clipboardPastedMsg struct {
	text string
	err  error
}

type lastCommitMsgLoadedMsg struct {
	repoPath string
	message  string
	err      error
}

type commitShowMsg struct {
	repoPath string
	hash     string
	content  string
	err      error
}
