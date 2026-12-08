package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

func (m *Model) handleTick() (tea.Model, tea.Cmd) {
	if len(m.repos) > 0 && !m.fetchingAll {
		m.fetchingAll = true
		m.statusMsg = "Auto-fetching..."
		m.startBulkProgress("Fetching", len(m.repos))
		for i := range m.repos {
			m.repos[i].Fetching = true
		}
		return m, tea.Batch(m.fetchAllCmd(), tickCmd(m.fetchInterval))
	}
	return m, tickCmd(m.fetchInterval)
}

func (m *Model) handleStartupRepos(msg startupReposMsg) (tea.Model, tea.Cmd) {
	if !m.scanning || len(msg.repos) == 0 {
		return m, nil
	}

	m.repos = msg.repos
	m.invalidateFilterCache()
	m.splashReady = true
	m.maybeHideSplash()
	m.refreshViewports()
	return m, nil
}

func (m *Model) handleRepoScanned(msg repoScannedMsg) (tea.Model, tea.Cmd) {
	selectedPath := ""
	if r := m.selectedRepo(); r != nil {
		selectedPath = r.Path
	}

	m.repos = msg.repos
	m.invalidateFilterCache()
	m.scanning = false
	m.splashReady = true
	m.maybeHideSplash()

	if len(m.repos) == 0 {
		m.cursor = 0
		m.clearCachedRepoDetailState()
		m.detailLoading = false
		m.statusMsg = "No Git repositories found."
		cmds := []tea.Cmd{m.saveStartupReposCmd(m.rootPath, m.repos)}
		if !m.fetchTickerStarted {
			m.fetchTickerStarted = true
			cmds = append(cmds, tickCmd(m.fetchInterval))
		}
		return m, tea.Batch(cmds...)
	}

	if selectedPath != "" {
		if idx := m.findRepoIndexByPath(selectedPath); idx >= 0 {
			m.cursor = idx
		} else if m.cursor >= len(m.repos) {
			m.cursor = 0
		}
	} else if m.cursor >= len(m.repos) {
		m.cursor = 0
	}
	m.syncCursorToFilter()

	m.refreshViewports()
	cmds := []tea.Cmd{
		m.refreshAllStatusCmd(m.repos),
		m.refreshSelectedRepoDetailCmd(),
		m.saveStartupReposCmd(m.rootPath, m.repos),
	}
	if !m.fetchTickerStarted {
		m.fetchTickerStarted = true
		cmds = append(cmds, tickCmd(m.fetchInterval))
	}
	return m, tea.Batch(cmds...)
}

func (m *Model) maybeHideSplash() {
	if !m.showSplash || !m.splashReady {
		return
	}
	if time.Since(m.splashStartedAt) >= splashMinDuration {
		m.showSplash = false
	}
}

func (m *Model) handleRepoStatus(msg repoStatusMsg) (tea.Model, tea.Cmd) {
	if msg.index >= 0 && msg.index < len(m.repos) {
		r := &m.repos[msg.index]
		r.CheckingOut = false

		if msg.refresh {
			return m, tea.Batch(m.refreshStatusCmd(msg.index, r.Path), m.refreshCachedRepoDetailCmd(msg.index, r.Path))
		}

		if msg.branch != "" {
			if r.Branch != msg.branch {
				m.invalidateRepoDetail(r.Path)
			}
			r.Branch = msg.branch
			r.Ahead = msg.ahead
			r.Behind = msg.behind
			r.IsDirty = msg.dirty
			r.ModifiedCount = msg.modified
			r.UntrackedCount = msg.untracked
			r.IsDetached = msg.detached
			r.HasUpstream = msg.hasUpstream
			r.HasConflicts = msg.hasConflicts
		}

		if msg.err != nil {
			r.Error = redactSensitiveText(msg.err.Error())
		} else {
			r.Error = ""
		}
		m.invalidateFilterCache()
	}
	m.refreshViewports()
	return m, nil
}

