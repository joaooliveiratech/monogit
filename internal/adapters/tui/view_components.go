package tui

import (
	"fmt"
	"hash/fnv"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

func (m *Model) currentModeBadge() string {
	switch {
	case m.searchMode():
		return lipgloss.NewStyle().Background(ui.ColorOrange).Foreground(ui.ColorBg).Bold(true).Render(" SEARCH ")
	case m.showConflicts():
		return lipgloss.NewStyle().Background(ui.ColorError).Foreground(ui.ColorBg).Bold(true).Render(" CONFLICTS ")
	case m.showRebase():
		return lipgloss.NewStyle().Background(ui.ColorWarning).Foreground(ui.ColorBg).Bold(true).Render(" REBASE ")
	case m.showBranches():
		return lipgloss.NewStyle().Background(ui.ColorCyan).Foreground(ui.ColorBg).Bold(true).Render(" BRANCHES ")
	case m.showFiles():
		if m.activePanel == DiffPanel {
			return lipgloss.NewStyle().Background(ui.ColorAccent).Foreground(ui.ColorBg).Bold(true).Render(" DIFF ")
		}
		return lipgloss.NewStyle().Background(ui.ColorSuccess).Foreground(ui.ColorBg).Bold(true).Render(" FILES ")
	case m.showStashes():
		return lipgloss.NewStyle().Background(ui.ColorIndigo).Foreground(ui.ColorBg).Bold(true).Render(" STASH ")
	case m.activePanel == ConfigPanel:
		return lipgloss.NewStyle().Background(ui.ColorAmber).Foreground(ui.ColorBg).Bold(true).Render(" CONFIG ")
	case m.activePanel == CommandLogPanel:
		return lipgloss.NewStyle().Background(ui.ColorCyan).Foreground(ui.ColorBg).Bold(true).Render(" LOGS ")
	default:
		return ""
	}
}

func (m *Model) renderHeader() string {
	var brand string
	mode := m.currentModeBadge()
	switch {
	case m.width < 35:
		brand = ui.BrandMonoStyle.Render("MG")
	case m.width < 70 || mode == "":
		brand = renderBrandWordmark(true)
	default:
		brand = mode + " " + renderBrandWordmark(true)
	}

	healthSummary := m.renderWorkspaceHealth()

	loading := ""
	if m.isBusy() {
		if m.width >= 40 {
			loading = ui.SpinnerStyle.Render(m.spinnerView() + " " + m.busyLabel())
		} else {
			loading = ui.SpinnerStyle.Render(m.spinnerView())
		}
	}

	sep := ui.SubtleStyle.Render(" │ ")
	leftHeader := " " + brand + sep + healthSummary
	if loading != "" {
		leftHeader += "  " + loading
	}

	rightHeader := ""
	if m.statusMsg != "" {
		rightHeader = m.renderHeaderStatusBar() + " "
	}

	headerLine := renderHeaderBetween(leftHeader, rightHeader, m.width)

	border := lipgloss.NewStyle().
		Foreground(ui.ColorBorder).
		Render(strings.Repeat("─", m.width))

	return headerLine + "\n" + border
}

func renderHeaderBetween(left, right string, totalWidth int) string {
	if totalWidth <= 0 {
		return ""
	}
	leftW := lipgloss.Width(left)
	if leftW > totalWidth {
		left = ansi.Truncate(left, totalWidth, "…")
		return left
	}
	if right == "" {
		return left
	}
	rightW := lipgloss.Width(right)
	spaces := totalWidth - leftW - rightW
	if spaces < 2 {
		maxRightW := totalWidth - leftW - 2
		if maxRightW > 6 {
			right = ansi.Truncate(right, maxRightW, "…")
			rightW = lipgloss.Width(right)
			spaces = totalWidth - leftW - rightW
		} else {
			return left
		}
	}
	if spaces < 0 {
		spaces = 0
	}
	return left + strings.Repeat(" ", spaces) + right
}

func (m *Model) renderWorkspaceHealth() string {
	total := len(m.repos)
	if total == 0 {
		return ui.SubtleStyle.Render("● No repos")
	}

	if !m.healthCache.valid || m.healthCache.total != total {
		var cleanCount, dirtyCount, aheadCount, behindCount, conflictCount int
		for _, r := range m.repos {
			if r.HasConflicts {
				conflictCount++
			}
			if r.IsDirty {
				dirtyCount++
			}
			if r.Ahead > 0 {
				aheadCount++
			}
			if r.Behind > 0 {
				behindCount++
			}
			if !r.IsDirty && r.Ahead == 0 && r.Behind == 0 && !r.HasConflicts {
				cleanCount++
			}
		}
		m.healthCache = workspaceHealthStats{
			total:     total,
			clean:     cleanCount,
			dirty:     dirtyCount,
			ahead:     aheadCount,
			behind:    behindCount,
			conflicts: conflictCount,
			valid:     true,
		}
	}

	cleanCount := m.healthCache.clean
	dirtyCount := m.healthCache.dirty
	aheadCount := m.healthCache.ahead
	behindCount := m.healthCache.behind
	conflictCount := m.healthCache.conflicts

	var parts []string
	filtered := len(m.filteredRepos())
	dot := ui.SubtleStyle.Render("●")
	sep := ui.SubtleStyle.Render(" · ")

	if m.searchFilterQuery() != "" || len(m.tagFilter) > 0 || m.statusFilter != FilterAll {
		parts = append(parts, fmt.Sprintf("%s %d/%d repos", dot, filtered, total))
	} else {
		parts = append(parts, fmt.Sprintf("%s %d repos", dot, total))
	}

	if cleanCount > 0 {
		parts = append(parts, ui.CleanStyle.Render(fmt.Sprintf("%s %d clean", ui.IconClean, cleanCount)))
	}
	if behindCount > 0 {
		parts = append(parts, ui.BehindStyle.Render(fmt.Sprintf("%s %d behind", ui.IconBehind, behindCount)))
	}
	if aheadCount > 0 {
		parts = append(parts, ui.AheadStyle.Render(fmt.Sprintf("%s %d ahead", ui.IconAhead, aheadCount)))
	}
	if dirtyCount > 0 {
		parts = append(parts, ui.DirtyStyle.Render(fmt.Sprintf("%s %d dirty", ui.IconDirty, dirtyCount)))
	}
	if conflictCount > 0 {
		if conflictCount == 1 {
			parts = append(parts, ui.ErrorStyle.Render("! 1 conflict"))
		} else {
			parts = append(parts, ui.ErrorStyle.Render(fmt.Sprintf("! %d conflicts", conflictCount)))
		}
	}

	return strings.Join(parts, sep)
}

func (m *Model) renderHeaderStatusBar() string {
	if m.statusMsg == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(m.statusMsg, "✓"):
		return ui.CleanStyle.Render(m.statusMsg)
	case strings.HasPrefix(m.statusMsg, "✗") || strings.HasPrefix(m.statusMsg, "Error"):
		return ui.ErrorStyle.Render(m.statusMsg)
	case strings.HasPrefix(m.statusMsg, "⚠") || strings.HasPrefix(m.statusMsg, "Warn"):
		return ui.WarningStyle.Render(m.statusMsg)
	default:
		return ui.ValueStyle.Render(m.statusMsg)
	}
}

