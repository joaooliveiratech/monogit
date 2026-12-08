package tui

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/joaooliveiratech/monogit/internal/pkg/config"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

func (m *Model) promptConfirm(title, detail, action string) (tea.Model, tea.Cmd) {
	m.pushOverlay(OverlayConfirm)
	m.confirmModalTitle = title
	m.confirmModalDetail = detail
	m.confirmModalAction = action
	return m, nil
}

func (m *Model) clearConfirmModal() {
	m.closeOverlay(OverlayConfirm)
	m.confirmModalTitle = ""
	m.confirmModalDetail = ""
	m.confirmModalAction = ""
}

func (m *Model) clearPendingActionValues() {
	m.pendingCommitMessage = ""
	m.pendingCommitFiles = nil
	m.pendingBranchName = ""
	m.pendingTagVersion = ""
	m.pendingTagMessage = ""
	m.pendingPattern = ""
	m.pendingTagName = ""
	m.pendingCommitHash = ""
}

func (m *Model) executeConfirmedAction(action string) (tea.Model, tea.Cmd) {
	m.rememberRepeatable(action)

	if action == "export_log" {
		m.statusMsg = "Exporting command log..."
		return m, m.exportCommandLogCmd(m.rootPath)
	}
	r := m.selectedRepo()
	if r == nil {
		return m, nil
	}

	switch action {
	case "pull":
		m.statusMsg = "Pulling..."
		r.Pulling = true
		return m, m.pullRepoCmd(m.cursor, r.Path)
	case "pull_all":
		if len(m.repos) > 0 {
			m.startBulkProgress("Pulling", len(m.repos))
			for i := range m.repos {
				if !m.repos[i].IsDirty {
					m.repos[i].Pulling = true
				}
			}
			return m, m.pullAllCmd(m.repos)
		}
	case "push":
		m.statusMsg = "Pushing..."
		r.Pushing = true
		return m, m.pushCmd(m.cursor, r.Path)
	case "push_all":
		if len(m.repos) > 0 {
			anyAhead := false
			for i := range m.repos {
				if m.repos[i].Ahead > 0 {
					m.repos[i].Pushing = true
					anyAhead = true
				}
			}
			if anyAhead {
				m.startBulkProgress("Pushing", len(m.repos))
				return m, m.pushAllCmd(m.repos)
			}
			return m, nil
		}
	case "add_all_commit":
		m.commitMode = CommitModeAll
		m.commitStep = StepMessage
		return m, func() tea.Msg { return nextStepMsg{} }
	case "prepare_select_files":
		m.commitMode = CommitModeSelected
		m.commitStep = StepSelectFiles
		m.setDetailView(DetailFiles)
		m.activePanel = LogPanel
		m.fileCursor = 0
		m.files = nil
		m.fileSelections = make(map[int]bool)
		m.currentDiff = ""
		m.statusMsg = ""
		return m, m.fetchFilesCmd(r.Path)
	case "commit":
		if m.pendingCommitMessage != "" {
			m.closeOverlay(OverlayInput)
			m.statusMsg = "Committing..."
			r.Committing = true
			msg := m.pendingCommitMessage
			m.pendingCommitMessage = ""
			if m.commitMode == CommitModeSelected {
				selected := m.pendingCommitFiles
				m.pendingCommitFiles = nil
				if len(selected) == 0 {
					selected = m.selectedFiles()
				}
				return m, m.commitSelectedCmd(m.cursor, r.Path, selected, msg)
			}
			m.pendingCommitFiles = nil
			return m, m.commitAllCmd(m.cursor, r.Path, msg)
		}
	case "cherry_pick":
		if m.pendingCommitHash != "" {
			m.statusMsg = "Cherry-picking..."
			r.Committing = true
			hash := m.pendingCommitHash
			m.pendingCommitHash = ""
			return m, m.cherryPickCmd(m.cursor, r.Path, hash)
		}
	case "revert":
		if m.pendingCommitHash != "" {
			m.statusMsg = "Reverting..."
			r.Committing = true
			hash := m.pendingCommitHash
			m.pendingCommitHash = ""
			return m, m.revertCmd(m.cursor, r.Path, hash)
		}

	case "create_branch":
		if m.pendingBranchName != "" {
			m.statusMsg = "Creating branch '" + m.pendingBranchName + "'..."
			branch := m.pendingBranchName
			m.pendingBranchName = ""
			return m, m.createBranchCmd(r.Path, branch)
		}
	case "checkout_branch":
		if len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			val := m.branches[m.branchCursor].Name
			r.CheckingOut = true
			return m, m.checkoutBranchCmd(m.cursor, r.Path, val)
		}
	case "open_worktree_terminal":
		branch := m.pendingBranchName
		if branch == "" && len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			branch = m.branches[m.branchCursor].Name
		}
		if branch != "" {
			m.pendingBranchName = ""
			m.statusMsg = "Opening terminal at worktree for '" + branch + "'..."
			return m, m.openWorktreeTerminalCmd(r.Path, branch)
		}
	case "merge":
		if len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			branch := m.branches[m.branchCursor].Name
			m.statusMsg = "Merging '" + branch + "'..."
			r.Merging = true
			return m, m.mergeCmd(m.cursor, r.Path, branch)
		}
	case "commit_amend":
		msg := m.pendingCommitMessage
		m.pendingCommitMessage = ""
		if msg != "" {
			r.Committing = true
			m.statusMsg = "Amending commit..."
			return m, m.commitAmendCmd(m.cursor, r.Path, msg)
		}
	case "discard":
		if len(m.files) > 0 && m.fileCursor < len(m.files) {
			return m, m.discardChangesCmd(r.Path, m.files[m.fileCursor])
		}
	case "stage_hunk":
		patch := m.pendingHunkPatch
		m.pendingHunkPatch = ""
		if patch != "" {
			m.statusMsg = "Staging hunk..."
			return m, m.applyHunkPatchCmd(r.Path, patch, true, false)
		}
	case "pop_stash":
		if len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
			stashIdx := m.stashes[m.stashCursor].Index
			m.stashFilesFocus = false
			m.statusMsg = "Popping stash..."
			r.Stashing = true
			return m, m.stashPopIndexCmd(m.cursor, r.Path, stashIdx)
		}
	case "apply_stash":
		if len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
			stashIdx := m.stashes[m.stashCursor].Index
			m.stashFilesFocus = false
			m.statusMsg = "Applying stash..."
			r.Stashing = true
			return m, m.stashApplyCmd(m.cursor, r.Path, stashIdx)
		}
	case "stash":
		m.statusMsg = "Stashing..."
		r.Stashing = true
		return m, m.stashCmd(m.cursor, r.Path)
	case "drop_stash":
		if len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
			stashIdx := m.stashes[m.stashCursor].Index
			m.stashFilesFocus = false
			m.statusMsg = "Dropping stash..."
			r.Stashing = true
			return m, m.stashDropCmd(m.cursor, r.Path, stashIdx)
		}
	case "undo":
		m.statusMsg = "Undoing commit..."
		return m, m.undoCommitCmd(r.Path)
	case "create_tag":
		if m.pendingTagVersion != "" {
			m.statusMsg = "Deploying tag " + m.pendingTagVersion + "..."
			r.Tagging = true
			name := m.pendingTagVersion
			message := m.pendingTagMessage
			m.pendingTagVersion = ""
			m.pendingTagMessage = ""
			return m, m.createAndPushTagCmd(m.cursor, r.Path, name, message)
		}
	case "delete_repo_tag":
		if m.pendingTagName != "" {
			tag := m.pendingTagName
			m.pendingTagName = ""
			m.statusMsg = "Removing tag '" + tag + "'..."
			return m, m.removeTagFromRepo(r.Path, tag)
		}
	case "stage_pattern":
		if m.pendingPattern != "" {
			m.statusMsg = "Staging..."
			pattern := m.pendingPattern
			m.pendingPattern = ""
			return m, m.stageByPatternCmd(r.Path, pattern)
		}
	case "delete_branch_local":
		if len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			branch := m.branches[m.branchCursor].Name
			m.statusMsg = "Deleting local branch '" + branch + "'..."
			return m, m.deleteBranchCmd(m.cursor, r.Path, branch)
		}
	case "delete_branch_worktree":
		if len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			branch := m.branches[m.branchCursor].Name
			m.statusMsg = "Removing worktree and deleting branch '" + branch + "'..."
			return m, m.deleteWorktreeBranchCmd(m.cursor, r.Path, branch, false)
		}
	case "delete_branch_remote":
		if len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			branch := m.branches[m.branchCursor].Name
			m.statusMsg = "Deleting remote branch 'origin/" + branch + "'..."
			return m, m.deleteRemoteBranchCmd(m.cursor, r.Path, branch)
		}
	case "resolve_conflict":
		if len(m.conflictFiles) > 0 && m.conflictCursor < len(m.conflictFiles) {
			m.statusMsg = "Opening mergetool..."
			file := m.conflictFiles[m.conflictCursor].Name
			return m, m.openMergetoolCmd(m.cursor, r.Path, m.cfg.MergeTool, file)
		}
	case "checkout_all":
		branch := m.pendingBranchName
		m.pendingBranchName = ""
		if len(m.repos) > 0 {
			m.statusMsg = "Checking out '" + branch + "' on all filtered repos..."
			filteredPaths := m.filteredPathSet()
			for i := range m.repos {
				if filteredPaths[m.repos[i].Path] {
					m.repos[i].CheckingOut = true
				}
			}
			return m, m.checkoutAllCmd(branch)
		}
	case "fetch":
		if !r.Fetching {
			m.statusMsg = "Fetching..."
			r.Fetching = true
			return m, m.fetchRepoCmd(m.cursor, r.Path)
		}
	case "execute_rebase":
		if len(m.rebaseItems) > 0 {
			m.statusMsg = "Executing interactive rebase..."
			r.Committing = true
			return m, m.executeRebaseCmd(m.cursor, r.Path, m.rebaseItems)
		}
	case "stash_all":
		if len(m.repos) > 0 {
			m.statusMsg = "Stashing all dirty filtered repos..."
			filteredPaths := m.filteredPathSet()
			for i := range m.repos {
				if filteredPaths[m.repos[i].Path] && m.repos[i].IsDirty {
					m.repos[i].Stashing = true
				}
			}
			return m, m.stashAllCmd()
		}
	}

	return m, nil
}