func (m *Model) refreshSelectedRepoDetailCmd() tea.Cmd {
	r := m.selectedRepo()
	if r == nil {
		m.clearCachedRepoDetailState()
		m.detailLoading = false
		return nil
	}
	if m.restoreFreshRepoDetail(r.Path) {
		return nil
	}
	m.detailLoading = true
	return m.refreshCachedRepoDetailCmd(m.cursor, r.Path)
}

func (m *Model) handleRepoDetail(msg repoDetailMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		if r := m.selectedRepo(); r != nil && r.Path == msg.path {
			m.statusMsg = "Failed to refresh repo details (see log 'o')"
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "refresh repo detail",
				Output:   msg.path,
				Error:    msg.err,
			})
		}
		return m, nil
	}

	if m.viewGraph != msg.graph {
		return m, nil
	}

	m.detailCache[msg.path] = repoDetailCacheEntry{
		modifiedCount:  msg.modified,
		untrackedCount: msg.untracked,
		lastCommit:     msg.lastCommit,
		log:            msg.log,
		logGraph:       msg.graph,
		updatedAt:      time.Now(),
	}

	if msg.index >= 0 && msg.index < len(m.repos) && m.repos[msg.index].Path == msg.path {
		m.repos[msg.index].ModifiedCount = msg.modified
		m.repos[msg.index].UntrackedCount = msg.untracked
	} else if idx := m.findRepoIndexByPath(msg.path); idx >= 0 {
		m.repos[idx].ModifiedCount = msg.modified
		m.repos[idx].UntrackedCount = msg.untracked
	}

	r := m.selectedRepo()
	if r == nil || r.Path != msg.path {
		m.invalidateFilterCache()
		m.refreshViewports()
		return m, nil
	}

	m.detailLoading = false
	m.cachedModifiedCount = msg.modified
	m.cachedUntrackedCount = msg.untracked
	m.cachedLastCommit = msg.lastCommit
	m.cachedLog = msg.log
	m.cachedDetailFor = msg.path
	m.cachedLogFor = msg.path
	m.cachedLogGraph = msg.graph
	r.Branch = msg.branch
	r.Ahead = msg.ahead
	r.Behind = msg.behind
	r.IsDirty = msg.dirty
	r.IsDetached = msg.detached
	r.HasUpstream = msg.hasUpstream
	r.HasConflicts = msg.hasConflicts
	r.IsStale = msg.isStale
	r.HasUnpushedTag = msg.hasUnpushedTag
	m.invalidateFilterCache()
	m.refreshViewports()
	return m, nil
}

func (m *Model) handleRepoUnpushedTag(msg repoUnpushedTagMsg) (tea.Model, tea.Cmd) {
	if msg.index >= 0 && msg.index < len(m.repos) {
		r := &m.repos[msg.index]
		if msg.err != nil {
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "check unpushed tag",
				Output:   "",
				Error:    msg.err,
			})
		} else {
			r.HasUnpushedTag = msg.hasUnpushedTag
			m.unpushedTagCache[r.Path] = unpushedTagCacheEntry{
				hasUnpushed: msg.hasUnpushedTag,
				lastChecked: time.Now(),
			}
		}
	}
	m.refreshViewports()
	return m, nil
}

func (m *Model) handleFetchDone(msg tea.Msg) (tea.Model, tea.Cmd) {
	fetchMsg, ok := msg.(fetchDoneMsg)
	if !ok {
		return m, nil
	}

	if fetchMsg.index >= 0 && fetchMsg.index < len(m.repos) {
		r := &m.repos[fetchMsg.index]
		r.Fetching = false
		if fetchMsg.err == nil {
			r.LastFetch = time.Now()
		}
		m.appendCommandLog(CommandLogEntry{
			Time:     time.Now(),
			RepoName: r.Name,
			Command:  "fetch",
			Output:   fetchMsg.output,
			Error:    fetchMsg.err,
		})
		if fetchMsg.err != nil {
			m.statusMsg = fmt.Sprintf("✗ Fetch failed for %s (see log 'o')", r.Name)
		} else {
			m.statusMsg = "✓ Fetch complete"
		}
		m.invalidateRepoDetail(r.Path)
		return m, tea.Batch(m.refreshStatusCmd(fetchMsg.index, r.Path), m.refreshCachedRepoDetailCmd(fetchMsg.index, r.Path))
	}
	return m, nil
}

