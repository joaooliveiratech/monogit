package tui

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/domain"
	"github.com/joaooliveiratech/monogit/internal/pkg/config"
	"github.com/joaooliveiratech/monogit/internal/pkg/editor"
	"github.com/joaooliveiratech/monogit/internal/pkg/logging"
	"github.com/joaooliveiratech/monogit/internal/pkg/scanner"
)

func cloneRepoTags(src map[string][]string) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string][]string, len(src))
	for k, v := range src {
		dst[k] = append([]string(nil), v...)
	}
	return dst
}

func (m Model) scanReposCmd(rootPath string) tea.Cmd {
	repoTags := cloneRepoTags(m.cfg.RepoTags)
	scanExcludes := append([]string(nil), m.cfg.ScanExcludes...)
	return func() tea.Msg {
		repos, err := scanner.ScanForRepos(rootPath, repoTags, scanExcludes)
		if err != nil {
			return errMsg{Err: err}
		}
		return repoScannedMsg{repos: repos}
	}
}

func (m Model) loadStartupReposCmd(rootPath string) tea.Cmd {
	repoTags := cloneRepoTags(m.cfg.RepoTags)
	return func() tea.Msg {
		repos, err := config.LoadStartupRepos(rootPath, repoTags)
		if err != nil || len(repos) == 0 {
			return nil
		}
		return startupReposMsg{repos: repos}
	}
}

func (m Model) saveStartupReposCmd(rootPath string, repos []domain.Repository) tea.Cmd {
	return func() tea.Msg {
		_ = config.SaveStartupRepos(rootPath, repos)
		return nil
	}
}

func (m Model) refreshStatusCmd(index int, path string) tea.Cmd {
	return func() tea.Msg {
		repo, err := m.gitUC.GetRepositoryStatus(path)
		if err != nil {
			return repoStatusMsg{index: index, err: err}
		}

		return repoStatusMsg{
			index:       index,
			branch:      repo.Branch,
			ahead:       repo.Ahead,
			behind:      repo.Behind,
			dirty:       repo.IsDirty,
			modified:    repo.ModifiedCount,
			untracked:   repo.UntrackedCount,
			detached:    repo.IsDetached,
			hasUpstream: repo.HasUpstream,
		}
	}
}

func (m *Model) refreshCachedRepoDetailCmd(index int, path string) tea.Cmd {
	if entry, ok := m.detailCache[path]; ok && time.Since(entry.updatedAt) < detailCacheTTL {
		return nil
	}

	cmds := []tea.Cmd{
		m.refreshLogSnapshotCmd(index, path, m.viewGraph),
	}

	// The unpushed-tag probe hits the network, so only run it for the
	// repository the user is actually looking at, never for prefetched
	// neighbours.
	if selected := m.selectedRepo(); selected != nil && selected.Path == path {
		now := time.Now()
		if entry, ok := m.unpushedTagCache[path]; !ok || now.Sub(entry.lastChecked) > unpushedTagTTL {
			cmds = append(cmds, m.checkUnpushedTagCmd(index, path))
		}
	}

	return tea.Batch(cmds...)
}

func (m Model) refreshLogSnapshotCmd(index int, path string, viewGraph bool) tea.Cmd {
	return func() tea.Msg {
		snapshot, err := m.gitUC.GetRepositorySnapshot(path, viewGraph, 20)
		if err != nil {
			return repoDetailMsg{
				index: index,
				path:  path,
				err:   err,
				graph: viewGraph,
			}
		}
		return repoDetailMsg{
			index:          index,
			path:           path,
			branch:         snapshot.Branch,
			ahead:          snapshot.Ahead,
			behind:         snapshot.Behind,
			dirty:          snapshot.IsDirty,
			detached:       snapshot.IsDetached,
			hasUpstream:    snapshot.HasUpstream,
			hasConflicts:   snapshot.HasConflicts,
			isStale:        snapshot.IsStale,
			hasUnpushedTag: snapshot.HasUnpushedTag,
			modified:       snapshot.ModifiedCount,
			untracked:      snapshot.UntrackedCount,
			lastCommit:     snapshot.LastCommit,
			log:            snapshot.Log,
			graph:          viewGraph,
		}
	}
}