func (m *Model) handleConfirmModalKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y", "enter":
		if m.confirmModalAction == "delete_branch_options" || m.confirmModalAction == "delete_branch_worktree" {
			return m, nil
		}
		action := m.confirmModalAction
		m.clearConfirmModal()
		return m.executeConfirmedAction(action)

	case "l", "L":
		if m.confirmModalAction == "delete_branch_options" {
			if len(m.branches) > 0 && m.branchCursor < len(m.branches) && !m.branches[m.branchCursor].IsLocal {
				return m, nil
			}
			m.clearConfirmModal()
			return m.executeConfirmedAction("delete_branch_local")
		}
		return m, nil

	case "r", "R":
		if m.confirmModalAction == "delete_branch_options" {
			if len(m.branches) > 0 && m.branchCursor < len(m.branches) && !m.branches[m.branchCursor].IsRemote {
				return m, nil
			}
			m.clearConfirmModal()
			return m.executeConfirmedAction("delete_branch_remote")
		}
		return m, nil

	case "w", "W":
		if m.confirmModalAction == "delete_branch_worktree" {
			m.clearConfirmModal()
			return m.executeConfirmedAction("delete_branch_worktree")
		}
		return m, nil

	case "n", "N", "esc":
		action := m.confirmModalAction
		m.clearConfirmModal()
		m.clearPendingActionValues()
		if (action == "commit" || action == "commit_amend") && m.activePanel == CommitWizardPanel {
			m.activePanel = RepoPanel
			m.commitStep = StepAddOption
			m.commitMode = CommitModeAll
			m.refreshViewports()
		}
		return m, nil
	}
	return m, nil
}

func (m *Model) handleEditorModalKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "up", "k":
		m.editorCursor = clamp(m.editorCursor-1, 0, max(len(m.availableEditors)-1, 0))
	case "down", "j":
		m.editorCursor = clamp(m.editorCursor+1, 0, max(len(m.availableEditors)-1, 0))
	case "ctrl+d", "pgdown":
		m.editorCursor = clamp(m.editorCursor+5, 0, max(len(m.availableEditors)-1, 0))
	case "ctrl+u", "pgup":
		m.editorCursor = clamp(m.editorCursor-5, 0, max(len(m.availableEditors)-1, 0))
	case "home":
		m.editorCursor = 0
	case "end":
		m.editorCursor = max(len(m.availableEditors)-1, 0)
	case "enter":
		m.closeOverlay(OverlayEditorPicker)
		target := m.pendingEditorTarget
		m.pendingEditorTarget = ""
		r := m.selectedRepo()
		if target == "" && r != nil {
			target = r.Path
		}
		if target != "" && len(m.availableEditors) > 0 {
			editor := m.availableEditors[m.editorCursor]
			return m, m.openEditorCmd(target, editor)
		}
	case "esc", "q":
		m.pendingEditorTarget = ""
		m.closeOverlay(OverlayEditorPicker)
	}
	return m, nil
}