func (m *Model) handleFetchAllDone(msg fetchAllDoneMsg) (tea.Model, tea.Cmd) {
	m.fetchingAll = false
	m.clearBulkProgress()
	now := time.Now()
	for i := range m.repos {
		m.repos[i].Fetching = false
		if len(msg.results) == 0 && msg.err == nil {
			m.repos[i].LastFetch = now
		}
	}

	var okCount, failedCount int
	if len(msg.results) > 0 {
		for _, res := range msg.results {
			if res.Err == nil {
				okCount++
				if res.Index >= 0 && res.Index < len(m.repos) {
					m.repos[res.Index].LastFetch = now
				}
			} else {
				failedCount++
			}
			m.appendCommandLog(CommandLogEntry{
				Time:     now,
				RepoName: res.Name,
				Command:  "fetch",
				Output:   res.Output,
				Error:    res.Err,
			})
		}
	}

	if failedCount > 0 {
		m.statusMsg = fmt.Sprintf("✗ Fetch all: %d ok, %d failed (see log 'o')", okCount, failedCount)
	} else if msg.err != nil {
		m.statusMsg = "✗ Fetch all finished with errors (see log 'o')"
	} else if okCount > 0 {
		m.statusMsg = fmt.Sprintf("✓ Fetch all complete (%d repos)", okCount)
	} else {
		m.statusMsg = "✓ Fetch all complete"
	}

	if r := m.selectedRepo(); r != nil {
		m.invalidateRepoDetail(r.Path)
	}
	return m, tea.Batch(m.refreshAllStatusCmd(m.repos), m.refreshSelectedRepoDetailCmd())
}

func (m *Model) handlePullDone(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case pullDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Pulling = false

			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "pull",
				Output:   msg.output,
				Error:    msg.err,
			})

			if msg.err != nil {
				m.statusMsg = fmt.Sprintf("✗ Pull failed for %s (see log 'o')", r.Name)
			} else {
				m.statusMsg = "✓ Pull complete"
			}
			m.invalidateRepoDetail(r.Path)
			return m, tea.Batch(m.refreshStatusCmd(msg.index, r.Path), m.refreshCachedRepoDetailCmd(msg.index, r.Path))
		}
	case pullAllDoneMsg:
		m.clearBulkProgress()
		for i := range m.repos {
			m.repos[i].Pulling = false
		}

		var failedCount int
		for _, res := range msg.results {
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: res.Name,
				Command:  "pull",
				Output:   res.Output,
				Error:    res.Err,
			})
			if res.Err != nil {
				failedCount++
			}
		}

		if failedCount > 0 {
			m.statusMsg = fmt.Sprintf("✗ Pull all finished with %d errors (see log 'o')", failedCount)
		} else {
			m.statusMsg = "✓ Pull all complete"
		}
		if r := m.selectedRepo(); r != nil {
			m.invalidateRepoDetail(r.Path)
		}
		return m, tea.Batch(m.refreshAllStatusCmd(m.repos), m.refreshSelectedRepoDetailCmd())
	}
	return m, nil
}

func (m *Model) handleCommitDone(msg commitDoneMsg) (tea.Model, tea.Cmd) {
	idx := msg.index
	if msg.repoPath != "" {
		if found := m.findRepoIndexByPath(msg.repoPath); found >= 0 {
			idx = found
		}
	}
	if idx >= 0 && idx < len(m.repos) {
		r := &m.repos[idx]
		r.Committing = false
		m.appendCommandLog(CommandLogEntry{
			Time:     time.Now(),
			RepoName: r.Name,
			Command:  "commit",
			Output:   msg.output,
			Error:    msg.err,
		})
		m.activePanel = RepoPanel
		m.commitStep = StepAddOption
		m.commitMode = CommitModeAll
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("✗ Commit failed for %s (see log 'o')", r.Name)
		} else if sel := m.selectedRepo(); sel != nil && sel.Path == r.Path {
			_, _ = m.promptConfirm("Commit successful! Push now?", "", "push")
		} else {
			m.statusMsg = fmt.Sprintf("✓ Commit complete for %s", r.Name)
		}
		m.invalidateRepoDetail(r.Path)
		return m, tea.Batch(m.refreshStatusCmd(idx, r.Path), m.refreshCachedRepoDetailCmd(idx, r.Path))
	}
	return m, nil
}