func (m Model) checkUnpushedTagCmd(index int, path string) tea.Cmd {
	return func() tea.Msg {
		hasUnpushed, err := m.gitUC.HasUnpushedHeadTag(path)
		return repoUnpushedTagMsg{
			index:          index,
			hasUnpushedTag: hasUnpushed,
			err:            err,
		}
	}
}

func (m Model) fetchRepoCmd(index int, path string) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.Fetch(path)
		return fetchDoneMsg{index: index, output: "Fetched remote updates", err: err}
	}
}

// runBulkRepoOp executes a repository operation across repos using a bounded
// worker pool, preserving original index order and respecting context cancellation.
func runBulkRepoOp[T any](
	ctx context.Context,
	repos []domain.Repository,
	concurrency int,
	skipFn func(idx int, r domain.Repository) (T, bool),
	workFn func(idx int, r domain.Repository) T,
	canceledFn func(idx int, r domain.Repository, err error) T,
) []T {
	return runBulkRepoOpWithProgress(ctx, repos, concurrency, nil, skipFn, workFn, canceledFn)
}

func runBulkRepoOpWithProgress[T any](
	ctx context.Context,
	repos []domain.Repository,
	concurrency int,
	progress *atomic.Int64,
	skipFn func(idx int, r domain.Repository) (T, bool),
	workFn func(idx int, r domain.Repository) T,
	canceledFn func(idx int, r domain.Repository, err error) T,
) []T {
	results := make([]T, len(repos))
	if len(repos) == 0 {
		return results
	}
	if concurrency < 1 {
		concurrency = 5
	}

	type job struct {
		idx  int
		repo domain.Repository
	}

	var jobs []job
	for i, r := range repos {
		if skipFn != nil {
			if res, skipped := skipFn(i, r); skipped {
				results[i] = res
				if progress != nil {
					progress.Add(1)
				}
				continue
			}
		}
		jobs = append(jobs, job{idx: i, repo: r})
	}
	if len(jobs) == 0 {
		return results
	}

	workers := min(concurrency, len(jobs))
	jobCh := make(chan job, len(jobs))
	for _, j := range jobs {
		jobCh <- j
	}
	close(jobCh)

	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobCh {
				if ctx != nil && ctx.Err() != nil {
					if canceledFn != nil {
						results[j.idx] = canceledFn(j.idx, j.repo, ctx.Err())
					}
					if progress != nil {
						progress.Add(1)
					}
					continue
				}
				results[j.idx] = workFn(j.idx, j.repo)
				if progress != nil {
					progress.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	return results
}

func (m Model) fetchAllCmd() tea.Cmd {
	repos := append([]domain.Repository(nil), m.repos...)
	conc := m.concurrency * 2
	if conc < 1 {
		conc = 10
	}
	ctx := m.cancelCtx
	progress := m.bulkProgress
	return func() tea.Msg {
		results := runBulkRepoOpWithProgress(
			ctx,
			repos,
			conc,
			progress,
			nil,
			func(idx int, r domain.Repository) fetchAllResult {
				err := m.gitUC.Fetch(r.Path)
				return fetchAllResult{
					Index:  idx,
					Name:   r.Name,
					Output: "Fetched remote updates",
					Err:    err,
				}
			},
			func(idx int, r domain.Repository, err error) fetchAllResult {
				return fetchAllResult{Index: idx, Name: r.Name, Err: err}
			},
		)
		var firstErr error
		for _, res := range results {
			if res.Err != nil {
				firstErr = res.Err
				break
			}
		}
		return fetchAllDoneMsg{results: results, err: firstErr}
	}
}

func (m Model) pullRepoCmd(index int, path string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.Pull(path)
		return pullDoneMsg{index: index, output: output, err: err}
	}
}

func (m Model) pullAllCmd(repos []domain.Repository) tea.Cmd {
	repoCopy := append([]domain.Repository(nil), repos...)
	conc := m.concurrency
	ctx := m.cancelCtx
	progress := m.bulkProgress
	return func() tea.Msg {
		results := runBulkRepoOpWithProgress(
			ctx,
			repoCopy,
			conc,
			progress,
			func(idx int, r domain.Repository) (PullResult, bool) {
				if r.IsDirty {
					return PullResult{
						Index:  idx,
						Name:   r.Name,
						Output: "Skipped: repository has local changes (dirty)",
					}, true
				}
				return PullResult{}, false
			},
			func(idx int, r domain.Repository) PullResult {
				output, err := m.gitUC.Pull(r.Path)
				return PullResult{Index: idx, Name: r.Name, Output: output, Err: err}
			},
			func(idx int, r domain.Repository, err error) PullResult {
				return PullResult{Index: idx, Name: r.Name, Err: err}
			},
		)
		return pullAllDoneMsg{results: results}
	}
}

func (m Model) pushAllCmd(repos []domain.Repository) tea.Cmd {
	repoCopy := append([]domain.Repository(nil), repos...)
	conc := m.concurrency
	ctx := m.cancelCtx
	progress := m.bulkProgress
	return func() tea.Msg {
		results := runBulkRepoOpWithProgress(
			ctx,
			repoCopy,
			conc,
			progress,
			func(idx int, r domain.Repository) (PushResult, bool) {
				if r.Ahead <= 0 {
					return PushResult{
						Index:  idx,
						Name:   r.Name,
						Output: "Skipped: no commits ahead of upstream",
					}, true
				}
				return PushResult{}, false
			},
			func(idx int, r domain.Repository) PushResult {
				output, err := m.gitUC.Push(r.Path)
				return PushResult{Index: idx, Name: r.Name, Output: output, Err: err}
			},
			func(idx int, r domain.Repository, err error) PushResult {
				return PushResult{Index: idx, Name: r.Name, Err: err}
			},
		)
		return pushAllDoneMsg{results: results}
	}
}

func (m Model) checkoutAllCmd(branch string) tea.Cmd {
	include := m.filteredPathSet()
	repos := append([]domain.Repository(nil), m.repos...)
	conc := m.concurrency
	ctx := m.cancelCtx
	return func() tea.Msg {
		results := runBulkRepoOp(
			ctx,
			repos,
			conc,
			func(idx int, r domain.Repository) (BulkCheckoutResult, bool) {
				if !include[r.Path] {
					return BulkCheckoutResult{
						Index:  idx,
						Name:   r.Name,
						Branch: branch,
						Err:    fmt.Errorf("skipped: not in current filter"),
					}, true
				}
				return BulkCheckoutResult{}, false
			},
			func(idx int, r domain.Repository) BulkCheckoutResult {
				err := m.gitUC.CheckoutBranch(r.Path, branch)
				return BulkCheckoutResult{Index: idx, Name: r.Name, Branch: branch, Err: err}
			},
			func(idx int, r domain.Repository, err error) BulkCheckoutResult {
				return BulkCheckoutResult{Index: idx, Name: r.Name, Branch: branch, Err: err}
			},
		)
		return checkoutAllDoneMsg{results: results}
	}
}

func (m Model) stashAllCmd() tea.Cmd {
	include := m.filteredPathSet()
	repos := append([]domain.Repository(nil), m.repos...)
	conc := m.concurrency
	ctx := m.cancelCtx
	return func() tea.Msg {
		results := runBulkRepoOp(
			ctx,
			repos,
			conc,
			func(idx int, r domain.Repository) (BulkStashResult, bool) {
				if !include[r.Path] {
					return BulkStashResult{
						Index:  idx,
						Name:   r.Name,
						Output: "Skipped: not in current filter",
					}, true
				}
				if !r.IsDirty {
					return BulkStashResult{
						Index:  idx,
						Name:   r.Name,
						Output: "Skipped: repository is clean (no local changes)",
					}, true
				}
				return BulkStashResult{}, false
			},
			func(idx int, r domain.Repository) BulkStashResult {
				output, err := m.gitUC.Stash(r.Path, "MonoGit Stash")
				return BulkStashResult{Index: idx, Name: r.Name, Output: output, Err: err}
			},
			func(idx int, r domain.Repository, err error) BulkStashResult {
				return BulkStashResult{Index: idx, Name: r.Name, Err: err}
			},
		)
		return stashAllDoneMsg{results: results}
	}
}

func (m Model) commitAllCmd(index int, path string, message string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.CommitAll(path, message)
		return commitDoneMsg{index: index, repoPath: path, output: output, err: err}
	}
}