func (m *Model) renderFooter() string {
	sep := ui.SubtleStyle.Render(" • ")
	var parts []string
	switch {
	case m.showConfirmModal():
		parts = []string{
			m.fmtKey("y", "yes"),
			m.fmtKey("n", "no"),
			m.fmtKey("esc", "cancel"),
		}
	case m.showHelp():
		parts = []string{
			m.fmtKey("jk", "scroll"),
			m.fmtKey("esc", "close"),
		}
	case m.filterModal():
		parts = []string{
			m.fmtKey("↑↓", "navigate"),
			m.fmtKey("enter", "select"),
			m.fmtKey("esc", "cancel"),
		}
	case m.tagFilterModal():
		parts = []string{
			m.fmtKey("↑↓", "navigate"),
			m.fmtKey("space", "toggle"),
			m.fmtKey("enter", "apply"),
			m.fmtKey("esc", "cancel"),
		}
	case m.tagAssignModal():
		parts = []string{
			m.fmtKey("↑↓", "navigate"),
			m.fmtKey(altKeys("space", "enter"), "add/new"),
			m.fmtKey("d", "delete"),
			m.fmtKey("esc", "close"),
		}
	case m.paletteOpen():
		parts = []string{
			m.fmtKey("enter", "run"),
			m.fmtKey("tab", "complete"),
			m.fmtKey("↑↓", "navigate"),
			m.fmtKey("esc", "cancel"),
		}
	case m.searchMode():
		parts = []string{
			m.fmtKey("esc", "cancel"),
			m.fmtKey("enter", "apply"),
			m.fmtKey("↑↓", "navigate"),
		}
	case m.activePanel == CommandLogPanel:
		parts = []string{
			m.fmtKey("jk", "scroll"),
			m.fmtKey("E", "export"),
			m.fmtKey(altKeys("v", "y"), "select/copy"),
			m.fmtKey("esc", "back"),
			m.fmtKey("ctrl+w 1", "repos"),
		}
	case m.activePanel == CommitWizardPanel:
		switch m.commitStep {
		case StepAddOption:
			parts = []string{
				m.fmtKey("a", "add all"),
				m.fmtKey("v", "select files"),
				m.fmtKey("m", "amend"),
				m.fmtKey("↑↓", "nav"),
				m.fmtKey("enter", "choose"),
				m.fmtKey("esc", "cancel"),
			}
		case StepSelectFiles:
			parts = []string{
				m.fmtKey("space", "toggle"),
				m.fmtKey("enter", "done"),
				m.fmtKey("x", "discard"),
				m.fmtKey("esc", "back"),
			}
		case StepMessage:
			parts = []string{
				m.fmtKey("enter", "commit"),
				m.fmtKey("tab", "prefix"),
				m.fmtKey("esc", "cancel"),
			}
		}
	case m.showFiles():
		if m.activePanel == DiffPanel {
			parts = []string{
				m.fmtKey("jk", "scroll"),
				m.fmtKey("ctrl+d/u", "page"),
				m.fmtKey("y", "copy"),
				m.fmtKey("C", "compact"),
				m.fmtKey(altKeys("tab", "ctrl+w 2"), "files"),
				m.fmtKey("ctrl+w 1", "repos"),
			}
		} else {
			parts = []string{
				m.fmtKey("jk", "nav"),
				m.fmtKey("space", "select"),
				m.fmtKey("enter", "done"),
				m.fmtKey("x", "discard"),
				m.fmtKey(altKeys("tab", "ctrl+w 3"), "diff"),
				m.fmtKey(altKeys("a", "n"), "all | none"),
				m.fmtKey(altKeys("v", "y"), "select/copy"),
				m.fmtKey("ctrl+d/u", "page"),
			}
		}
	case m.showBranches():
		parts = []string{
			m.fmtKey("jk", "nav"),
			m.fmtKey("ctrl+d/u", "page"),
			m.fmtKey("enter", "checkout"),
			m.fmtKey("M", "merge"),
			m.fmtKey("n", "new"),
			m.fmtKey("d", "delete"),
			m.fmtKey(altKeys("h", "esc"), "back"),
		}
	case m.showStashes():
		if m.stashFilesFocus {
			parts = []string{
				m.fmtKey("jk", "file"),
				m.fmtKey("y", "copy"),
				m.fmtKey("esc", "back to stashes"),
			}
			break
		}
		parts = []string{
			m.fmtKey("jk", "nav"),
			m.fmtKey("enter", "files"),
			m.fmtKey("p", "pop"),
			m.fmtKey("a", "apply"),
			m.fmtKey("d", "drop"),
			m.fmtKey(altKeys("h", "esc"), "back"),
		}
	case m.showDiff():
		viewLabel := "split"
		if m.splitDiff {
			viewLabel = "unified"
		}
		wrapLabel := "wrap"
		if m.diffWrap {
			wrapLabel = "nowrap"
		}
		zoomLabel := "zoom"
		if m.diffHideFiles {
			zoomLabel = "files"
		}
		parts = []string{
			m.fmtKey("jk", "file"),
			m.fmtKey("J/K", "hunk"),
			m.fmtKey("space", "stage"),
			m.fmtKey("v", viewLabel),
			m.fmtKey("esc", "close"),
			m.fmtKey("x", "discard"),
			m.fmtKey("e", "edit"),
			m.fmtKey("w", wrapLabel),
			m.fmtKey("z", zoomLabel),
			m.fmtKey("ctrl+d/u", "scroll"),
		}
		if !m.diffWrap {
			parts = append(parts, m.fmtKey("h/l", "pan"))
		}
	case m.showConflicts():
		parts = []string{
			m.fmtKey("jk", "nav"),
			m.fmtKey("enter", "resolve"),
			m.fmtKey(altKeys("h", "esc"), "back"),
		}
	case m.activePanel == ConfigPanel:
		parts = []string{
			m.fmtKey("↑↓/jk", "navigate"),
			m.fmtKey("enter", "select/edit"),
			m.fmtKey("esc/,", "close"),
		}
	case m.showRebase():
		parts = []string{
			m.fmtKey("jk", "nav"),
			m.fmtKey("p/s/f/r/d", "action"),
			m.fmtKey("J/K", "reorder"),
			m.fmtKey("enter", "rebase"),
			m.fmtKey("esc", "cancel"),
		}
	case m.activePanel == RepoPanel:
		parts = []string{
			m.fmtKey("jk", "nav"),
			m.fmtKey(altKeys("enter", "l"), "details"),
			m.fmtKey("d", "diff"),
			m.fmtKey(":", "commands"),
			m.fmtKey("c", "commit"),
			m.fmtKey("f", "fetch"),
			m.fmtKey("b", "branches"),
			m.fmtKey("p/u", "pull/push"),
			m.fmtKey("}", "next dirty"),
		}
	default:
		parts = []string{
			m.fmtKey("jk", "scroll"),
			m.fmtKey("enter", "files"),
			m.fmtKey("d", "diff"),
			m.fmtKey("y", "copy hash"),
			m.fmtKey("gl", "graph"),
			m.fmtKey("z", "undo commit"),
			m.fmtKey(altKeys("h", "esc"), "back"),
		}
	}

	return m.renderResponsiveFooter(parts, sep)
}