func (m *Model) handleGitFiles(msg gitFilesMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.files = msg.files
	m.fileSelections = make(map[int]bool)
	for i, f := range m.files {
		if f.Staged {
			m.fileSelections[i] = true
		}
	}
	if !m.showDiff() {
		m.setDetailView(DetailFiles)
	}
	m.statusMsg = ""
	_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	if m.activePanel != DiffPanel {
		m.activePanel = LogPanel
	}
	if m.showDiff() {
		m.activePanel = DiffPanel
	}
	if len(m.files) > 0 {
		if m.fileCursor >= len(m.files) {
			m.fileCursor = 0
		}
		r := m.selectedRepo()
		if r != nil {
			m.diffFetching = true
			m.currentDiff = ""
			m.refreshFileViewport()
			return m, m.fetchDiffCmd(r.Path, m.files[m.fileCursor])
		}
	} else {
		m.currentDiff = ""
		m.diffViewport.SetContent("")
		if m.commitStep == StepSelectFiles {
			m.commitStep = StepAddOption
			m.commitMode = CommitModeAll
		}
		m.statusMsg = "Working tree clean"
	}
	m.refreshFileViewport()
	return m, nil
}

func (m *Model) handleGitDiff(msg gitDiffMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	if msg.fileName != "" {
		if m.showStashes() && m.stashFilesFocus && len(m.stashFiles) > 0 {
			if m.stashFileCursor < len(m.stashFiles) && m.stashFiles[m.stashFileCursor] != msg.fileName {
				return m, nil
			}
		} else if len(m.files) > 0 {
			if m.fileCursor < len(m.files) && m.files[m.fileCursor].Name != msg.fileName {
				return m, nil
			}
		}
	}

	m.diffFetching = false
	if msg.err != nil {
		m.currentDiff = fmt.Sprintf("Error loading diff: %v", msg.err)
		m.parsedDiff = parseUnifiedDiff("")
	} else {
		m.currentDiff = msg.diff
		m.parsedDiff = parseUnifiedDiff(msg.diff)
	}

	if m.showDiff() {
		m.markDiffStale()
	} else {
		m.diffViewport.SetContent(m.renderBeautifiedDiff(m.currentDiff))
	}
	m.diffViewport.GotoTop()
	return m, nil
}

func (m *Model) handleGitBranches(msg gitBranchesMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.branches = msg.branches
	m.setDetailView(DetailBranches)
	m.activePanel = LogPanel

	if m.branchCursor >= len(m.branches) {
		m.branchCursor = 0
		if len(m.branches) > 0 {
			m.branchCursor = len(m.branches) - 1
		}
	}
	if m.branchCursor < 0 {
		m.branchCursor = 0
	}

	return m, nil
}

func (m *Model) handleStashFiles(msg stashFilesMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.stashFiles = msg.files
	return m, nil
}

func (m *Model) handleGitStashes(msg gitStashesMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.stashes = msg.stashes
	m.setDetailView(DetailStashes)
	m.activePanel = LogPanel
	if m.statusMsg == "Fetching stashes..." {
		m.statusMsg = ""
	}
	m.stashFiles = nil
	if len(m.stashes) == 0 {
		m.stashFilesFocus = false
		m.stashFileCursor = 0
		m.stashFileScroll = 0
	}

	if m.stashCursor >= len(m.stashes) {
		m.stashCursor = 0
		if len(m.stashes) > 0 {
			m.stashCursor = len(m.stashes) - 1
		}
	}
	if m.stashCursor < 0 {
		m.stashCursor = 0
	}

	r := m.selectedRepo()
	if r != nil && len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
		return m, m.fetchStashFilesCmd(r.Path, m.stashes[m.stashCursor].Index)
	}
	return m, nil
}