func (m Model) commitSelectedCmd(index int, path string, files []string, message string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.CommitSelected(path, files, message)
		return commitDoneMsg{index: index, repoPath: path, output: output, err: err}
	}
}

func (m Model) commitAmendCmd(index int, path string, message string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.CommitAmend(path, message)
		return commitDoneMsg{index: index, repoPath: path, output: output, err: err}
	}
}

func (m Model) fetchLastCommitMessageCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		msg, err := m.gitUC.GetLastCommitMessage(repoPath)
		return lastCommitMsgLoadedMsg{repoPath: repoPath, message: msg, err: err}
	}
}

func (m Model) fetchCommitShowCmd(repoPath string, hash string) tea.Cmd {
	return func() tea.Msg {
		content, err := m.gitUC.GetCommitShow(repoPath, hash)
		return commitShowMsg{repoPath: repoPath, hash: hash, content: content, err: err}
	}
}

func tickCmd(interval time.Duration) tea.Cmd {
	if interval <= 0 {
		return nil
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func spinnerTickCmd() tea.Cmd {
	return spinnerTickCmdFor(true)
}

func spinnerTickCmdFor(busy bool) tea.Cmd {
	interval := idleTickInterval
	if busy {
		interval = spinnerTickInterval
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return spinnerTickMsg{}
	})
}

func splashTickCmd() tea.Cmd {
	return tea.Tick(splashTickInterval, func(t time.Time) tea.Msg {
		return splashTickMsg{}
	})
}

func (m Model) refreshAllStatusCmd(repos []domain.Repository) tea.Cmd {
	cmds := make([]tea.Cmd, len(repos))
	for i, r := range repos {
		cmds[i] = m.refreshStatusCmd(i, r.Path)
	}
	return tea.Batch(cmds...)
}

func (m Model) fetchFilesCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		files, err := m.gitUC.GetFiles(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return gitFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) fetchBranchesCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		branches, err := m.gitUC.GetBranches(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return gitBranchesMsg{repoPath: repoPath, branches: branches}
	}
}