func (m *Model) renderResponsiveFooter(parts []string, sep string) string {
	version := ui.SubtleStyle.Render(fmt.Sprintf("MonoGit %s", Version))
	help := m.fmtKey("?", "help")
	fixedRight := help + "  " + version

	contentWidth := m.width - 2
	if contentWidth < 10 {
		contentWidth = 10
	}

	rendered := strings.Join(parts, sep)
	maxLeftWidth := contentWidth - lipgloss.Width(fixedRight) - 1

	for len(parts) > 0 && lipgloss.Width(rendered) > maxLeftWidth {
		parts = parts[:len(parts)-1]
		rendered = strings.Join(parts, sep)
	}

	left := rendered
	spacerLen := contentWidth - lipgloss.Width(left) - lipgloss.Width(fixedRight)
	if spacerLen < 0 {
		spacerLen = 0
	}
	spacer := strings.Repeat(" ", spacerLen)

	footerText := " " + left + spacer + fixedRight
	if footerWidth := lipgloss.Width(footerText); footerWidth < contentWidth+1 {
		footerText += strings.Repeat(" ", contentWidth+1-footerWidth)
	}

	return ui.FooterStyle.Padding(0, 0).Render(footerText)
}

func (m *Model) fmtKey(k, action string) string {
	return ui.FooterKeyStyle.Render(k) + " " + ui.FooterActionStyle.Render(action)
}

func altKeys(keys ...string) string {
	return strings.Join(keys, " | ")
}

// joinFooterKeys joins formatted key hints with the standard " • " separator.
func (m *Model) joinFooterKeys(parts ...string) string {
	sep := ui.SubtleStyle.Render(" • ")
	return strings.Join(parts, sep)
}

// busyLabel returns a short contextual label for the spinner in the header.
func (m *Model) busyLabel() string {
	if m.scanning {
		return "Scanning…"
	}
	if m.bulkTotal > 0 && m.bulkOpLabel != "" && m.bulkProgress != nil {
		done := min(int(m.bulkProgress.Load()), m.bulkTotal)
		return fmt.Sprintf("%s %d/%d…", m.bulkOpLabel, done, m.bulkTotal)
	}
	if m.diffFetching || m.compactFetching {
		return "Loading diff…"
	}
	for _, r := range m.repos {
		if r.Fetching {
			return "Fetching…"
		}
		if r.Pulling {
			return "Pulling…"
		}
		if r.Pushing {
			return "Pushing…"
		}
		if r.Committing {
			return "Committing…"
		}
		if r.Stashing {
			return "Stashing…"
		}
		if r.Tagging {
			return "Tagging…"
		}
		if r.CheckingOut {
			return "Checking out…"
		}
		if r.Merging {
			return "Merging…"
		}
	}
	return "Loading…"
}

func (m *Model) isDestructiveConfirmAction() bool {
	switch m.confirmModalAction {
	case "discard", "drop_stash", "undo", "execute_rebase",
		"delete_branch_local", "delete_branch_remote", "delete_branch_worktree",
		"delete_branch_options", "delete_repo_tag":
		return true
	}
	return false
}

func (m *Model) isBulkConfirmAction() bool {
	switch m.confirmModalAction {
	case "pull_all", "push_all", "stash_all", "checkout_all":
		return true
	}
	return false
}

func (m *Model) confirmModalAccent() color.Color {
	if m.isDestructiveConfirmAction() {
		return ui.ColorError
	}
	if m.isBulkConfirmAction() {
		return ui.ColorWarning
	}
	return ui.ColorHighlight
}

func (m *Model) renderConfirmationModal() string {
	wrapW := 56
	if maxW := m.width - 12; maxW > 20 && maxW < wrapW {
		wrapW = maxW
	}

	titleLines := wrapPlainText(m.confirmModalTitle, wrapW)
	content := ui.ValueStyle.Bold(true).Render(strings.Join(titleLines, "\n"))
	if m.confirmModalDetail != "" {
		detailLines := wrapPlainText(m.confirmModalDetail, wrapW)
		content += "\n\n" + ui.SubtleStyle.Render(strings.Join(detailLines, "\n"))
	}

	options := m.joinFooterKeys(
		m.fmtKey("y", "Yes"),
		m.fmtKey("n", "No"),
	)

	switch m.confirmModalAction {
	case "delete_branch_options":
		var opts []string
		if m.branchCursor >= 0 && m.branchCursor < len(m.branches) {
			b := m.branches[m.branchCursor]
			if b.IsLocal {
				opts = append(opts, m.fmtKey("l", "Local"))
			}
			if b.IsRemote {
				opts = append(opts, m.fmtKey("r", "Remote"))
			}
		}
		opts = append(opts, m.fmtKey("esc", "Cancel"))
		options = m.joinFooterKeys(opts...)
	case "delete_branch_worktree":
		options = m.joinFooterKeys(
			m.fmtKey("w", "Remove & Delete"),
			m.fmtKey("esc", "Cancel"),
		)
	}

	var heading string
	switch {
	case m.isDestructiveConfirmAction():
		heading = lipgloss.NewStyle().Foreground(ui.ColorError).Bold(true).Render("⚠ Confirm Destructive Action")
	case m.isBulkConfirmAction():
		heading = lipgloss.NewStyle().Foreground(ui.ColorWarning).Bold(true).Render("⚡ Confirm Bulk Action")
	default:
		heading = ui.ModalTitleStyle.Render("Confirmation")
	}

	return lipgloss.JoinVertical(lipgloss.Center,
		heading,
		"",
		content,
		"",
		options,
	)
}