func (m *Model) handleConflictFiles(msg conflictFilesMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.conflictFiles = msg.files
	if len(m.conflictFiles) == 0 {
		m.setDetailView(DetailLog)
		m.statusMsg = "No merge conflicts"
		return m, nil
	}
	m.setDetailView(DetailConflicts)
	m.activePanel = ConflictPanel
	m.statusMsg = ""
	m.conflictCursor = 0
	m.refreshViewports()
	return m, nil
}

func (m *Model) handleCompactDiff(msg compactDiffMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.compactChanges = msg.changes
	m.compactFetching = false
	if len(m.compactChanges) == 0 {
		m.compactDiff = false
		m.statusMsg = "No function-level changes detected"
		return m, nil
	}
	m.diffViewport.SetContent(m.renderCompactDiffContent())
	m.diffViewport.GotoTop()
	return m, nil
}

func (m *Model) handleGitOperationDone(msg any) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	refreshAll := false

	switch msg := msg.(type) {
	case cherryPickDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Committing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "cherry-pick " + msg.hash,
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Cherry-pick failed (see log 'o')"
			} else {
				m.statusMsg = "Cherry-picked successfully!"
				m.invalidateRepoDetail(r.Path)
				cmd = tea.Batch(m.refreshStatusCmd(msg.index, r.Path), m.refreshCachedRepoDetailCmd(msg.index, r.Path))
			}
		}
	case revertDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Committing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "revert " + msg.hash,
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Revert failed (see log 'o')"
			} else {
				m.statusMsg = "Reverted successfully!"
				m.invalidateRepoDetail(r.Path)
				cmd = tea.Batch(m.refreshStatusCmd(msg.index, r.Path), m.refreshCachedRepoDetailCmd(msg.index, r.Path))
			}
		}
	case pushDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Pushing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "push",
				Output:   msg.output,
				Error:    msg.err,
			})
		}
		if msg.err != nil {
			m.statusMsg = "✗ Push failed (see log 'o')"
		} else {
			m.statusMsg = "✓ Push done"
			if msg.index >= 0 && msg.index < len(m.repos) {
				r := &m.repos[msg.index]
				m.invalidateRepoDetail(r.Path)
				cmd = tea.Batch(m.refreshStatusCmd(msg.index, r.Path), m.refreshCachedRepoDetailCmd(msg.index, r.Path))
			}
		}
	case pushAllDoneMsg:
		m.clearBulkProgress()
		for i := range m.repos {
			m.repos[i].Pushing = false
		}
		var failedCount int
		for _, res := range msg.results {
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: res.Name,
				Command:  "push",
				Output:   res.Output,
				Error:    res.Err,
			})
			if res.Err != nil {
				failedCount++
			}
		}
		if failedCount > 0 {
			m.statusMsg = fmt.Sprintf("✗ Push all finished with %d errors (see log 'o')", failedCount)
		} else {
			m.statusMsg = "✓ Push all done"
		}
		refreshAll = true
	case stashDoneMsg:
		idx := m.resolveRepoIndex(msg.index, msg.repoPath)
		if idx >= 0 && idx < len(m.repos) {
			r := &m.repos[idx]
			r.Stashing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "stash",
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "✗ Stash failed: " + firstErrorHint(msg.err) + " (see log 'o')"
			} else if strings.Contains(msg.output, "No local changes to save") {
				m.statusMsg = "No local changes to stash"
			} else {
				m.statusMsg = "✓ Stashed"
				m.invalidateRepoDetail(r.Path)
				cmds := []tea.Cmd{m.refreshStatusCmd(idx, r.Path), m.refreshCachedRepoDetailCmd(idx, r.Path)}
				if m.showStashes() && !m.isRepoStale(r.Path) {
					cmds = append(cmds, m.fetchStashesCmd(r.Path))
				}
				cmd = tea.Batch(cmds...)
			}
		} else if msg.err != nil {
			m.statusMsg = "✗ Stash failed (see log 'o')"
		}
	case stashApplyDoneMsg:
		idx := m.resolveRepoIndex(msg.index, msg.repoPath)
		if idx >= 0 && idx < len(m.repos) {
			r := &m.repos[idx]
			r.Stashing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "stash apply",
				Output:   msg.output,
				Error:    msg.err,
			})
			m.invalidateRepoDetail(r.Path)
			if msg.err != nil {
				m.statusMsg = "✗ Stash apply failed: " + firstErrorHint(msg.err) + " (see log 'o')"
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
				)
			} else {
				m.statusMsg = "✓ Stash applied successfully"
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
					m.fetchStashesCmd(r.Path),
				)
			}
		}
	case stashDropDoneMsg:
		idx := m.resolveRepoIndex(msg.index, msg.repoPath)
		if idx >= 0 && idx < len(m.repos) {
			r := &m.repos[idx]
			r.Stashing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "stash drop",
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "✗ Stash drop failed: " + firstErrorHint(msg.err) + " (see log 'o')"
			} else {
				m.statusMsg = "✓ Stash dropped successfully"
				m.invalidateRepoDetail(r.Path)
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
					m.fetchStashesCmd(r.Path),
				)
			}
		}
	case stashPopIndexDoneMsg:
		idx := m.resolveRepoIndex(msg.index, msg.repoPath)
		if idx >= 0 && idx < len(m.repos) {
			r := &m.repos[idx]
			r.Stashing = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "stash pop",
				Output:   msg.output,
				Error:    msg.err,
			})
			m.invalidateRepoDetail(r.Path)
			if msg.err != nil {
				m.statusMsg = "✗ Stash pop failed: " + firstErrorHint(msg.err) + " (see log 'o')"
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
					m.fetchStashesCmd(r.Path),
				)
			} else {
				m.statusMsg = "✓ Stash popped successfully"
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
					m.fetchStashesCmd(r.Path),
				)
			}
		}
	case deleteBranchDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.CheckingOut = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "delete branch",
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Delete branch failed (see log 'o')"
			} else {
				m.statusMsg = "Branch deleted"
				cmd = m.fetchBranchesCmd(r.Path)
			}
		}
	case deleteRemoteBranchDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.CheckingOut = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "delete remote branch",
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Delete remote branch failed (see log 'o')"
			} else {
				m.statusMsg = "Remote branch deleted"
				cmd = m.fetchBranchesCmd(r.Path)
			}
		}
	case checkoutBranchDoneMsg:
		idx := msg.index
		if msg.repoPath != "" {
			if found := m.findRepoIndexByPath(msg.repoPath); found >= 0 {
				idx = found
			}
		}
		if idx >= 0 && idx < len(m.repos) {
			r := &m.repos[idx]
			r.CheckingOut = false
			branchName := msg.branch
			if branchName == "" && m.branchCursor >= 0 && m.branchCursor < len(m.branches) {
				branchName = m.branches[m.branchCursor].Name
			}
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "checkout branch",
				Output:   branchName,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Checkout failed: " + msg.err.Error()
			} else {
				m.statusMsg = "Checked out successfully"
				m.invalidateRepoDetail(r.Path)
				cmd = tea.Batch(
					m.refreshStatusCmd(idx, r.Path),
					m.refreshCachedRepoDetailCmd(idx, r.Path),
					m.fetchBranchesCmd(r.Path),
				)
			}
		}
	case mergeDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Merging = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "merge " + msg.branch,
				Output:   msg.output,
				Error:    msg.err,
			})
			m.invalidateRepoDetail(r.Path)
			if msg.err != nil {
				m.statusMsg = "Merge failed or has conflicts (see log 'o')"
				cmd = tea.Batch(
					m.refreshStatusCmd(msg.index, r.Path),
					m.refreshCachedRepoDetailCmd(msg.index, r.Path),
					m.fetchConflictFilesCmd(r.Path),
				)
			} else {
				m.statusMsg = "Merge complete"
				cmd = tea.Batch(
					m.refreshStatusCmd(msg.index, r.Path),
					m.refreshCachedRepoDetailCmd(msg.index, r.Path),
					m.fetchBranchesCmd(r.Path),
					m.fetchConflictFilesCmd(r.Path),
				)
			}
		}
	case openBrowserMsg:
		if msg.err != nil {
			m.statusMsg = "Browser error: " + msg.err.Error()
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "browser",
				Command:  "open browser",
				Output:   msg.url,
				Error:    msg.err,
			})
		} else {
			m.statusMsg = "Opened: " + msg.url
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "browser",
				Command:  "open browser",
				Output:   msg.url,
			})
		}
	case openEditorMsg:
		if msg.err != nil {
			m.statusMsg = "Editor error: " + msg.err.Error()
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "editor",
				Command:  "open editor",
				Output:   msg.editor,
				Error:    msg.err,
			})
		} else {
			m.statusMsg = "Opened in " + msg.editor
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "editor",
				Command:  "open editor",
				Output:   msg.editor,
			})
		}
	case openWorktreeTerminalMsg:
		if msg.err != nil {
			m.statusMsg = "Terminal error: " + msg.err.Error()
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "worktree",
				Command:  "open terminal",
				Output:   msg.path,
				Error:    msg.err,
			})
		} else {
			m.statusMsg = "Opened terminal at " + msg.path
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: "worktree",
				Command:  "open terminal",
				Output:   msg.path,
			})
		}
	case editorsDetectedMsg:
		m.availableEditors = msg.editors
		if len(m.availableEditors) == 0 {
			m.statusMsg = "No editors found. Try setting $MONOGIT_EDITOR"
		} else {
			m.pushOverlay(OverlayEditorPicker)
			m.editorCursor = 0
			m.statusMsg = ""
		}
	case tagDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			r.Tagging = false
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "tag & push",
				Output:   msg.output,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Tag deploy failed (see log 'o')"
			} else {
				m.statusMsg = "Tag deployed successfully"
				r.HasUnpushedTag = false
				delete(m.unpushedTagCache, r.Path)
			}
		}
	case mergetoolDoneMsg:
		if msg.index >= 0 && msg.index < len(m.repos) {
			r := &m.repos[msg.index]
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: r.Name,
				Command:  "mergetool",
				Output:   "Opened mergetool for " + msg.file,
				Error:    msg.err,
			})
			if msg.err != nil {
				m.statusMsg = "Mergetool failed (see log 'o')"
			} else {
				m.statusMsg = "Merge resolution complete"
				cmd = m.fetchConflictFilesCmd(msg.path)
			}
		}
	case checkoutAllDoneMsg:
		for i := range m.repos {
			m.repos[i].CheckingOut = false
		}
		var failedCount int
		for _, res := range msg.results {
			var err error
			if res.Err != nil && res.Err.Error() == "skipped: not in current filter" {
				err = nil
			} else {
				err = res.Err
			}
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: res.Name,
				Command:  "checkout " + res.Branch,
				Output:   res.Branch,
				Error:    err,
			})
			if err != nil {
				failedCount++
			}
		}
		if failedCount > 0 {
			m.statusMsg = fmt.Sprintf("Checkout all finished with %d errors (see log 'o')", failedCount)
		} else {
			m.statusMsg = "Checkout all complete"
		}
		refreshAll = true
	case stashAllDoneMsg:
		for i := range m.repos {
			m.repos[i].Stashing = false
		}
		var failedCount int
		for _, res := range msg.results {
			m.appendCommandLog(CommandLogEntry{
				Time:     time.Now(),
				RepoName: res.Name,
				Command:  "stash",
				Output:   res.Output,
				Error:    res.Err,
			})
			if res.Err != nil {
				failedCount++
			}
		}
		if failedCount > 0 {
			m.statusMsg = fmt.Sprintf("✗ Stash all finished with %d errors (see log 'o')", failedCount)
		} else {
			m.statusMsg = "✓ Stash all done"
		}
		refreshAll = true
	}

	m.refreshViewports()
	if refreshAll {
		return m, tea.Batch(cmd, m.refreshAllStatusCmd(m.repos), m.refreshSelectedRepoDetailCmd())
	}
	return m, tea.Batch(cmd)
}