func (m Model) stashCmd(index int, repoPath string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.Stash(repoPath, "MonoGit Stash")
		return stashDoneMsg{index, out, err}
	}
}

func (m Model) stashPopCmd(index int, repoPath string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.StashPop(repoPath)
		return stashPopDoneMsg{index, out, err}
	}
}

func (m Model) fetchStashesCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		stashes, err := m.gitUC.GetStashes(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return gitStashesMsg{repoPath: repoPath, stashes: stashes}
	}
}

func (m Model) stashApplyCmd(index int, repoPath string, stashIndex int) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.ApplyStash(repoPath, stashIndex)
		return stashApplyDoneMsg{index, out, err}
	}
}

func (m Model) stashDropCmd(index int, repoPath string, stashIndex int) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.DropStash(repoPath, stashIndex)
		return stashDropDoneMsg{index, out, err}
	}
}

func (m Model) fetchStashFilesCmd(repoPath string, stashIndex int) tea.Cmd {
	return func() tea.Msg {
		files, err := m.gitUC.GetStashFiles(repoPath, stashIndex)
		if err != nil {
			return stashFilesMsg{repoPath: repoPath, files: []string{fmt.Sprintf("Error: %s", err)}}
		}
		if files == nil {
			files = []string{}
		}
		return stashFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) stashPopIndexCmd(index int, repoPath string, stashIndex int) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.PopStash(repoPath, stashIndex)
		return stashPopIndexDoneMsg{index, out, err}
	}
}