func (m *Model) renderInputModal() string {
	title := " Input "
	switch m.inputAction {
	case "create_branch":
		title = " Create Branch "
	case "pattern_stage":
		title = " Stage by Pattern "
	case "create_tag_version":
		title = " Tag Version "
	case "create_tag_message":
		title = " Tag Message "
	case "new_tag":
		title = " New Tag "
	case "commit":
		title = " Commit Message "
	case "commit_amend":
		title = " Amend Commit Message "
	case "diff_search":
		title = " Search Diff "
	case "cherry_pick_hash":
		title = " Cherry-Pick Commit "
	case "revert_hash":
		title = " Revert Commit "
	case "checkout_all_branch":
		title = " Bulk Checkout Branch "
	case "config_edit_merge_tool":
		title = " Merge Tool Command "
	case "config_edit_scan_excludes":
		title = " Scan Exclude Folders "
	}

	input := m.commitInput
	inputW := commitInputWidth
	if maxW := m.width - 14; maxW > 16 && maxW < inputW {
		inputW = maxW
	}
	input.SetWidth(inputW)

	subtitle := ui.SubtleStyle.Render(m.statusMsg)
	lowerMsg := strings.ToLower(m.statusMsg)
	if strings.Contains(lowerMsg, "invalid") || strings.Contains(lowerMsg, "cannot") || strings.Contains(lowerMsg, "already exists") || strings.Contains(lowerMsg, "error") {
		subtitle = ui.ErrorStyle.Render("✗ " + m.statusMsg)
	}

	footerParts := []string{
		m.fmtKey("enter", "confirm"),
	}
	if m.inputAction == "commit" || m.inputAction == "commit_amend" {
		footerParts = append(footerParts, m.fmtKey("tab", "prefix"))
	}
	footerParts = append(footerParts,
		m.fmtKey("ctrl+v", "paste"),
		m.fmtKey("esc", "cancel"),
	)

	return lipgloss.JoinVertical(lipgloss.Center,
		ui.ModalTitleStyle.Render(title),
		"",
		subtitle,
		"",
		ui.InputStyle.Render(input.View()),
		"",
		m.joinFooterKeys(footerParts...),
	)
}

func (m *Model) renderSearchSection(width int) string {
	inputWidth := width - 4
	if inputWidth < 10 {
		inputWidth = 10
	}
	searchInput := m.searchInput
	searchInput.SetWidth(inputWidth)
	accent := ui.ColorMono
	if m.searchMode() {
		accent = ui.ColorGit
	}

	label := lipgloss.NewStyle().
		Foreground(accent).
		Bold(true).
		Render(" Search ")
	searchStyle := ui.InputStyle.BorderForeground(accent).Width(inputWidth)
	if m.searchMode() {
		searchStyle = searchStyle.Bold(true)
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		label,
		searchStyle.Render(searchInput.View()),
	)
}

func (m *Model) renderEditorModal() string {
	maxVisible := m.height - 12
	if maxVisible < 4 {
		maxVisible = 4
	}
	if maxVisible > 14 {
		maxVisible = 14
	}

	m.editorScroll = keepCursorVisible(m.editorScroll, m.editorCursor, maxVisible, len(m.availableEditors))
	end := min(m.editorScroll+maxVisible, len(m.availableEditors))
	hasBar := len(m.availableEditors) > maxVisible

	maxRowW := 38
	for _, ed := range m.availableEditors {
		if w := lipgloss.Width(ed) + 4; w > maxRowW {
			maxRowW = w
		}
	}
	if maxRowW > 60 {
		maxRowW = 60
	}

	lines := make([]string, 0, end-m.editorScroll)
	for i := m.editorScroll; i < end; i++ {
		ed := truncateRunes(m.availableEditors[i], maxRowW-4)
		if i == m.editorCursor {
			row := lipgloss.NewStyle().
				Background(ui.ColorHighlight).
				Foreground(ui.ColorBg).
				Bold(true).
				Width(maxRowW).
				Render("▶ " + ed)
			lines = append(lines, row)
		} else {
			lines = append(lines, "  "+lipgloss.NewStyle().Foreground(ui.ColorFg).Render(ed))
		}
	}

	var listBody string
	if hasBar {
		listBody = renderScrollbarLines(lines, m.editorScroll, maxVisible, len(m.availableEditors), maxRowW, true)
	} else {
		listBody = strings.Join(lines, "\n")
	}

	title := fmt.Sprintf(" Select Editor (%d) ", len(m.availableEditors))
	return lipgloss.JoinVertical(lipgloss.Center,
		ui.ModalTitleStyle.Render(title),
		"",
		listBody,
		"",
		m.joinFooterKeys(
			m.fmtKey("↑↓", "navigate"),
			m.fmtKey("enter", "open"),
			m.fmtKey("esc", "cancel"),
		),
	)
}

func (m *Model) tagColor(tag string) color.Color {
	h := fnv.New32a()
	h.Write([]byte(tag))
	idx := int(h.Sum32()) % len(ui.GraphColors)
	return ui.GraphColors[idx]
}

func truncateRunes(value string, max int) string {
	if max <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= max {
		return value
	}
	ellipsis := "…"
	ellipsisW := lipgloss.Width(ellipsis)
	limit := max - ellipsisW
	if limit <= 0 {
		return ellipsis
	}
	var b strings.Builder
	b.Grow(len(value))
	accumW := 0
	for _, r := range value {
		rw := runeDisplayWidth(r)
		if accumW+rw > limit {
			break
		}
		b.WriteRune(r)
		accumW += rw
	}
	return b.String() + ellipsis
}

func (m *Model) renderTagBadge(tag string) string {
	return lipgloss.NewStyle().
		Background(m.tagColor(tag)).
		Foreground(ui.ColorBg).
		Bold(true).
		Padding(0, 1).
		Render(truncateRunes(tag, maxTagLabelWidth))
}