func (m *Model) handleRefreshMsg() (tea.Model, tea.Cmd) {
	r := m.selectedRepo()
	if r != nil {
		m.invalidateRepoDetail(r.Path)
		if m.showBranches() {
			return m, tea.Batch(m.refreshStatusCmd(m.cursor, r.Path), m.refreshCachedRepoDetailCmd(m.cursor, r.Path), m.fetchBranchesCmd(r.Path))
		}
		return m, tea.Batch(m.refreshStatusCmd(m.cursor, r.Path), m.refreshCachedRepoDetailCmd(m.cursor, r.Path))
	}
	return m, nil
}

func (m *Model) handleNextStepMsg() (tea.Model, tea.Cmd) {
	if m.commitStep == StepMessage {
		r := m.selectedRepo()
		if r != nil {
			m.pushOverlay(OverlayInput)
			m.inputAction = "commit"
			m.commitInput.Placeholder = "Commit message..."
			m.commitInput.Reset()
			m.statusMsg = "Enter commit message..."
			m.activePanel = CommitWizardPanel
			m.setDetailView(DetailLog)
			return m, m.commitInput.Focus()
		}
	}
	return m, nil
}

func (m *Model) handleRebaseCommitsMsg(msg rebaseCommitsMsg) (tea.Model, tea.Cmd) {
	if m.isRepoStale(msg.repoPath) {
		return m, nil
	}
	m.rebaseFetching = false
	if msg.err != nil {
		m.statusMsg = "✗ Failed to fetch commits for rebase: " + msg.err.Error()
		m.activePanel = RepoPanel
		m.setDetailView(DetailLog)
		return m, nil
	}
	m.rebaseItems = msg.items
	m.rebaseCursor = 0
	return m, nil
}