func (m Model) fetchDiffCmd(repoPath string, f domain.FileStatus) tea.Cmd {
	ignoreWS := m.diffIgnoreWhitespace
	return func() tea.Msg {
		diff, err := m.gitUC.GetDiffWithOptions(repoPath, f, ignoreWS)
		return gitDiffMsg{
			repoPath: repoPath,
			fileName: f.Name,
			diff:     diff,
			err:      err,
		}
	}
}

func (m Model) applyHunkPatchCmd(repoPath string, patch string, cached bool, reverse bool) tea.Cmd {
	return func() tea.Msg {
		if err := m.gitUC.ApplyPatch(repoPath, patch, cached, reverse); err != nil {
			return errMsg{Err: err}
		}
		files, err := m.gitUC.GetFiles(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return gitFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) fetchStashFileDiffCmd(repoPath string, stashIndex int, fileName string) tea.Cmd {
	return func() tea.Msg {
		diff, err := m.gitUC.GetStashFileDiff(repoPath, stashIndex, fileName)
		return gitDiffMsg{
			repoPath: repoPath,
			fileName: fileName,
			diff:     diff,
			err:      err,
		}
	}
}

func (m Model) pushCmd(index int, repoPath string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.Push(repoPath)
		return pushDoneMsg{index, out, err}
	}
}

func (m Model) undoCommitCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.UndoCommit(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return refreshMsg{}
	}
}

func (m Model) stageByPatternCmd(repoPath string, pattern string) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.StageByPattern(repoPath, pattern)
		if err != nil {
			return errMsg{Err: err}
		}
		files, _ := m.gitUC.GetFiles(repoPath)
		return gitFilesMsg{repoPath: repoPath, files: files}
	}
}

// toggleFileCmd stages or unstages one file, then reloads the list so the new
// state is reflected.
func (m Model) toggleFileCmd(repoPath string, f domain.FileStatus) tea.Cmd {
	return func() tea.Msg {
		if err := m.gitUC.ToggleFile(repoPath, f); err != nil {
			return errMsg{Err: err}
		}
		files, err := m.gitUC.GetFiles(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return gitFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) discardChangesCmd(repoPath string, f domain.FileStatus) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.DiscardFile(repoPath, f)
		if err != nil {
			return errMsg{Err: err}
		}
		files, _ := m.gitUC.GetFiles(repoPath)
		return gitFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) checkoutBranchCmd(index int, repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.CheckoutBranch(repoPath, branch)
		return checkoutBranchDoneMsg{index: index, repoPath: repoPath, branch: branch, err: err}
	}
}

func (m Model) createBranchCmd(repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		err := m.gitUC.CreateBranch(repoPath, branch)
		if err != nil {
			return errMsg{Err: err}
		}
		return refreshMsg{}
	}
}

func (m Model) mergeCmd(index int, repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.Merge(repoPath, branch)
		return mergeDoneMsg{index: index, branch: branch, output: output, err: err}
	}
}

func (m Model) createAndPushTagCmd(index int, repoPath string, name string, message string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.CreateAndPushTag(repoPath, name, message)
		return tagDoneMsg{index: index, output: out, err: err}
	}
}

func (m Model) deleteBranchCmd(index int, repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.DeleteBranch(repoPath, branch)
		return deleteBranchDoneMsg{index: index, output: out, err: err}
	}
}