func wrapPlainText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	if text == "" {
		return []string{""}
	}

	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}

		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}

		current := words[0]
		for _, word := range words[1:] {
			candidate := current + " " + word
			if lipgloss.Width(candidate) <= width {
				current = candidate
				continue
			}

			lines = append(lines, current)
			if lipgloss.Width(word) <= width {
				current = word
				continue
			}

			runes := []rune(word)
			for len(runes) > width {
				lines = append(lines, string(runes[:width]))
				runes = runes[width:]
			}
			current = string(runes)
		}
		lines = append(lines, current)
	}
	return lines
}

func (m *Model) clampModalSize(widthOffset, minWidth, heightOffset, minHeight int) (int, int) {
	w := m.width - widthOffset
	if w < minWidth {
		w = minWidth
	}
	if w > m.width {
		w = m.width
	}
	h := m.height - heightOffset
	if h < minHeight {
		h = minHeight
	}
	if h > m.height {
		h = m.height
	}
	return w, h
}

func (m *Model) renderModalShell(title, body, footer string) string {
	content := lipgloss.JoinVertical(lipgloss.Left,
		ui.ModalTitleStyle.Render(" "+title+" "),
		"",
		body,
	)
	if footer != "" {
		content = lipgloss.JoinVertical(lipgloss.Left,
			content,
			"",
			ui.ModalFooterStyle.Render(footer),
		)
	}

	panel := ui.ActivePanelStyle.
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ui.ColorHighlight).
		Width(m.modalWidthForContent(content)).
		Padding(1, 2)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, panel.Render(content))
}

func (m *Model) renderFilterModal(width, height int) string {
	type filterCategory struct {
		label  string
		filter StatusFilterType
		count  int
	}

	var dirtyCount, behindCount, aheadCount, conflictCount, taggedCount int
	for _, r := range m.repos {
		if r.IsDirty {
			dirtyCount++
		}
		if r.Behind > 0 {
			behindCount++
		}
		if r.Ahead > 0 {
			aheadCount++
		}
		if r.HasConflicts {
			conflictCount++
		}
		if len(r.Tags) > 0 {
			taggedCount++
		}
	}

	categories := []filterCategory{
		{label: "All", filter: FilterAll, count: len(m.repos)},
		{label: "Dirty", filter: FilterDirty, count: dirtyCount},
		{label: "Behind", filter: FilterBehind, count: behindCount},
		{label: "Ahead", filter: FilterAhead, count: aheadCount},
		{label: "Conflicts", filter: FilterConflicts, count: conflictCount},
		{label: "Tagged", filter: FilterTagged, count: taggedCount},
	}

	var lines []string
	lines = append(lines, ui.SubtleStyle.Render("Status filter categories:"))
	lines = append(lines, "")

	for i, cat := range categories {
		radio := "○"
		if m.statusFilter == cat.filter {
			radio = "●"
		}
		row := fmt.Sprintf("  %s  %-14s %3d", radio, cat.label, cat.count)
		if i == m.filterModalCursor {
			row = lipgloss.NewStyle().
				Background(ui.ColorHighlight).
				Foreground(ui.ColorBg).
				Bold(true).
				Render("▶ " + fmt.Sprintf("%s  %-14s %3d", radio, cat.label, cat.count))
		}
		lines = append(lines, row)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderTagFilterModal(width, height int) string {
	contentWidth := width - 4
	if contentWidth < 36 {
		contentWidth = 36
	}
	if contentWidth > 62 {
		contentWidth = 62
	}

	if len(m.availableTags) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left,
			ui.SubtleStyle.Render("No tags defined yet."),
			"",
			ui.SubtleStyle.Render("Use ctrl+t to edit tags in the right panel."),
		)
	}

	var header string
	if m.tagFilterActive && len(m.tagFilter) > 0 {
		activeStr := "Filtering:"
		for _, t := range m.tagFilter {
			activeStr += " " + m.renderTagBadge(t)
		}
		header = activeStr
	} else {
		header = ui.SubtleStyle.Render(fmt.Sprintf("Showing all tags (%d available)", len(m.availableTags)))
	}

	maxVisible := height - 6
	if maxVisible < 4 {
		maxVisible = 4
	}
	if maxVisible > 16 {
		maxVisible = 16
	}

	m.tagModalScroll = keepCursorVisible(m.tagModalScroll, m.tagModalCursor, maxVisible, len(m.availableTags))
	end := min(m.tagModalScroll+maxVisible, len(m.availableTags))
	hasBar := len(m.availableTags) > maxVisible

	rowWidth := contentWidth
	if hasBar {
		rowWidth = contentWidth - 2
	}

	lines := make([]string, 0, end-m.tagModalScroll)
	for i := m.tagModalScroll; i < end; i++ {
		tag := m.availableTags[i]
		checked := "○"
		if m.tagModalSelections[i] {
			checked = "●"
		}

		if i == m.tagModalCursor {
			row := lipgloss.NewStyle().
				Background(ui.ColorHighlight).
				Foreground(ui.ColorBg).
				Bold(true).
				Width(rowWidth).
				Render("▶ " + checked + "  " + truncateRunes(tag, max(rowWidth-6, 4)))
			lines = append(lines, row)
		} else {
			lines = append(lines, "  "+checked+"  "+m.renderTagBadge(tag))
		}
	}

	var listBody string
	if hasBar {
		listBody = renderScrollbarLines(lines, m.tagModalScroll, maxVisible, len(m.availableTags), rowWidth, true)
	} else {
		listBody = strings.Join(lines, "\n")
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, "", listBody)
}