func (m *Model) handleCommitWizardKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		m.clearCommandLogs()
		m.clearSelection()
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "esc":
		m.cancelSpecialModes()
		m.activePanel = RepoPanel
		m.refreshViewports()
		return m, nil
	case "?", "ctrl+p":
		m.previousPanel = m.activePanel
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()
	case "up", "k":
		if m.commitStep == StepAddOption {
			m.commitWizardCursor = clamp(m.commitWizardCursor-1, 0, 2)
		}
	case "down", "j":
		if m.commitStep == StepAddOption {
			m.commitWizardCursor = clamp(m.commitWizardCursor+1, 0, 2)
		}
	case "a", "A":
		if m.commitStep == StepAddOption && m.selectedRepo() != nil {
			return m.executeConfirmedAction("add_all_commit")
		}
	case "v", "V":
		if m.commitStep == StepAddOption && m.selectedRepo() != nil {
			return m.executeConfirmedAction("prepare_select_files")
		}
	case "m", "M":
		if m.commitStep == StepAddOption {
			if r := m.selectedRepo(); r != nil {
				m.statusMsg = "Loading last commit message..."
				return m, m.fetchLastCommitMessageCmd(r.Path)
			}
		}
	case "enter":
		if m.commitStep == StepAddOption && m.selectedRepo() != nil {
			switch m.commitWizardCursor {
			case 0:
				return m.executeConfirmedAction("add_all_commit")
			case 1:
				return m.executeConfirmedAction("prepare_select_files")
			case 2:
				m.statusMsg = "Loading last commit message..."
				return m, m.fetchLastCommitMessageCmd(m.selectedRepo().Path)
			}
		}
	}
	return m, nil
}