func (m *Model) handleRebaseDoneMsg(msg rebaseDoneMsg) (tea.Model, tea.Cmd) {
	m.setDetailView(DetailLog)
	m.activePanel = RepoPanel
	if msg.index >= 0 && msg.index < len(m.repos) {
		r := &m.repos[msg.index]
		r.Committing = false
		m.appendCommandLog(CommandLogEntry{
			Time:     time.Now(),
			RepoName: r.Name,
			Command:  "rebase -i",
			Output:   msg.output,
			Error:    msg.err,
		})
		if msg.err != nil {
			m.statusMsg = "✗ Rebase failed or paused (see log 'o'): " + msg.err.Error()
		} else {
			m.statusMsg = "✓ Rebase completed successfully!"
		}
		m.invalidateRepoDetail(r.Path)
		return m, tea.Batch(
			m.refreshStatusCmd(msg.index, r.Path),
			m.refreshCachedRepoDetailCmd(msg.index, r.Path),
		)
	}
	return m, nil
}

func (m *Model) resolveRepoIndex(index int, repoPath string) int {
	if repoPath != "" {
		if found := m.findRepoIndexByPath(repoPath); found >= 0 {
			return found
		}
	}
	return index
}

func firstErrorHint(err error) string {
	if err == nil {
		return ""
	}
	msg := redactSensitiveText(err.Error())
	// Strip the "exit status N: " prefix that runGit prepends.
	if idx := strings.Index(msg, ": "); idx >= 0 && strings.HasPrefix(msg, "exit status ") {
		msg = msg[idx+2:]
	}
	if nl := strings.IndexAny(msg, "\r\n"); nl >= 0 {
		msg = msg[:nl]
	}
	msg = strings.TrimSpace(msg)
	if len(msg) > 72 {
		msg = msg[:69] + "..."
	}
	return msg
}