func (m *Model) renderRepoTagsSection(width int) string {
	r := m.selectedRepo()
	if r == nil {
		return ""
	}

	title := lipgloss.NewStyle().
		Foreground(ui.ColorGit).
		Bold(true).
		Render(" Tags " + fmt.Sprintf("(%d/%d)", len(r.Tags), maxTagsPerRepo))

	if !m.tagAssignModal() {
		if len(r.Tags) == 0 {
			return lipgloss.JoinVertical(lipgloss.Left,
				title,
				ui.SubtleStyle.Render("  No tags assigned"),
				ui.SubtleStyle.Render("  Use ctrl+t to edit tags."),
			)
		}

		var badges []string
		for _, tag := range r.Tags {
			badges = append(badges, m.renderTagBadge(tag))
		}
		return lipgloss.JoinVertical(lipgloss.Left,
			title,
			" ",
			"  "+strings.Join(badges, " "),
			ui.SubtleStyle.Render("  Use ctrl+t to edit tags."),
		)
	}

	lines := make([]string, 0, len(r.Tags)+2)
	if len(r.Tags) > 0 {
		var selected []string
		for _, tag := range r.Tags {
			selected = append(selected, m.renderTagBadge(tag))
		}
		lines = append(lines, "  Selected: "+strings.Join(selected, " "))
	} else {
		lines = append(lines, ui.SubtleStyle.Render("  No tags assigned"))
	}
	lines = append(lines, "")

	displayTags := make([]string, len(r.Tags))
	copy(displayTags, r.Tags)
	displayTags = append(displayTags, "+ New tag...")

	for i, tag := range displayTags {
		isNewTag := i >= len(r.Tags)
		isCursor := i == m.tagModalCursor
		tagWidth := width - 10
		if tagWidth < 10 {
			tagWidth = 10
		}

		if isNewTag {
			row := "  + New tag..."
			if isCursor {
				row = lipgloss.NewStyle().Foreground(ui.ColorGit).Bold(true).Render("> " + row)
			}
			lines = append(lines, row)
			continue
		}

		row := "  " + m.renderTagBadge(truncateRunes(tag, tagWidth))
		if isCursor {
			row = lipgloss.NewStyle().Foreground(ui.ColorGit).Bold(true).Render("> ") + m.renderTagBadge(truncateRunes(tag, tagWidth))
		}
		lines = append(lines, row)
	}

	footer := m.fmtKey("↑↓", "navigate") + "   " + m.fmtKey("space/enter", "add/new") + "   " + m.fmtKey("d", "delete") + "   " + m.fmtKey("esc", "close")
	if len(r.Tags) >= maxTagsPerRepo {
		footer = ui.ErrorStyle.Render("Tag limit reached: max 4 per repo") + "   " + footer
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		title,
		"",
		strings.Join(lines, "\n"),
		"",
		footer,
	)
}

func (m *Model) renderCommitWizardModal() string {
	var content string
	var footer string
	title := " Commit Wizard "
	if r := m.selectedRepo(); r != nil {
		title = fmt.Sprintf(" Commit · %s ", truncateRunes(r.Name, 36))
	}

	switch m.commitStep {
	case StepAddOption:
		type wizardOption struct {
			key   string
			label string
			desc  string
		}
		opts := []wizardOption{
			{key: "a", label: "Add all files", desc: "stage everything and commit"},
			{key: "v", label: "Select files manually", desc: "pick files in the right panel"},
			{key: "m", label: "Amend last commit", desc: "rewrite HEAD commit message"},
		}
		rows := make([]string, 0, len(opts)+2)
		rows = append(rows, ui.SubtleStyle.Render("How would you like to prepare this commit?"), "")
		const rowW = 48
		for i, opt := range opts {
			text := fmt.Sprintf("[%s] %-22s  %s", opt.key, opt.label, opt.desc)
			if i == m.commitWizardCursor {
				rows = append(rows, lipgloss.NewStyle().
					Background(ui.ColorHighlight).
					Foreground(ui.ColorBg).
					Bold(true).
					Width(rowW).
					Render("▶ "+truncateRunes(text, rowW-2)))
			} else {
				rows = append(rows, "  "+m.fmtKey(opt.key, fmt.Sprintf("%-22s", opt.label))+"  "+ui.SubtleStyle.Render(opt.desc))
			}
		}
		content = strings.Join(rows, "\n")
		footer = m.joinFooterKeys(
			m.fmtKey("a", "all"),
			m.fmtKey("v", "select"),
			m.fmtKey("m", "amend"),
			m.fmtKey("enter", "choose"),
			m.fmtKey("esc", "cancel"),
		)
	case StepSelectFiles:
		content = "Select files in the right panel. Git only changes when you confirm the commit."
		footer = m.joinFooterKeys(
			m.fmtKey("space", "toggle"),
			m.fmtKey("enter", "done"),
			m.fmtKey("esc", "cancel"),
		)
	case StepMessage:
		inputW := min(commitInputWidth, max(m.width-14, 16))
		inp := m.commitInput
		inp.SetWidth(inputW)
		content = "Commit message:\n\n" + ui.InputStyle.Render(inp.View())
		footer = m.joinFooterKeys(
			m.fmtKey("enter", "commit"),
			m.fmtKey("tab", "prefix"),
			m.fmtKey("ctrl+v", "paste"),
			m.fmtKey("esc", "cancel"),
		)
	}

	return lipgloss.JoinVertical(lipgloss.Center,
		ui.ModalTitleStyle.Render(title),
		"",
		content,
		"",
		ui.ModalFooterStyle.Render(footer),
	)
}

func (m *Model) renderHelpOverlay() string {
	modalOuterWidth := m.width - 4
	if modalOuterWidth > 140 {
		modalOuterWidth = 140
	}
	if modalOuterWidth < 36 {
		modalOuterWidth = 36
	}

	// Content area inside modal chrome: Padding(1, 2) is 4 cols, RoundedBorder() is 2 cols -> total 6
	innerWidth := modalOuterWidth - 6
	if innerWidth < 24 {
		innerWidth = 24
	}

	title := lipgloss.JoinHorizontal(lipgloss.Bottom,
		renderBrandWordmark(true),
		" ",
		ui.BrandTitleStyle.Render("SHORTCUTS"),
	)
	titleBar := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(title)

	// Search bar with match count
	q := strings.TrimSpace(m.helpSearchInput.Value())
	matchedCount, totalCount := m.helpShortcutCounts(q)
	var countStr string
	if q == "" {
		countStr = fmt.Sprintf("%d shortcuts", totalCount)
	} else {
		countStr = fmt.Sprintf("%d/%d matches", matchedCount, totalCount)
	}
	countBadge := ui.SubtleStyle.Render(countStr)

	searchW := min(26, max(innerWidth-lipgloss.Width(countStr)-8, 10))
	m.helpSearchInput.SetWidth(searchW)

	searchRow := lipgloss.JoinHorizontal(lipgloss.Center,
		ui.InputStyle.Render(m.helpSearchInput.View()),
		"  ",
		countBadge,
	)
	searchBar := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(searchRow)

	maxViewportHeight := m.height - 12
	if maxViewportHeight < 5 {
		maxViewportHeight = 5
	}
	vpWidth := innerWidth - 2
	if vpWidth < 20 {
		vpWidth = 20
	}

	body := m.renderHelpMenu(vpWidth, maxViewportHeight)
	contentHeight := lipgloss.Height(body)
	vpHeight := maxViewportHeight
	if contentHeight < vpHeight {
		vpHeight = contentHeight
		if vpHeight < 4 {
			vpHeight = 4
		}
	}

	m.helpViewport.SetWidth(vpWidth)
	m.helpViewport.SetHeight(vpHeight)
	m.helpViewport.SetContent(body)

	footerHint := lipgloss.NewStyle().Align(lipgloss.Center).Width(innerWidth).Render(
		ui.SubtleStyle.Render("esc close / clear  •  ↑/↓ scroll  •  type to filter  •  ctrl+u clear"),
	)

	var helpBody string
	if contentHeight <= vpHeight {
		helpBody = m.helpViewport.View()
	} else {
		helpBody = renderViewportWithScrollbar(m.helpViewport, true)
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		titleBar,
		"",
		searchBar,
		"",
		helpBody,
		"",
		footerHint,
	)

	panelStyle := ui.ActivePanelStyle.
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(ui.ColorCyan).
		Padding(1, 2)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, panelStyle.Render(content))
}