func (m *Model) handleConfigPanelKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		m.clearCommandLogs()
		m.clearSelection()
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "esc", ",":
		if m.previousPanel != 0 && m.previousPanel != ConfigPanel {
			m.activePanel = m.previousPanel
		} else {
			m.activePanel = RepoPanel
		}
		m.refreshViewports()
		return m, nil
	case "?", "ctrl+p":
		m.previousPanel = m.activePanel
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()
	case "up", "k":
		return m.handleCursorMove(-1)
	case "down", "j":
		return m.handleCursorMove(1)
	case "ctrl+d", "pgdown":
		return m.handleCursorMove(5)
	case "ctrl+u", "pgup":
		return m.handleCursorMove(-5)
	case "home":
		m.configCursor = 0
		m.refreshViewports()
		return m, nil
	case "end":
		m.configCursor = numConfigOptions - 1
		m.refreshViewports()
		return m, nil
	case "left", "h", "<":
		switch m.configCursor {
		case configPanelRatioIdx:
			m.leftPanelRatio = clampFloat(m.leftPanelRatio-resizeStep, minLeftPanelRatio, maxLeftPanelRatio)
			m.cfg.LeftPanelRatio = m.leftPanelRatio
			_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		case configRelativeNumberIdx:
			m.cfg.RelativeNumber = !m.cfg.RelativeNumber
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		case configThemeIdx:
			prevTheme := getPrevTheme(m.cfg.Theme)
			m.cfg.Theme = prevTheme
			ui.ApplyTheme(prevTheme)
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		}
	case "right", "l", ">":
		switch m.configCursor {
		case configPanelRatioIdx:
			m.leftPanelRatio = clampFloat(m.leftPanelRatio+resizeStep, minLeftPanelRatio, maxLeftPanelRatio)
			m.cfg.LeftPanelRatio = m.leftPanelRatio
			_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		case configRelativeNumberIdx:
			m.cfg.RelativeNumber = !m.cfg.RelativeNumber
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		case configThemeIdx:
			nextTheme := getNextTheme(m.cfg.Theme)
			m.cfg.Theme = nextTheme
			ui.ApplyTheme(nextTheme)
			m.refreshViewports()
			return m, saveConfigCmd(m.cfg)
		}
	case "enter", "space", " ":
		return m.handleEnterKey()
	}
	return m, nil
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func (m *Model) handleNormalKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	seq, absorbed := m.consumePending(msg)
	if absorbed {
		return m, nil
	}
	count := m.countOr(1)
	m.clearPending()

	if m.showConflicts() {
		switch {
		case seq == "enter":
			r := m.selectedRepo()
			if r != nil && len(m.conflictFiles) > 0 && m.conflictCursor < len(m.conflictFiles) {
				m.pushOverlay(OverlayConfirm)
				m.confirmModalTitle = fmt.Sprintf("Resolve '%s'?", m.conflictFiles[m.conflictCursor].Name)
				m.confirmModalDetail = "This will open the configured mergetool and take over the terminal."
				m.confirmModalAction = "resolve_conflict"
				return m, nil
			}
			return m, nil
		case seq == "esc":
			m.setDetailView(DetailLog)
			m.conflictFiles = nil
			m.activePanel = RepoPanel
			m.refreshViewports()
			return m, nil
		}
	}

	if m.showStashes() {
		switch {
		case matchesSeq(seq, keys.StashPop...):
			r := m.selectedRepo()
			if r != nil && len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
				m.pushOverlay(OverlayConfirm)
				m.confirmModalTitle = fmt.Sprintf("Pop stash@{%d}?", m.stashes[m.stashCursor].Index)
				m.confirmModalAction = "pop_stash"
				return m, nil
			}
			return m, nil
		case matchesSeq(seq, keys.StashApply...):
			r := m.selectedRepo()
			if r != nil && len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
				m.pushOverlay(OverlayConfirm)
				m.confirmModalTitle = fmt.Sprintf("Apply stash@{%d}?", m.stashes[m.stashCursor].Index)
				m.confirmModalAction = "apply_stash"
				return m, nil
			}
			return m, nil
		case matchesSeq(seq, keys.StashDrop...):
			r := m.selectedRepo()
			if r != nil && len(m.stashes) > 0 && m.stashCursor < len(m.stashes) {
				m.pushOverlay(OverlayConfirm)
				m.confirmModalTitle = fmt.Sprintf("Drop stash@{%d}?", m.stashes[m.stashCursor].Index)
				m.confirmModalAction = "drop_stash"
				return m, nil
			}
			return m, nil
		}
	}

	switch {
	case matchesSeq(seq, keys.Quit...):
		m.clearCommandLogs()
		m.clearSelection()
		if m.cancel != nil {
			m.cancel()
		}
		m.quitting = true
		return m, tea.Quit

	case matchesSeq(seq, keys.Help...) || matchesSeq(seq, keys.HelpAlt...):
		if m.showHelp() {
			m.closeOverlay(OverlayHelp)
			if m.previousPanel != 0 && m.previousPanel != HelpPanel {
				m.activePanel = m.previousPanel
			} else {
				m.activePanel = RepoPanel
			}
			m.helpSearchInput.Blur()
			m.helpSearchInput.Reset()
			return m, nil
		}
		m.previousPanel = m.activePanel
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()

	case matchesSeq(seq, keys.Panel1...):
		m.clearSelection()
		if m.showBranches() || m.showStashes() || m.showConflicts() {
			m.cancelSpecialModes()
		}
		m.activePanel = RepoPanel
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.Panel2...):
		m.clearSelection()
		return m.handleNumericPanel(1)

	case matchesSeq(seq, keys.Panel3...):
		m.clearSelection()
		if !m.showFiles() {
			r := m.selectedRepo()
			if r != nil {
				m.cancelSpecialModes()
				m.setDetailView(DetailFiles)
				m.fileCursor = 0
				m.activePanel = DiffPanel
				m.refreshViewports()
				return m, m.fetchFilesCmd(r.Path)
			}
		}
		return m.handleNumericPanel(2)

	case matchesSeq(seq, keys.Esc...):
		if m.activePanel == ConfigPanel {
			if m.previousPanel != 0 {
				m.activePanel = m.previousPanel
			} else {
				m.activePanel = RepoPanel
			}
			m.refreshViewports()
			return m, nil
		}
		if m.showStashes() && m.stashFilesFocus {
			m.stashFilesFocus = false
			m.stashFileCursor = 0
			m.stashFileScroll = 0
			m.currentDiff = ""
			m.diffViewport.SetContent("")
			m.refreshViewports()
			return m, nil
		}
		if m.searchQuery != "" && m.activePanel == RepoPanel {
			m.searchQuery = ""
			m.searchInput.Reset()
			m.syncCursorToFilter()
			_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			m.refreshViewports()
			return m, nil
		}
		if m.activePanel == CommandLogPanel {
			m.clearSelection()
			m.activePanel = m.previousPanel
			if m.activePanel == RepoPanel {
				m.setDetailView(DetailLog)
			}
			m.refreshViewports()
			return m, nil
		}
		if m.showFiles() || m.showBranches() || m.showStashes() || m.showConflicts() || m.inputMode() || m.activePanel == CommitWizardPanel {
			m.cancelSpecialModes()
			m.activePanel = RepoPanel
			m.refreshViewports()
			return m, nil
		}
		// From the detail panel with nothing special open, Esc still means
		// "go back", which is the repository list.
		if m.activePanel != RepoPanel {
			m.activePanel = RepoPanel
			m.refreshViewports()
			return m, nil
		}
		if m.selectionActive {
			m.clearSelection()
			m.refreshViewports()
			return m, nil
		}
		return m, nil

	case seq == "ctrl+ww":
		fallthrough
	case matchesSeq(seq, keys.Tab...):
		m.clearSelection()
		if m.activePanel == CommitWizardPanel {
			m.cancelSpecialModes()
			m.activePanel = RepoPanel
			m.refreshViewports()
			return m, nil
		}
		if m.showFiles() || (m.showStashes() && m.stashFilesFocus) {
			if m.activePanel == RepoPanel {
				m.activePanel = LogPanel
			} else if m.activePanel == LogPanel {
				m.activePanel = DiffPanel
			} else {
				m.activePanel = RepoPanel
			}
		} else {
			if m.activePanel == RepoPanel {
				m.activePanel = LogPanel
			} else {
				m.cancelSpecialModes()
				m.activePanel = RepoPanel
			}
		}
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.Left...):
		m.clearSelection()
		if m.activePanel == CommitWizardPanel {
			m.cancelSpecialModes()
		}
		if m.showFiles() && m.activePanel == DiffPanel {
			m.activePanel = LogPanel
		} else {
			m.activePanel = RepoPanel
			if m.showBranches() || m.showStashes() || m.showConflicts() {
				m.cancelSpecialModes()
			}
		}
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.Right...):
		m.clearSelection()
		if m.activePanel == CommitWizardPanel {
			m.cancelSpecialModes()
		}
		if m.showFiles() && m.activePanel == LogPanel {
			m.activePanel = DiffPanel
		} else {
			m.activePanel = LogPanel
		}
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.Palette...):
		return m.openPalette()

	case matchesSeq(seq, keys.NextDirty...):
		return m.jumpToAttention(1, count)

	case matchesSeq(seq, keys.PrevDirty...):
		return m.jumpToAttention(-1, count)

	case matchesSeq(seq, keys.JumpBack...):
		return m.jumpTo(-count)

	case matchesSeq(seq, keys.JumpForward...):
		return m.jumpTo(count)

	case matchesSeq(seq, keys.RepeatAction...):
		return m.repeatLastAction()

	case matchesSeq(seq, keys.HalfPageDown...):
		return m.handlePageDown(count)

	case matchesSeq(seq, keys.HalfPageUp...):
		return m.handlePageUp(count)

	case matchesSeq(seq, keys.Top...):
		return m.handleJumpTop()

	case matchesSeq(seq, keys.Bottom...):
		return m.handleJumpBottom()

	case matchesSeq(seq, keys.Up...):
		return m.handleCursorMove(-count)

	case matchesSeq(seq, keys.Down...):
		return m.handleCursorMove(count)

	case seq == "enter":
		return m.handleEnterKey()

	case matchesSeq(seq, keys.Space...):
		if m.showFiles() && len(m.files) > 0 && m.activePanel != DiffPanel {
			m.fileSelections[m.fileCursor] = !m.fileSelections[m.fileCursor]
			m.refreshFileViewport()
		}
		return m, nil

	case matchesSeq(seq, keys.SelectAll...) && ((m.showFiles() && m.activePanel != DiffPanel) || m.activePanel == CommitWizardPanel):
		return m.handleSelectAll()

	case matchesSeq(seq, keys.DeselectAll...) && m.showFiles() && m.activePanel != DiffPanel:
		m.fileSelections = make(map[int]bool)
		m.refreshFileViewport()
		return m, nil

	case matchesSeq(seq, keys.CreateBranch...) && m.activePanel == LogPanel && m.showBranches():
		r := m.selectedRepo()
		if r != nil {
			m.pushOverlay(OverlayInput)
			m.inputAction = "create_branch"
			m.commitInput.Reset()
			m.commitInput.Placeholder = "New branch name..."
			m.commitInput.Focus()
			m.statusMsg = "Enter new branch name..."
			return m, m.commitInput.Focus()
		}
		return m, nil

	case matchesSeq(seq, keys.DeleteBranch...) && m.activePanel == LogPanel && m.showBranches() && len(m.branches) > 0 && m.branchCursor < len(m.branches):
		b := m.branches[m.branchCursor]
		branch := b.Name
		m.pushOverlay(OverlayConfirm)
		if b.IsWorktree {
			m.confirmModalTitle = "Delete branch '" + branch + "' and its worktree?"
			m.confirmModalDetail = "Choose `w` to remove the worktree and delete the branch, or `esc` to cancel."
			m.confirmModalAction = "delete_branch_worktree"
		} else {
			m.confirmModalTitle = "Delete branch '" + branch + "'?"
			switch {
			case b.IsLocal && b.IsRemote:
				m.confirmModalDetail = "Choose `l` for the local branch or `r` for the remote branch."
			case b.IsLocal:
				m.confirmModalDetail = "Choose `l` to delete the local branch, or `esc` to cancel."
			case b.IsRemote:
				m.confirmModalDetail = "Choose `r` to delete the remote branch, or `esc` to cancel."
			default:
				m.confirmModalDetail = "Choose `l` for the local branch or `r` for the remote branch."
			}
			m.confirmModalAction = "delete_branch_options"
		}
		return m, nil

	case matchesSeq(seq, keys.Diff...):
		return m.toggleDiffViewer()

	case matchesSeq(seq, keys.Merge...):
		if m.showBranches() && len(m.branches) > 0 && m.branchCursor < len(m.branches) {
			r := m.selectedRepo()
			if r != nil && !r.Merging {
				branch := m.branches[m.branchCursor].Name
				return m.promptConfirm(
					"Merge '"+branch+"' into current branch?",
					"This will merge the selected branch into HEAD.",
					"merge",
				)
			}
		}
		return m, nil

	case matchesSeq(seq, keys.Branches...):
		r := m.selectedRepo()
		if r != nil {
			return m, m.fetchBranchesCmd(r.Path)
		}
		return m, nil

	case matchesSeq(seq, keys.ResolveConflicts...):
		r := m.selectedRepo()
		if r != nil {
			m.statusMsg = "Checking for merge conflicts..."
			return m, m.fetchConflictFilesCmd(r.Path)
		}
		return m, nil

	case matchesSeq(seq, keys.Rebase...):
		r := m.selectedRepo()
		if r != nil {
			m.cancelSpecialModes()
			m.setDetailView(DetailRebase)
			m.rebaseFetching = true
			m.activePanel = RebasePanel
			m.statusMsg = "Fetching commits for interactive rebase..."
			return m, m.fetchRebaseCommitsCmd(r.Path, 15)
		}
		return m, nil

	case matchesSeq(seq, keys.CommandLog...):
		if m.activePanel == CommandLogPanel {
			m.clearSelection()
			m.activePanel = m.previousPanel
		} else {
			m.clearSelection()
			m.previousPanel = m.activePanel
			m.activePanel = CommandLogPanel
			m.refreshLogViewport()
			m.logViewport.GotoBottom()
		}
		return m, nil

	case matchesSeq(seq, keys.Commit...):
		r := m.selectedRepo()
		if r != nil {
			if m.showFiles() {
				if selected := m.selectedFiles(); len(selected) > 0 {
					m.pendingCommitFiles = selected
					m.commitMode = CommitModeSelected
					m.commitStep = StepMessage
					m.setDetailView(DetailLog)
					return m, func() tea.Msg { return nextStepMsg{} }
				}
			}
			m.commitStep = StepAddOption
			m.commitMode = CommitModeAll
			m.commitWizardCursor = 0
			m.setDetailView(DetailLog)
			m.activePanel = CommitWizardPanel
			m.statusMsg = "Commit: [a] Add All, [v] Select Files, [m] Amend"
			return m, nil
		}
		return m, nil

	case matchesSeq(seq, keys.Files...) && m.activePanel == CommitWizardPanel && m.commitStep == StepAddOption:
		r := m.selectedRepo()
		if r != nil {
			return m.executeConfirmedAction("prepare_select_files")
		}
		return m, nil

	case matchesSeq(seq, keys.Stash...):
		r := m.selectedRepo()
		if r != nil {
			return m.promptConfirm("Stash all changes?", "This will save all current work into the stash.", "stash")
		}
		return m, nil

	case matchesSeq(seq, keys.BulkCheckout...):
		filtered := m.filteredRepos()
		if len(filtered) == 0 {
			m.statusMsg = "No repositories to checkout"
			return m, nil
		}
		m.pushOverlay(OverlayInput)
		m.inputAction = "checkout_all_branch"
		m.commitInput.Reset()
		m.commitInput.Placeholder = "Branch name (e.g. main)..."
		m.commitInput.Focus()
		m.statusMsg = "Enter branch name to checkout in " + fmt.Sprintf("%d", len(filtered)) + " repos..."
		return m, m.commitInput.Focus()

	case matchesSeq(seq, keys.BulkStash...):
		filtered := m.filteredRepos()
		dirtyCount := 0
		for _, r := range filtered {
			if r.IsDirty {
				dirtyCount++
			}
		}
		if dirtyCount == 0 {
			m.statusMsg = "No dirty repositories to stash"
			return m, nil
		}
		return m.promptConfirm(
			fmt.Sprintf("Stash changes in %d dirty repos?", dirtyCount),
			"Clean repositories will be skipped.",
			"stash_all",
		)

	case matchesSeq(seq, keys.StashList...):
		r := m.selectedRepo()
		if r != nil {
			m.statusMsg = "Fetching stashes..."
			return m, m.fetchStashesCmd(r.Path)
		}
		return m, nil

	case matchesSeq(seq, keys.Config...):
		if m.activePanel == ConfigPanel {
			if m.previousPanel != 0 {
				m.activePanel = m.previousPanel
			} else {
				m.activePanel = RepoPanel
			}
			m.refreshViewports()
			return m, nil
		}
		m.clearSelection()
		m.previousPanel = m.activePanel
		m.activePanel = ConfigPanel
		m.configCursor = 0
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.ExportLog...) && m.activePanel == CommandLogPanel:
		return m.promptConfirm(
			"Export command log?",
			"Writes monogit-command-log.txt with permissions 0600.",
			"export_log",
		)

	case matchesSeq(seq, keys.CherryPick...) && m.activePanel == LogPanel && !m.showFiles() && !m.showBranches() && !m.showStashes() && !m.showConflicts():
		r := m.selectedRepo()
		if r != nil {
			m.pushOverlay(OverlayInput)
			m.inputAction = "cherry_pick_hash"
			m.commitInput.Reset()
			m.commitInput.Placeholder = "Commit hash..."
			m.commitInput.Focus()
			m.statusMsg = "Enter commit hash to cherry-pick..."
			return m, m.commitInput.Focus()
		}
		return m, nil

	case matchesSeq(seq, keys.Revert...) && m.activePanel == LogPanel && !m.showFiles() && !m.showBranches() && !m.showStashes() && !m.showConflicts():
		r := m.selectedRepo()
		if r != nil {
			m.pushOverlay(OverlayInput)
			m.inputAction = "revert_hash"
			m.commitInput.Reset()
			m.commitInput.Placeholder = "Commit hash..."
			m.commitInput.Focus()
			m.statusMsg = "Enter commit hash to revert..."
			return m, m.commitInput.Focus()
		}
		return m, nil

	case matchesSeq(seq, keys.Discard...):
		if m.showFiles() && len(m.files) > 0 && m.fileCursor < len(m.files) {
			file := m.files[m.fileCursor]
			return m.promptConfirm("Discard changes in '"+file.Name+"'?", "This will restore the file from Git.", "discard")
		}
		return m, nil

	case matchesSeq(seq, keys.Undo...):
		r := m.selectedRepo()
		if r != nil && m.activePanel == LogPanel && m.detailView == DetailLog {
			return m.promptConfirm("Undo last commit?", "This will perform a soft reset of HEAD~1.", "undo")
		}
		return m, nil

	case seq == "i":
		r := m.selectedRepo()
		if r != nil && m.activePanel == LogPanel && m.detailView == DetailLog && m.cachedLastCommit != "" {
			fields := strings.Fields(m.cachedLastCommit)
			if len(fields) > 0 && fields[0] != "(no" {
				m.statusMsg = "Loading commit " + fields[0] + "..."
				return m, m.fetchCommitShowCmd(r.Path, fields[0])
			}
		}
		return m, nil

	case matchesSeq(seq, keys.Fetch...):
		r := m.selectedRepo()
		if r != nil && !r.Fetching {
			m.rememberRepeatable("fetch")
			m.statusMsg = "Fetching..."
			r.Fetching = true
			return m, m.fetchRepoCmd(m.cursor, r.Path)
		}
		return m, nil

	case matchesSeq(seq, keys.FetchAll...):
		if len(m.repos) > 0 {
			m.statusMsg = "Fetching all..."
			m.startBulkProgress("Fetching", len(m.repos))
			for i := range m.repos {
				m.repos[i].Fetching = true
			}
			return m, m.fetchAllCmd()
		}
		return m, nil

	case matchesSeq(seq, keys.Pull...):
		r := m.selectedRepo()
		if r != nil && !r.Pulling {
			return m.promptConfirm("Pull '"+r.Name+"'?", "This will merge remote changes into the working tree.", "pull")
		}
		return m, nil

	case matchesSeq(seq, keys.PullAll...):
		if len(m.repos) > 0 {
			return m.promptConfirm("Pull all repositories?", "Dirty repositories will be skipped.", "pull_all")
		}
		return m, nil

	case matchesSeq(seq, keys.Push...):
		r := m.selectedRepo()
		if r != nil {
			return m.promptConfirm(fmt.Sprintf("Push '%s' to remote?", r.Name), "This will send the current branch to the remote.", "push")
		}
		return m, nil

	case matchesSeq(seq, keys.PushAll...):
		if len(m.repos) > 0 {
			return m.promptConfirm("Push all repositories with pending commits?", "Only repositories ahead of their upstream will be pushed.", "push_all")
		}
		return m, nil

	case matchesSeq(seq, keys.Graph...):
		m.viewGraph = !m.viewGraph
		if r := m.selectedRepo(); r != nil {
			m.detailLoading = true
			m.refreshViewports()
			return m, m.refreshCachedRepoDetailCmd(m.cursor, r.Path)
		}
		m.refreshViewports()
		return m, nil

	case matchesSeq(seq, keys.CompactDiff...):
		if m.showFiles() && m.activePanel == DiffPanel {
			m.compactDiff = !m.compactDiff
			if m.compactDiff {
				r := m.selectedRepo()
				if r != nil && len(m.files) > 0 && m.fileCursor < len(m.files) {
					m.compactFetching = true
					return m, m.fetchCompactDiffCmd(r.Path, m.files[m.fileCursor])
				}
			} else {
				m.diffViewport.SetContent(m.renderBeautifiedDiff(m.currentDiff))
				m.diffViewport.GotoTop()
			}
			m.refreshViewports()
		}
		return m, nil

	case matchesSeq(seq, keys.OpenEditor...):
		r := m.selectedRepo()
		if r != nil {
			m.pendingEditorTarget = ""
			m.statusMsg = "Scanning for editors..."
			return m, m.scanEditorsCmd()
		}
		return m, nil

	case matchesSeq(seq, keys.OpenBrowser...):
		r := m.selectedRepo()
		if r != nil {
			m.statusMsg = "Opening in browser..."
			return m, m.openInBrowserCmd(r.Path)
		}
		return m, nil

	case matchesSeq(seq, keys.Tag...):
		r := m.selectedRepo()
		if r != nil {
			m.pushOverlay(OverlayInput)
			m.inputAction = "create_tag_version"
			m.commitInput.Reset()
			m.commitInput.Placeholder = "v1.0.0"
			m.commitInput.Focus()
			m.statusMsg = "Enter tag version..."
			return m, m.commitInput.Focus()
		}
		return m, nil

	case matchesSeq(seq, keys.ResizeLeft...):
		m.leftPanelRatio -= resizeStep
		if m.leftPanelRatio < minLeftPanelRatio {
			m.leftPanelRatio = minLeftPanelRatio
		}
		m.cfg.LeftPanelRatio = m.leftPanelRatio
		model, cmd := m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		return model, tea.Batch(cmd, saveConfigCmd(m.cfg))

	case matchesSeq(seq, keys.ResizeRight...):
		m.leftPanelRatio += resizeStep
		if m.leftPanelRatio > maxLeftPanelRatio {
			m.leftPanelRatio = maxLeftPanelRatio
		}
		m.cfg.LeftPanelRatio = m.leftPanelRatio
		model, cmd := m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		return model, tea.Batch(cmd, saveConfigCmd(m.cfg))

	case matchesSeq(seq, keys.StatusFilter...):
		return m.toggleStatusFilter()

	case matchesSeq(seq, keys.TagFilter...):
		return m.toggleTagFilter()

	case matchesSeq(seq, keys.TagAssign...):
		return m.toggleTagAssign()

	case matchesSeq(seq, keys.Search...):
		if !m.searchMode() {
			m.closeOverlay(OverlayTagAssign)
			m.tagEditorRepo = ""
			m.pushOverlay(OverlaySearch)
			m.activePanel = RepoPanel
			m.searchInput.Reset()
			if m.searchQuery != "" {
				m.searchInput.SetValue(m.searchQuery)
			}
			m.searchInput.Focus()
			_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
			m.refreshViewports()
			return m, m.searchInput.Focus()
		}

	case matchesSeq(seq, keys.Copy...):
		return m.copyCurrentSelection()

	case matchesSeq(seq, keys.Paste...):
		if m.inputMode() {
			return m.pasteClipboard()
		}
		return m, nil

	case matchesSeq(seq, keys.Files...):
		return m.toggleSelection()
	}

	return m, nil
}
var conventionalPrefixes = []string{
	"feat: ",
	"fix: ",
	"refactor: ",
	"docs: ",
	"test: ",
	"chore: ",
}