func (m Model) deleteRemoteBranchCmd(index int, repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.DeleteRemoteBranch(repoPath, "origin", branch)
		return deleteRemoteBranchDoneMsg{index: index, output: out, err: err}
	}
}

func (m Model) deleteWorktreeBranchCmd(index int, repoPath string, branch string, force bool) tea.Cmd {
	return func() tea.Msg {
		out, err := m.gitUC.DeleteWorktreeBranch(repoPath, branch, force)
		return deleteBranchDoneMsg{index: index, output: out, err: err}
	}
}

func clearStatusCmd(id int) tea.Cmd {
	return tea.Tick(statusClearDuration, func(t time.Time) tea.Msg {
		return clearStatusMsg{id: id}
	})
}

func (m Model) openEditorCmd(repoPath string, editorName string) tea.Cmd {
	if editorName == "" {
		return func() tea.Msg {
			return openEditorMsg{err: fmt.Errorf("no editor specified")}
		}
	}

	if strings.HasSuffix(editorName, "(App)") {
		appName := strings.TrimSpace(strings.TrimSuffix(editorName, "(App)"))
		if err := editor.ValidateAppName(appName); err != nil {
			return func() tea.Msg {
				return openEditorMsg{err: fmt.Errorf("invalid editor app: %w", err)}
			}
		}
	} else if _, err := editor.ParseCommand(editorName); err != nil {
		return func() tea.Msg {
			return openEditorMsg{err: fmt.Errorf("invalid editor command: %w", err)}
		}
	}

	// For terminal editors (nvim, vim, nano, micro, hx, etc.), run directly
	// in the active terminal session via tea.ExecProcess for instant, in-place
	// editing with zero terminal switching or permission issues.
	if editor.IsTerminalEditor(editorName) {
		spec, err := editor.ParseCommand(editorName)
		if err == nil {
			args := append([]string{}, spec.Args...)
			args = append(args, repoPath)
			c := exec.Command(spec.Name, args...)
			c.Dir = repoPath
			return tea.ExecProcess(c, func(err error) tea.Msg {
				if err != nil {
					return openEditorMsg{err: fmt.Errorf("failed to run %s: %w", editorName, err)}
				}
				return openEditorMsg{editor: editorName}
			})
		}
	}

	return func() tea.Msg {
		launcher := editor.NewLauncher(editorName)
		err := launcher.Launch(repoPath)
		if err != nil {
			return openEditorMsg{err: fmt.Errorf("failed to start editor %s: %w", editorName, err)}
		}

		return openEditorMsg{editor: editorName}
	}
}

func validateBrowserURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fmt.Errorf("empty remote URL")
	}
	if strings.HasPrefix(raw, "-") {
		return fmt.Errorf("unsafe remote URL")
	}
	if strings.ContainsAny(raw, "\x00\r\n\t") {
		return fmt.Errorf("remote URL contains control characters")
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid remote URL: %w", err)
	}
	if (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return fmt.Errorf("unsupported browser URL scheme: %q", parsed.Scheme)
	}
	return nil
}

func (m Model) openInBrowserCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		rawURL, err := m.gitUC.GetRemoteURL(repoPath)
		if err != nil {
			return openBrowserMsg{err: err}
		}
		if err := validateBrowserURL(rawURL); err != nil {
			return openBrowserMsg{err: err}
		}

		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", rawURL)
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
		default:
			cmd = exec.Command("xdg-open", rawURL)
		}

		err = cmd.Run()
		if err != nil {
			return openBrowserMsg{err: fmt.Errorf("failed to open browser: %w", err)}
		}

		return openBrowserMsg{url: rawURL}
	}
}