type helpEntry struct {
	key    string
	action string
}

type helpSection struct {
	heading string
	entries []helpEntry
}

var defaultHelpSections = []helpSection{
	{
		heading: "MOTIONS & PANELS",
		entries: []helpEntry{
			{key: "jk | ↑↓", action: "Move cursor"},
			{key: "{n}jk", action: "Move by count, e.g. 5j"},
			{key: "gg | G", action: "Jump first / last"},
			{key: "ctrl+d/u", action: "Half-page scroll"},
			{key: "} | {", action: "Next / prev needing attention"},
			{key: "ctrl+o/i", action: "Jump back / forward"},
			{key: ".", action: "Repeat last action"},
			{key: "ctrl+w 1/2/3", action: "Focus panel 1/2/3"},
			{key: "ctrl+w w | tab", action: "Cycle visible panels"},
			{key: "hl | ←→", action: "Switch focus"},
			{key: "< | >", action: "Resize left panel"},
			{key: "v | y", action: "Visual select / copy"},
			{key: "ctrl+v", action: "Paste from clipboard"},
		},
	},
	{
		heading: "COMMAND PALETTE",
		entries: []helpEntry{
			{key: ":", action: "Open the command palette"},
			{key: "tab", action: "Complete highlighted command"},
			{key: ":filter <s>", action: "Filter by status"},
			{key: ":theme <name>", action: "Switch colour theme"},
		},
	},
	{
		heading: "REMOTE SYNC",
		entries: []helpEntry{
			{key: "enter | l", action: "Open details & log"},
			{key: "f | F", action: "Fetch current / all"},
			{key: "p | P", action: "Pull current / all"},
			{key: "u | U", action: "Push current / all"},
		},
	},
	{
		heading: "SEARCH & TAGS",
		entries: []helpEntry{
			{key: "/", action: "Search repositories"},
			{key: "ctrl+f", action: "Filter by status"},
			{key: "ctrl+g", action: "Filter by tag"},
			{key: "ctrl+t", action: "Assign / edit tags"},
			{key: "t", action: "Create release tag"},
		},
	},
	{
		heading: "WORKSPACE & TOOLS",
		entries: []helpEntry{
			{key: "B", action: "Bulk checkout branch"},
			{key: "Z", action: "Bulk stash dirty repos"},
			{key: "e", action: "Open in editor"},
			{key: "w", action: "Open in browser"},
			{key: ",", action: "Configuration settings"},
		},
	},
	{
		heading: "COMMIT WIZARD",
		entries: []helpEntry{
			{key: "c", action: "Start commit wizard"},
			{key: "a", action: "Stage all files"},
			{key: "v", action: "Select files to stage"},
			{key: "m", action: "Amend last commit"},
			{key: "space", action: "Toggle file selection"},
			{key: "n", action: "Deselect all files"},
			{key: "x", action: "Discard file changes"},
			{key: "z", action: "Undo last commit"},
			{key: "ctrl+y", action: "Cherry-pick commit"},
			{key: "ctrl+r", action: "Revert commit"},
		},
	},
	{
		heading: "BRANCHES & REBASE",
		entries: []helpEntry{
			{key: "b", action: "Open branch manager"},
			{key: "enter", action: "Checkout branch"},
			{key: "M", action: "Merge into HEAD"},
			{key: "n | d", action: "Create / del branch"},
			{key: "R", action: "Interactive rebase"},
			{key: "p | s | f", action: "Rebase: pick/squash/fixup"},
			{key: "r | d", action: "Rebase: reword/drop"},
			{key: "J | K", action: "Reorder commit down/up"},
		},
	},
	{
		heading: "DIFFS & CONFLICTS",
		entries: []helpEntry{
			{key: "d | gd", action: "Full-screen diff viewer"},
			{key: "v | tab", action: "Split / unified diff"},
			{key: "w | W", action: "Wrap / ignore whitespace"},
			{key: "z", action: "Zoom diff (hide files)"},
			{key: "/ | n | N", action: "Search in diff (next/prev)"},
			{key: "h | l", action: "Pan diff (unwrap)"},
			{key: "J | K", action: "Next / prev hunk"},
			{key: "s | space", action: "Stage hunk / stage file"},
			{key: "e | o", action: "Open file in editor"},
			{key: "q | esc", action: "Close diff viewer"},
			{key: "i", action: "Inspect HEAD commit diff"},
			{key: "C", action: "Toggle compact diff"},
			{key: "m", action: "Resolve conflicts"},
			{key: "gl", action: "Toggle commit graph"},
		},
	},
	{
		heading: "STASH MODE & LOGS",
		entries: []helpEntry{
			{key: "s | S", action: "Stash / open list"},
			{key: "enter", action: "Inspect stash files"},
			{key: "p", action: "Pop selected stash"},
			{key: "a | d", action: "Apply / drop stash"},
			{key: "o | E", action: "Command log / export"},
		},
	},
	{
		heading: "SELECTION & SYSTEM",
		entries: []helpEntry{
			{key: "? | ctrl+p", action: "Toggle shortcuts help"},
			{key: "esc", action: "Back / cancel modal"},
			{key: "y | n", action: "Confirm / cancel dialog"},
			{key: "q | ctrl+c", action: "Quit MonoGit"},
		},
	},
}

func allHelpSections() []helpSection {
	return defaultHelpSections
}

func (m *Model) helpShortcutCounts(q string) (matched, total int) {
	sections := allHelpSections()
	qLower := strings.ToLower(q)
	for _, sec := range sections {
		secMatch := strings.Contains(strings.ToLower(sec.heading), qLower)
		for _, e := range sec.entries {
			total++
			if q == "" || secMatch || strings.Contains(strings.ToLower(e.key), qLower) || strings.Contains(strings.ToLower(e.action), qLower) {
				matched++
			}
		}
	}
	return matched, total
}