func (m *Model) cycleConventionalPrefix() {
	val := m.commitInput.Value()
	nextIdx := 0
	body := val
	for i, p := range conventionalPrefixes {
		if strings.HasPrefix(val, p) {
			nextIdx = (i + 1) % len(conventionalPrefixes)
			body = strings.TrimPrefix(val, p)
			break
		}
	}
	m.commitInput.SetValue(conventionalPrefixes[nextIdx] + body)
	m.commitInput.CursorEnd()
}

func (m *Model) handleInputKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if isMouse, _, _ := parseLeakedMouseSeq(msg.String()); isMouse {
		return m, nil
	}
	switch msg.String() {
	case "ctrl+v":
		return m.pasteClipboard()
	case "tab":
		if m.inputAction == "commit" || m.inputAction == "commit_amend" {
			m.cycleConventionalPrefix()
			return m, nil
		}
	case "esc":
		if m.inputAction == "new_tag" && m.tagAssignModal() {
			m.closeOverlay(OverlayInput)
			m.commitInput.Reset()
			m.commitInput.Placeholder = "Commit message..."
			m.statusMsg = ""
			return m, nil
		}
		action := m.inputAction
		m.closeOverlay(OverlayInput)
		m.commitInput.Reset()
		m.commitInput.Placeholder = "Commit message..."
		m.statusMsg = ""
		m.clearPendingActionValues()
		if (action == "commit" || action == "commit_amend") && m.activePanel == CommitWizardPanel {
			m.activePanel = RepoPanel
			m.commitStep = StepAddOption
			m.commitMode = CommitModeAll
			m.refreshViewports()
		}
		return m, nil
	case "enter":
		val := m.commitInput.Value()
		if strings.TrimSpace(val) == "" {
			m.statusMsg = "Input cannot be empty"
			return m, nil
		}
		if m.inputAction == "config_edit_merge_tool" {
			tool := strings.TrimSpace(val)
			if !config.IsValidToolName(tool) {
				m.statusMsg = "Invalid merge tool name (letters, digits, ., _, - only)"
				return m, nil
			}
			m.closeOverlay(OverlayInput)
			m.cfg.MergeTool = tool
			m.commitInput.Reset()
			m.statusMsg = "Merge tool updated"
			return m, saveConfigCmd(m.cfg)
		} else if m.inputAction == "config_edit_scan_excludes" {
			m.closeOverlay(OverlayInput)
			parts := strings.Split(val, ",")
			var cleanExcludes []string
			for _, part := range parts {
				trimmed := strings.TrimSpace(part)
				if trimmed != "" {
					cleanExcludes = append(cleanExcludes, trimmed)
				}
			}
			m.cfg.ScanExcludes = cleanExcludes
			m.commitInput.Reset()
			m.statusMsg = "Scan excludes updated"
			return m, saveConfigCmd(m.cfg)
		}
		r := m.selectedRepo()
		if r == nil {
			return m, nil
		}
		if m.inputAction == "diff_search" {
			m.closeOverlay(OverlayInput)
			m.diffSearchQuery = strings.TrimSpace(val)
			m.commitInput.Reset()
			m.commitInput.Placeholder = "Commit message..."
			m.jumpDiffSearch(1)
			return m, nil
		}
		if m.inputAction == "commit" {
			m.closeOverlay(OverlayInput)
			m.pendingCommitMessage = val
			m.commitInput.Reset()
			return m.promptConfirm("Commit changes?", "This will create a commit with the message you entered.", "commit")
		} else if m.inputAction == "commit_amend" {
			m.closeOverlay(OverlayInput)
			m.pendingCommitMessage = val
			m.commitInput.Reset()
			return m.promptConfirm("Amend last commit?", "This will rewrite HEAD with the updated message (git commit --amend).", "commit_amend")
		} else if m.inputAction == "pattern_stage" {
			m.closeOverlay(OverlayInput)
			m.pendingPattern = val
			m.commitInput.Reset()
			return m.promptConfirm("Stage by pattern?", "This will stage files that match the pattern.", "stage_pattern")
		} else if m.inputAction == "create_branch" {
			for _, b := range m.branches {
				if b.Name == val && b.IsLocal {
					m.statusMsg = "Branch '" + val + "' already exists locally!"
					return m, nil
				}
			}
			m.closeOverlay(OverlayInput)
			m.pendingBranchName = val
			m.commitInput.Reset()
			return m.promptConfirm("Create branch '"+val+"'?", "This will create a new local branch in Git.", "create_branch")
		} else if m.inputAction == "cherry_pick_hash" {
			if !isValidCommitHash(val) {
				m.statusMsg = "Invalid commit hash (must be 7-40 hex chars)"
				return m, nil
			}
			m.closeOverlay(OverlayInput)
			m.pendingCommitHash = val
			m.commitInput.Reset()
			return m.promptConfirm("Cherry-pick commit "+val+"?", "This will cherry-pick the selected commit.", "cherry_pick")
		} else if m.inputAction == "revert_hash" {
			if !isValidCommitHash(val) {
				m.statusMsg = "Invalid commit hash (must be 7-40 hex chars)"
				return m, nil
			}
			m.closeOverlay(OverlayInput)
			m.pendingCommitHash = val
			m.commitInput.Reset()
			return m.promptConfirm("Revert commit "+val+"?", "This will revert the selected commit.", "revert")
		} else if m.inputAction == "create_tag_version" {
			m.pendingTagVersion = val
			m.inputAction = "create_tag_message"
			m.commitInput.Reset()
			m.commitInput.Placeholder = "Tag message..."
			m.statusMsg = "Enter tag message..."
			return m, m.commitInput.Focus()
		} else if m.inputAction == "create_tag_message" {
			m.closeOverlay(OverlayInput)
			m.pendingTagMessage = val
			m.commitInput.Reset()
			return m.promptConfirm("Create and push tag '"+m.pendingTagVersion+"'?", "This will create an annotated tag and push it to origin.", "create_tag")
		} else if m.inputAction == "checkout_all_branch" {
			m.closeOverlay(OverlayInput)
			m.pendingBranchName = val
			m.commitInput.Reset()
			return m.promptConfirm("Checkout '"+val+"' in all filtered repos?", "This will switch branches in every visible repository.", "checkout_all")
		} else if m.inputAction == "new_tag" {
			m.closeOverlay(OverlayInput)
			m.commitInput.Reset()
			if m.repoHasTag(r.Path, val) {
				m.statusMsg = "Tag already assigned"
				return m, nil
			}
			m.statusMsg = ""
			return m, m.addTagToRepo(r.Path, val)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.commitInput, cmd = m.commitInput.Update(msg)
	return m, cmd
}

func (m *Model) handleSearchKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	str := msg.String()
	if isMouse, _, _ := parseLeakedMouseSeq(str); isMouse {
		return m, nil
	}

	switch str {
	case "esc":
		m.closeOverlay(OverlaySearch)
		m.searchInput.Reset()
		if m.searchQuery != "" {
			m.searchInput.SetValue(m.searchQuery)
		}
		m.syncCursorToFilter()
		_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		m.refreshViewports()
		return m, nil
	case "enter":
		m.searchQuery = strings.TrimSpace(m.searchInput.Value())
		m.searchInput.Reset()
		if m.searchQuery != "" {
			m.searchInput.SetValue(m.searchQuery)
		}
		m.closeOverlay(OverlaySearch)
		m.syncCursorToFilter()
		_, _ = m.handleResize(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		m.refreshViewports()
		return m, nil
	case "up", "ctrl+p":
		return m.handleCursorMove(-1)
	case "down", "ctrl+n":
		return m.handleCursorMove(1)
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	m.syncCursorToFilter()
	m.refreshViewports()
	return m, cmd
}

func (m *Model) handleRebaseKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(m.rebaseItems) == 0 {
		if msg.String() == "esc" {
			m.cancelSpecialModes()
			m.activePanel = RepoPanel
		}
		return m, nil
	}

	switch msg.String() {
	case "up", "k":
		m.rebaseCursor = clamp(m.rebaseCursor-1, 0, len(m.rebaseItems)-1)
	case "down", "j":
		m.rebaseCursor = clamp(m.rebaseCursor+1, 0, len(m.rebaseItems)-1)
	case "ctrl+d", "pgdown":
		m.rebaseCursor = clamp(m.rebaseCursor+5, 0, len(m.rebaseItems)-1)
	case "ctrl+u", "pgup":
		m.rebaseCursor = clamp(m.rebaseCursor-5, 0, len(m.rebaseItems)-1)
	case "home", "g":
		m.rebaseCursor = 0
	case "end", "G":
		m.rebaseCursor = len(m.rebaseItems) - 1
	case "?", "ctrl+p":
		m.previousPanel = m.activePanel
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()
	case "p", "P":
		m.rebaseItems[m.rebaseCursor].Action = "pick"
	case "s", "S":
		m.rebaseItems[m.rebaseCursor].Action = "squash"
	case "f", "F":
		m.rebaseItems[m.rebaseCursor].Action = "fixup"
	case "r", "R":
		m.rebaseItems[m.rebaseCursor].Action = "reword"
	case "d", "D":
		m.rebaseItems[m.rebaseCursor].Action = "drop"
	case "J", "shift+down", "ctrl+j", "+":
		idx := m.rebaseCursor
		if idx < len(m.rebaseItems)-1 {
			m.rebaseItems[idx], m.rebaseItems[idx+1] = m.rebaseItems[idx+1], m.rebaseItems[idx]
			m.rebaseCursor++
		}
	case "K", "shift+up", "ctrl+k", "-":
		idx := m.rebaseCursor
		if idx > 0 {
			m.rebaseItems[idx], m.rebaseItems[idx-1] = m.rebaseItems[idx-1], m.rebaseItems[idx]
			m.rebaseCursor--
		}
	case "enter":
		if r := m.selectedRepo(); r != nil {
			return m.promptConfirm(
				fmt.Sprintf("Rewrite the last %d commits of '%s'?", len(m.rebaseItems), r.Name),
				"Interactive rebase rewrites history and cannot be undone automatically.",
				"execute_rebase",
			)
		}
	case "esc":
		m.cancelSpecialModes()
		m.activePanel = RepoPanel
	}
	return m, nil
}

func parseLeakedMouseSeq(str string) (isMouse bool, wheelUp bool, wheelDown bool) {
	// Standalone fragments of CSI/SGR sequences or bracket leaks
	if str == "[" || str == "]" || str == "<" || str == ">" || str == ";" {
		return true, false, false
	}
	// Button 64 = wheel up (may be prefixed by \x1b[< or [< or <, or just 64;...M)
	if strings.Contains(str, "64;") && (strings.HasPrefix(str, "<") || strings.HasPrefix(str, "[<") || strings.HasSuffix(str, "M") || strings.HasSuffix(str, "m")) {
		return true, true, false
	}
	// Button 65 = wheel down
	if strings.Contains(str, "65;") && (strings.HasPrefix(str, "<") || strings.HasPrefix(str, "[<") || strings.HasSuffix(str, "M") || strings.HasSuffix(str, "m")) {
		return true, false, true
	}
	// Any other leaked mouse sequence or fragment
	if strings.HasPrefix(str, "[<") || strings.HasPrefix(str, "<") || (strings.Contains(str, ";") && (strings.HasSuffix(str, "M") || strings.HasSuffix(str, "m"))) {
		return true, false, false
	}
	return false, false, false
}

func isValidHelpSearchKey(msg tea.KeyMsg) bool {
	key := msg.Key()

	switch key.Code {
	case tea.KeyBackspace, tea.KeyDelete, tea.KeyLeft, tea.KeyRight, tea.KeySpace:
		return true
	}
	if key.Mod&tea.ModCtrl != 0 {
		// ctrl+w deletes the previous word; no other chord types into the box.
		return key.Code == 'w'
	}

	// Only printable single characters may be typed into the filter.
	runes := []rune(key.Text)
	if len(runes) != 1 {
		return false
	}
	r := runes[0]

	// Reject terminal control and escape-sequence fragments outright.
	if strings.ContainsRune("[]<>;~\\`^=", r) {
		return false
	}
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return strings.ContainsRune(" -_/+.:@", r)
}

func (m *Model) handleHelpKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	str := msg.String()

	// Intercept leaked SGR mouse sequences (e.g. when leading \x1b is split during rapid trackpad/mouse scroll)
	isMouse, wheelUp, wheelDown := parseLeakedMouseSeq(str)
	if isMouse {
		if wheelUp {
			m.helpViewport.ScrollUp(2)
		} else if wheelDown {
			m.helpViewport.ScrollDown(2)
		}
		return m, nil
	}

	switch str {
	case "ctrl+c":
		m.clearCommandLogs()
		m.clearSelection()
		m.quitting = true
		return m, tea.Quit

	case "esc":
		if m.helpSearchInput.Value() != "" {
			m.helpSearchInput.Reset()
			m.helpViewport.GotoTop()
			return m, nil
		}
		m.closeOverlay(OverlayHelp)
		m.helpSearchInput.Blur()
		if m.previousPanel != 0 && m.previousPanel != HelpPanel {
			m.activePanel = m.previousPanel
		} else {
			m.activePanel = RepoPanel
		}
		m.refreshViewports()
		return m, nil

	case "?", "ctrl+p":
		m.closeOverlay(OverlayHelp)
		m.helpSearchInput.Reset()
		m.helpSearchInput.Blur()
		if m.previousPanel != 0 && m.previousPanel != HelpPanel {
			m.activePanel = m.previousPanel
		} else {
			m.activePanel = RepoPanel
		}
		m.refreshViewports()
		return m, nil

	case "enter":
		return m, nil

	case "up":
		m.helpViewport.ScrollUp(2)
		return m, nil

	case "down":
		m.helpViewport.ScrollDown(2)
		return m, nil

	case "pgup":
		m.helpViewport.ScrollUp(6)
		return m, nil

	case "pgdown":
		m.helpViewport.ScrollDown(6)
		return m, nil

	case "ctrl+u":
		if m.helpSearchInput.Value() != "" {
			m.helpSearchInput.Reset()
			m.helpViewport.GotoTop()
			return m, nil
		}
		m.helpViewport.ScrollUp(6)
		return m, nil

	case "ctrl+d":
		m.helpViewport.ScrollDown(6)
		return m, nil

	case "home":
		m.helpViewport.GotoTop()
		return m, nil

	case "end":
		m.helpViewport.GotoBottom()
		return m, nil
	}

	if !isValidHelpSearchKey(msg) {
		return m, nil
	}

	oldVal := m.helpSearchInput.Value()
	var cmd tea.Cmd
	m.helpSearchInput, cmd = m.helpSearchInput.Update(msg)
	if m.helpSearchInput.Value() != oldVal {
		m.helpViewport.GotoTop()
	}
	return m, cmd
}