func (m Model) openWorktreeTerminalCmd(repoPath string, branch string) tea.Cmd {
	return func() tea.Msg {
		wtPath, err := m.gitUC.GetWorktreePath(repoPath, branch)
		if err != nil {
			return openWorktreeTerminalMsg{err: fmt.Errorf("could not find worktree for branch %q: %w", branch, err)}
		}

		cmd, err := editor.TerminalAt(wtPath)
		if err != nil {
			return openWorktreeTerminalMsg{err: err}
		}
		if err := cmd.Start(); err != nil {
			return openWorktreeTerminalMsg{err: fmt.Errorf("failed to open terminal: %w", err)}
		}
		go func() {
			_ = cmd.Wait()
		}()
		return openWorktreeTerminalMsg{path: wtPath}
	}
}

func (m Model) fetchConflictFilesCmd(repoPath string) tea.Cmd {
	return func() tea.Msg {
		hasConflicts, err := m.gitUC.HasConflicts(repoPath)
		if err != nil || !hasConflicts {
			return conflictFilesMsg{repoPath: repoPath, files: nil}
		}
		files, err := m.gitUC.ListConflictingFiles(repoPath)
		if err != nil {
			return errMsg{Err: err}
		}
		return conflictFilesMsg{repoPath: repoPath, files: files}
	}
}

func (m Model) fetchCompactDiffCmd(repoPath string, f domain.FileStatus) tea.Cmd {
	return func() tea.Msg {
		changes, err := m.gitUC.GetCompactDiff(repoPath, f)
		if err != nil {
			return errMsg{Err: err}
		}
		return compactDiffMsg{repoPath: repoPath, changes: changes}
	}
}

func (m Model) openMergetoolCmd(index int, repoPath string, tool string, file string) tea.Cmd {
	spec, err := m.gitUC.OpenMergetool(repoPath, tool, file)
	if err != nil {
		return func() tea.Msg {
			return mergetoolDoneMsg{index: index, path: repoPath, file: file, err: err}
		}
	}

	cmd := exec.Command(spec.Name, spec.Args...)
	cmd.Dir = spec.Dir

	return tea.ExecProcess(cmd, func(execErr error) tea.Msg {
		return mergetoolDoneMsg{
			index: index,
			path:  repoPath,
			file:  file,
			err:   execErr,
		}
	})
}

func (m Model) scanEditorsCmd() tea.Cmd {
	return func() tea.Msg {
		var detected []string

		for _, env := range []string{"MONOGIT_EDITOR", "VISUAL", "EDITOR"} {
			if e := os.Getenv(env); e != "" {
				detected = append(detected, e)
			}
		}

		if out, err := exec.Command("git", "config", "--get", "core.editor").Output(); err == nil {
			detected = append(detected, strings.TrimSpace(string(out)))
		}

		switch runtime.GOOS {
		case "darwin":
			queries := []string{
				"kMDItemAppStoreCategoryType == 'public.app-category.developer-tools'",
				"kMDItemContentTypeTree == 'public.source-code'",
			}
			filterKeywords := []string{"Code", "Editor", "Studio", "IDE", "Rider", "Text", "Vim", "Sublime", "Zed", "Cursor", "Antigravity", "Atom"}
			for _, query := range queries {
				mdCtx, mdCancel := context.WithTimeout(context.Background(), 5*time.Second)
				out, err := exec.CommandContext(mdCtx, "mdfind", query).Output()
				mdCancel()
				if err == nil {
					paths := strings.Split(string(out), "\n")
					for _, path := range paths {
						path = strings.TrimSpace(path)
						if path != "" && strings.HasSuffix(path, ".app") {
							name := strings.TrimSuffix(filepath.Base(path), ".app")
							keep := false
							for _, kw := range filterKeywords {
								if strings.Contains(strings.ToLower(name), strings.ToLower(kw)) {
									keep = true
									break
								}
							}
							if keep {
								detected = append(detected, name+" (App)")
							}
						}
					}
				}
			}
		case "linux":
			searchDirs := []string{"/usr/share/applications", os.Getenv("HOME") + "/.local/share/applications"}
			for _, dir := range searchDirs {
				files, err := os.ReadDir(dir)
				if err != nil {
					continue
				}
				for _, file := range files {
					if strings.HasSuffix(file.Name(), ".desktop") {
						content, err := os.ReadFile(filepath.Join(dir, file.Name()))
						if err != nil {
							continue
						}
						sContent := string(content)
						if strings.Contains(sContent, "Categories=") &&
							(strings.Contains(sContent, "Development") || strings.Contains(sContent, "IDE")) {
							for _, line := range strings.Split(sContent, "\n") {
								if strings.HasPrefix(line, "Name=") {
									name := strings.TrimPrefix(line, "Name=")
									detected = append(detected, name)
									break
								}
							}
						}
					}
				}
			}
		}

		cliTools := []string{"code", "vim", "nvim", "nano", "vi", "emacs", "rider", "subl"}
		for _, tool := range cliTools {
			if _, err := exec.LookPath(tool); err == nil {
				detected = append(detected, tool)
			}
		}

		return editorsDetectedMsg{editors: dedupeStrings(detected)}
	}
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		unique = append(unique, value)
	}
	return unique
}