func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func renderSectionsColumn(sections []helpSection, cWidth int) []string {
	var lines []string
	headStyle := lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true)
	divStyle := lipgloss.NewStyle().Foreground(ui.ColorBorder)
	keyStyle := ui.FooterKeyStyle
	actStyle := ui.ValueStyle

	for secIdx, sec := range sections {
		if secIdx > 0 {
			lines = append(lines, strings.Repeat(" ", cWidth))
		}

		headStr := sec.heading
		if lipgloss.Width(headStr) > cWidth {
			headStr = truncateRunes(headStr, cWidth)
		}
		renderedHead := headStyle.Render(headStr)
		headW := lipgloss.Width(renderedHead)
		divW := cWidth - headW - 1
		var titleLine string
		if divW > 1 {
			titleLine = renderedHead + " " + divStyle.Render(strings.Repeat("─", divW))
		} else {
			titleLine = padRight(renderedHead, cWidth)
		}
		lines = append(lines, titleLine)

		keyColW, actColW := helpColumnWidths(sec, cWidth)

		for _, e := range sec.entries {
			kPadded := padRight(truncateRunes(e.key, keyColW), keyColW)
			if lipgloss.Width(e.action) <= actColW {
				actPadded := padRight(e.action, actColW)
				row := keyStyle.Render(kPadded) + "  " + actStyle.Render(actPadded)
				lines = append(lines, padRight(row, cWidth))
			} else {
				wrapped := wrapPlainText(e.action, actColW)
				for wIdx, wText := range wrapped {
					actPadded := padRight(wText, actColW)
					var row string
					if wIdx == 0 {
						row = keyStyle.Render(kPadded) + "  " + actStyle.Render(actPadded)
					} else {
						row = strings.Repeat(" ", keyColW) + "  " + actStyle.Render(actPadded)
					}
					lines = append(lines, padRight(row, cWidth))
				}
			}
		}
	}
	return lines
}

// helpColumnWidths splits a help column between the key and action columns.
func helpColumnWidths(sec helpSection, cWidth int) (keyColW, actColW int) {
	maxKey := 0
	for _, e := range sec.entries {
		if w := lipgloss.Width(e.key); w > maxKey {
			maxKey = w
		}
	}
	if maxKey < 6 {
		maxKey = 6
	}
	if maxKey > 14 {
		maxKey = 14
	}
	if maxKey > cWidth-6 && cWidth > 6 {
		maxKey = cWidth - 6
	}

	actColW = cWidth - maxKey - 2
	if actColW < 1 {
		actColW = 1
	}
	return maxKey, actColW
}

// helpSectionHeight reports how many lines a section occupies once long actions
// wrap. Estimating one line per entry under-counts wrapped rows, which skews
// the column balancing badly enough to push whole sections off the panel.
func helpSectionHeight(sec helpSection, cWidth int) int {
	_, actColW := helpColumnWidths(sec, cWidth)

	lines := 1 // heading
	for _, e := range sec.entries {
		if lipgloss.Width(e.action) <= actColW {
			lines++
			continue
		}
		lines += len(wrapPlainText(e.action, actColW))
	}
	return lines
}

func (m *Model) renderHelpMenu(width, height int) string {
	allSections := allHelpSections()

	q := strings.TrimSpace(strings.ToLower(m.helpSearchInput.Value()))
	var filtered []helpSection
	for _, sec := range allSections {
		secMatch := strings.Contains(strings.ToLower(sec.heading), q)
		var entries []helpEntry
		for _, e := range sec.entries {
			if q == "" || secMatch || strings.Contains(strings.ToLower(e.key), q) || strings.Contains(strings.ToLower(e.action), q) {
				entries = append(entries, e)
			}
		}
		if len(entries) > 0 {
			filtered = append(filtered, helpSection{
				heading: sec.heading,
				entries: entries,
			})
		}
	}

	if len(filtered) == 0 {
		emptyMsg := fmt.Sprintf("No shortcuts matching %q\n\nPress esc to clear search", m.helpSearchInput.Value())
		return lipgloss.NewStyle().
			Width(width).
			Align(lipgloss.Center).
			Foreground(ui.ColorSubtle).
			Render("\n\n" + emptyMsg)
	}

	numCols := 1
	if width >= 105 {
		numCols = 3
	} else if width >= 72 {
		numCols = 2
	}

	if numCols == 1 {
		colLines := renderSectionsColumn(filtered, width)
		return strings.Join(colLines, "\n")
	}

	sepStr := " │ "
	sepWidth := 3
	totalSepWidth := (numCols - 1) * sepWidth
	availableWidth := width - totalSepWidth
	if availableWidth < numCols {
		availableWidth = numCols
	}
	baseWidth := availableWidth / numCols
	remainder := availableWidth % numCols

	colWidths := make([]int, numCols)
	for i := 0; i < numCols; i++ {
		colWidths[i] = baseWidth
		if i == numCols-1 {
			colWidths[i] += remainder
		}
	}

	divStyle := lipgloss.NewStyle().Foreground(ui.ColorBorder)
	sep := divStyle.Render(sepStr)

	colSections := make([][]helpSection, numCols)
	colHeights := make([]int, numCols)

	for _, sec := range filtered {
		minCol := 0
		minH := colHeights[0]
		for c := 1; c < numCols; c++ {
			if colHeights[c] < minH {
				minH = colHeights[c]
				minCol = c
			}
		}
		colSections[minCol] = append(colSections[minCol], sec)
		// +1 for the blank line separating sections.
		colHeights[minCol] += helpSectionHeight(sec, colWidths[minCol]) + 1
	}

	renderedCols := make([][]string, numCols)
	maxLines := 0
	for c := 0; c < numCols; c++ {
		renderedCols[c] = renderSectionsColumn(colSections[c], colWidths[c])
		if len(renderedCols[c]) > maxLines {
			maxLines = len(renderedCols[c])
		}
	}

	for c := 0; c < numCols; c++ {
		for len(renderedCols[c]) < maxLines {
			renderedCols[c] = append(renderedCols[c], strings.Repeat(" ", colWidths[c]))
		}
	}

	finalLines := make([]string, maxLines)
	for i := 0; i < maxLines; i++ {
		rowParts := make([]string, numCols)
		for c := 0; c < numCols; c++ {
			rowParts[c] = renderedCols[c][i]
		}
		finalLines[i] = strings.Join(rowParts, sep)
	}

	return strings.Join(finalLines, "\n")
}