func (m Model) exportCommandLogCmd(rootPath string) tea.Cmd {
	logs := make([]CommandLogEntry, len(m.commandLogs))
	copy(logs, m.commandLogs)
	return func() tea.Msg {
		path := filepath.Join(rootPath, "monogit-command-log.txt")
		f, err := os.CreateTemp(rootPath, ".monogit-command-log-*.tmp")
		if err != nil {
			return exportLogMsg{err: err}
		}
		tmpPath := f.Name()
		defer os.Remove(tmpPath)
		if err := f.Chmod(0600); err != nil {
			_ = f.Close()
			return exportLogMsg{err: err}
		}
		if _, err := fmt.Fprintln(f, "MonoGit Command Log"); err != nil {
			_ = f.Close()
			return exportLogMsg{err: err}
		}
		if _, err := fmt.Fprintln(f, "===================="); err != nil {
			_ = f.Close()
			return exportLogMsg{err: err}
		}
		for _, entry := range logs {
			status := "SUCCESS"
			if entry.Error != nil {
				status = "FAILED: " + redactSensitiveText(entry.Error.Error())
			}
			if _, err := fmt.Fprintf(f, "[%s] %s > %s: %s\n%s\n\n",
				entry.Time.Format("2006-01-02 15:04:05"),
				entry.RepoName, entry.Command, status,
				redactSensitiveText(entry.Output)); err != nil {
				_ = f.Close()
				return exportLogMsg{err: err}
			}
		}
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return exportLogMsg{err: err}
		}
		if err := f.Close(); err != nil {
			return exportLogMsg{err: err}
		}
		if err := os.Rename(tmpPath, path); err != nil {
			return exportLogMsg{err: err}
		}
		return exportLogMsg{path: path}
	}
}

func saveConfigCmd(cfg config.Config) tea.Cmd {
	return func() tea.Msg {
		err := config.SaveConfig(cfg)
		if err != nil {
			logging.Error("failed to save config", "error", err)
		}
		return configSavedMsg{err: err}
	}
}

func (m Model) cherryPickCmd(index int, path string, hash string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.CherryPick(path, hash)
		return cherryPickDoneMsg{index: index, hash: hash, output: output, err: err}
	}
}

func (m Model) revertCmd(index int, path string, hash string) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.Revert(path, hash)
		return revertDoneMsg{index: index, hash: hash, output: output, err: err}
	}
}

func (m Model) fetchRebaseCommitsCmd(path string, n int) tea.Cmd {
	return func() tea.Msg {
		items, err := m.gitUC.GetRebaseCommits(path, n)
		return rebaseCommitsMsg{repoPath: path, items: items, err: err}
	}
}

func (m Model) executeRebaseCmd(index int, path string, items []domain.RebaseItem) tea.Cmd {
	return func() tea.Msg {
		output, err := m.gitUC.ExecuteInteractiveRebase(path, items)
		return rebaseDoneMsg{index: index, output: output, err: err}
	}
}
