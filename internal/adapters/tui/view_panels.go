package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"image/color"
	"strings"
	"time"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"

	"github.com/joaooliveiratech/monogit/internal/domain"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

// renderBody lays out the panels in whatever height is left once the header and
// footer have taken theirs. Both are measured rather than assumed, so the
// footer cannot be pushed off the bottom of the frame.
func (m *Model) renderBody(headerHeight, footerHeight int) string {
	leftWidth := m.leftPanelWidth()
	rightWidth := m.rightPanelWidth()

	bodyHeight := m.height - headerHeight - footerHeight
	if bodyHeight < minBodyHeight {
		bodyHeight = minBodyHeight
	}
	if m.isCompactLayout() {
		if m.activePanel == RepoPanel {
			return m.renderRepoList(m.width, bodyHeight)
		}
		return m.renderDetailPanel(m.width, bodyHeight)
	}

	left := m.renderRepoList(leftWidth, bodyHeight)
	right := m.renderDetailPanel(rightWidth, bodyHeight)

	panels := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	return panels
}

func (m *Model) renderTitledPanel(width, height int, title string, content string, active bool, accent color.Color) string {
	borderColor := ui.ColorBorder
	if active {
		borderColor = accent
	}

	border := lipgloss.RoundedBorder()

	maxTitleWidth := width - 6
	if maxTitleWidth < 5 {
		maxTitleWidth = 5
	}
	truncatedTitle := title
	titleRunes := []rune(title)
	if len(titleRunes) > maxTitleWidth {
		truncatedTitle = string(titleRunes[:maxTitleWidth-3]) + "..."
	}

	borderStyle := lipgloss.NewStyle().Foreground(borderColor)

	var titleStyled string
	if active {
		titleStyled = lipgloss.NewStyle().Foreground(accent).Bold(true).Render(truncatedTitle)
	} else {
		titleStyled = ui.SubtleStyle.Render(truncatedTitle)
	}

	titleLen := lipgloss.Width(truncatedTitle)
	// TopLine parts: TopLeft(1) + "─"(1) + title(titleLen) + "─"*repeatCount + TopRight(1) = width
	repeatCount := width - titleLen - 3
	if repeatCount < 0 {
		repeatCount = 0
	}

	topLine := borderStyle.Render(border.TopLeft+"─") +
		titleStyled +
		borderStyle.Render(strings.Repeat(border.Top, repeatCount)+border.TopRight)

	// Lip Gloss v2 counts the border and padding inside Width and Height, so
	// these are the panel's outer dimensions. The title line is drawn
	// separately and takes one of them.
	panelHeight := height - 1
	if panelHeight < 1 {
		panelHeight = 1
	}

	// Lip Gloss pads a short block up to Height but never trims a tall one, so
	// content taller than the panel would push everything below it — including
	// the footer — off the frame.
	innerHeight := panelHeight - 1
	if innerHeight < 0 {
		innerHeight = 0
	}
	innerWidth := width - 2
	if innerWidth < 0 {
		innerWidth = 0
	}
	content = clipToBox(content, innerWidth, innerHeight)

	panelStyle := lipgloss.NewStyle().
		Border(border, false, true, true, true).
		BorderForeground(borderColor).
		Width(width).
		Height(panelHeight)

	panel := panelStyle.Render(content)

	return lipgloss.JoinVertical(lipgloss.Left, topLine, panel)
}

func (m *Model) renderRepoList(width, height int) string {
	content := renderViewportWithScrollbar(m.repoViewport, m.activePanel == RepoPanel)
	title := "[" + m.getPanelNumber(RepoPanel) + "] Repositories"
	if m.sortMode != SortByName {
		title += " [sort:" + m.sortMode.String() + "]"
	}
	if m.tagFilterActive && len(m.tagFilter) > 0 {
		title += " [" + strings.Join(m.tagFilter, ", ") + "]"
	}
	if query := m.searchFilterQuery(); query != "" {
		title += " [" + query + "]"
	}
	if m.searchMode() {
		searchSection := m.renderSearchSection(width)
		content = lipgloss.JoinVertical(lipgloss.Left, searchSection, content)
	}

	accent := ui.ColorCyan
	return m.renderTitledPanel(width, height, title, content, m.activePanel == RepoPanel, accent)
}

// repoGutter renders the line-number column. Relative numbering shows the
// distance from the cursor, so the count for a motion can be read off directly:
// the repository marked 4 is reached with 4j.
func (m *Model) repoGutter(index int) string {
	if !m.cfg.RelativeNumber {
		return ""
	}

	distance := index - m.cursor
	if distance < 0 {
		distance = -distance
	}
	if distance == 0 {
		return ui.GutterCurrentStyle.Render(fmt.Sprintf("%-3d", index+1))
	}
	return ui.GutterStyle.Render(fmt.Sprintf("%3d", distance))
}

func (m *Model) renderRepoLine(index int, r domain.Repository, maxWidth int) string {
	return m.renderRepoLineAt(index, index, r, maxWidth)
}

func (m *Model) renderRepoLineAt(index int, filteredIndex int, r domain.Repository, maxWidth int) string {
	selected := index == m.cursor
	selectedRange := m.lineSelected(RepoPanel, filteredIndex)
	isSelected := selected || selectedRange

	fullMode := maxWidth >= 46

	var statusIndicators []string
	if r.HasConflicts {
		if fullMode {
			statusIndicators = append(statusIndicators, ui.ErrorStyle.Render("!1 conflict"))
		} else {
			statusIndicators = append(statusIndicators, ui.ErrorStyle.Render("!1"))
		}
	}
	if r.Ahead > 0 {
		if fullMode {
			statusIndicators = append(statusIndicators, ui.AheadStyle.Render(fmt.Sprintf("%s%d ahead", ui.IconAhead, r.Ahead)))
		} else {
			statusIndicators = append(statusIndicators, ui.AheadStyle.Render(fmt.Sprintf("%s%d", ui.IconAhead, r.Ahead)))
		}
	}
	if r.Behind > 0 {
		if fullMode {
			statusIndicators = append(statusIndicators, ui.BehindStyle.Render(fmt.Sprintf("%s%d behind", ui.IconBehind, r.Behind)))
		} else {
			statusIndicators = append(statusIndicators, ui.BehindStyle.Render(fmt.Sprintf("%s%d", ui.IconBehind, r.Behind)))
		}
	}
	if r.IsDirty {
		dirtyCount := r.DirtyCount()
		if cache := m.repoDetailCacheFor(r.Path); cache != nil && cache.modifiedCount+cache.untrackedCount > 0 {
			dirtyCount = cache.modifiedCount + cache.untrackedCount
		}
		if dirtyCount > 0 {
			if fullMode {
				statusIndicators = append(statusIndicators, ui.DirtyStyle.Render(fmt.Sprintf("%s%d dirty", ui.IconDirty, dirtyCount)))
			} else {
				statusIndicators = append(statusIndicators, ui.DirtyStyle.Render(fmt.Sprintf("%s%d", ui.IconDirty, dirtyCount)))
			}
		} else {
			if fullMode {
				statusIndicators = append(statusIndicators, ui.DirtyStyle.Render(ui.IconDirty+" dirty"))
			} else {
				statusIndicators = append(statusIndicators, ui.DirtyStyle.Render(ui.IconDirty))
			}
		}
	}
	// Note: clean state is silent (no checkmark icon)

	healthBadges := m.repoHealthBadges(r, isSelected)
	var healthStr string
	if len(healthBadges) > 0 {
		healthStr = strings.Join(healthBadges, " ")
	}

	var statusStr string
	if len(statusIndicators) > 0 {
		sep := " · "
		if !fullMode {
			sep = " "
		}
		statusStr = strings.Join(statusIndicators, sep)
	}

	var metaStr string
	if healthStr != "" && statusStr != "" {
		metaStr = healthStr + "  " + statusStr
	} else if healthStr != "" {
		metaStr = healthStr
	} else {
		metaStr = statusStr
	}

	var prefix string
	if selected {
		prefix = ui.CursorMarkerStyle.Render("▶ ")
	} else if selectedRange {
		prefix = ui.CursorMarkerStyle.Render("┃ ")
	} else {
		prefix = "  "
	}
	prefix = m.repoGutter(index) + prefix

	prefixWidth := lipgloss.Width(prefix)
	metaWidth := lipgloss.Width(metaStr)

	availForRepoAndBranch := maxWidth - prefixWidth - metaWidth - 1
	if availForRepoAndBranch < 5 {
		availForRepoAndBranch = 5
	}

	repoName := r.Name
	branchName := r.Branch

	var repoStr, branchStr string
	repoWidth := lipgloss.Width(repoName)

	if repoWidth >= availForRepoAndBranch {
		if repoWidth > availForRepoAndBranch {
			repoName = truncateRunes(repoName, availForRepoAndBranch)
		}
		if isSelected {
			repoStr = ui.ValueBoldStyle.Render(repoName)
		} else {
			repoStr = ui.ValueStyle.Render(repoName)
		}
	} else {
		if isSelected {
			repoStr = ui.ValueBoldStyle.Render(repoName)
		} else {
			repoStr = ui.ValueStyle.Render(repoName)
		}

		if branchName != "" {
			availForBranch := availForRepoAndBranch - repoWidth - 1
			if availForBranch >= 3 {
				if lipgloss.Width(branchName) > availForBranch {
					branchName = truncateRunes(branchName, availForBranch)
				}
				if branchName != "" {
					branchStr = ui.BranchStyle.Render(branchName)
				}
			}
		}
	}

	leftContent := prefix + repoStr
	if branchStr != "" {
		leftContent += " " + branchStr
	}

	leftWidth := lipgloss.Width(leftContent)
	gapLen := maxWidth - leftWidth - metaWidth
	if gapLen < 1 {
		gapLen = 1
	}

	gap := strings.Repeat(" ", gapLen)

	line := leftContent
	if metaStr != "" {
		line += gap + metaStr
	}
	if isSelected {
		return renderActiveRow(line)
	}
	return line
}

func renderActiveRow(line string) string {
	return ui.SelectedItemStyle.Render(line)
}

func (m *Model) repoHealthBadges(r domain.Repository, isSelected bool) []string {
	var badges []string
	if r.IsDetached {
		badges = append(badges, ui.BadgeWarningStyle.Render("DET"))
	}
	if !r.IsDetached && !r.HasUpstream && r.Branch != "" {
		badges = append(badges, ui.BadgeAmberStyle.Render("UP"))
	}
	if r.IsStale {
		badges = append(badges, ui.BadgeOrangeStyle.Render("ST"))
	}
	if r.HasUnpushedTag {
		badges = append(badges, ui.BadgeCyanStyle.Render("TG"))
	}
	return badges
}

func formatCountTitle(label string, count int, repoName string) string {
	title := label
	if count > 0 {
		title = fmt.Sprintf("%s (%d)", label, count)
	}
	if repoName != "" {
		return title + " · " + repoName
	}
	return title
}

func (m *Model) renderDetailPanel(width, height int) string {
	r := m.selectedRepo()

	if r == nil {
		return m.renderTitledPanel(width, height, "Details", ui.SubtleStyle.Render("  No repository selected"), false, ui.ColorCyan)
	}

	var panelNum, panelLabel string
	if m.activePanel == CommandLogPanel {
		panelNum = m.getPanelNumber(CommandLogPanel)
		panelLabel = formatCountTitle("Command Log", len(m.commandLogs), "")
	} else if m.activePanel == ConfigPanel {
		panelNum = m.getPanelNumber(ConfigPanel)
		panelLabel = "Configuration"
	} else if m.activePanel == RebasePanel {
		panelNum = m.getPanelNumber(RebasePanel)
		panelLabel = "Interactive Rebase · " + r.Name
	} else if m.showConflicts() {
		panelNum = m.getPanelNumber(ConflictPanel)
		panelLabel = formatCountTitle("Conflicts", len(m.conflictFiles), r.Name)
	} else {
		panelNum = m.getPanelNumber(LogPanel)

		var label string
		if m.showFiles() {
			label = formatCountTitle("Files", len(m.files), r.Name)
		} else if m.showBranches() {
			label = formatCountTitle("Branches", len(m.branches), r.Name)
		} else if m.showStashes() {
			label = formatCountTitle("Stashes", len(m.stashes), r.Name)
		} else {
			label = "Repository · " + r.Name
		}
		panelLabel = label
	}

	innerHeight := height - 2
	if innerHeight < 1 {
		innerHeight = 1
	}

	var content string
	if m.activePanel == CommandLogPanel {
		content = renderViewportWithScrollbar(m.logViewport, m.activePanel == CommandLogPanel)
	} else if m.activePanel == ConfigPanel {
		content = m.renderConfigPanel(width, innerHeight)
	} else if m.activePanel == RebasePanel {
		content = m.renderRebasePanel(width, innerHeight)
	} else if m.showConflicts() {
		content = m.renderConflictList(width, innerHeight)
	} else if m.showFiles() {
		content = m.renderFilesWorkspace(width)
	} else if m.showBranches() {
		preview := m.renderBranchPreview(width)
		previewHeight := 0
		if preview != "" {
			previewHeight = lipgloss.Height(preview) + 1 // +1 for blank separator line
		}
		listHeight := innerHeight - previewHeight
		if listHeight < 3 {
			// On very short terminals, prioritize showing the scrollable branch list.
			preview = ""
			listHeight = innerHeight
		}
		branchList := m.renderBranchesList(width, listHeight)
		if preview != "" {
			content = lipgloss.JoinVertical(lipgloss.Left,
				branchList,
				"",
				preview,
			)
		} else {
			content = branchList
		}
	} else if m.showStashes() {
		content = m.renderStashList(width, innerHeight)
	} else {
		overview := m.renderRepoOverviewHeader(width, r)
		overviewHeight := lipgloss.Height(overview)
		commitsHeight := innerHeight - overviewHeight
		if commitsHeight < 3 {
			commitsHeight = 3
		}
		m.viewport.SetHeight(commitsHeight)
		m.viewport.SetWidth(width - 4)
		if m.viewport.Width() < 10 {
			m.viewport.SetWidth(10)
		}
		commitsContent := renderViewportWithScrollbar(m.viewport, m.activePanel == LogPanel)
		content = lipgloss.JoinVertical(lipgloss.Left, overview, commitsContent)
	}

	if m.tagAssignModal() {
		content = m.renderRepoTagsSection(width)
	}

	active := m.activePanel == LogPanel || m.activePanel == DiffPanel || m.activePanel == CommandLogPanel || m.activePanel == ConflictPanel || m.activePanel == ConfigPanel || m.activePanel == RebasePanel || m.tagAssignModal()
	accent := ui.ColorCyan
	return m.renderTitledPanel(width, height, "["+panelNum+"] "+panelLabel, content, active, accent)
}

func (m *Model) renderFilesWorkspace(width int) string {
	listContent := renderViewportWithScrollbar(m.fileViewport, m.activePanel == LogPanel)
	diffTitleStyle := ui.DiffTabStyle(m.activePanel == DiffPanel)
	if m.activePanel == DiffPanel {
		diffTitleStyle = diffTitleStyle.Bold(true)
	}

	diffFileName := ""
	if m.fileCursor < len(m.files) {
		diffFileName = " — " + truncatePathLeft(m.files[m.fileCursor].Name, 36)
	}
	var diffContent string
	if m.compactDiff {
		if m.compactFetching {
			diffContent = ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading compact diff…")
		} else {
			diffContent = renderViewportWithScrollbar(m.diffViewport, m.activePanel == DiffPanel)
		}
	} else if m.diffFetching {
		diffContent = ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading diff…")
	} else if m.currentDiff == "" {
		diffContent = ui.SubtleStyle.Render("  No diff available")
	} else {
		diffContent = renderViewportWithScrollbar(m.diffViewport, m.activePanel == DiffPanel)
	}

	if !m.usesSideBySideDiff() {
		diffHeader := diffTitleStyle.Width(width - 2).Render("[" + m.getPanelNumber(DiffPanel) + "] Diff" + diffFileName)
		return lipgloss.JoinVertical(lipgloss.Left, listContent, diffHeader, diffContent)
	}

	filePaneWidth := m.fileViewport.Width() + 2
	diffPaneWidth := m.diffViewport.Width() + 2
	filesHeader := ui.DiffTabStyle(m.activePanel == LogPanel).Width(filePaneWidth).Render("[" + m.getPanelNumber(LogPanel) + "] Files (" + fmt.Sprint(len(m.files)) + ")")
	diffHeader := diffTitleStyle.Width(diffPaneWidth).Render("[" + m.getPanelNumber(DiffPanel) + "] Diff" + diffFileName)
	filesPane := lipgloss.NewStyle().Width(filePaneWidth).Render(lipgloss.JoinVertical(lipgloss.Left, filesHeader, listContent))
	diffPane := lipgloss.NewStyle().Width(diffPaneWidth).Render(lipgloss.JoinVertical(lipgloss.Left, diffHeader, diffContent))
	return lipgloss.JoinHorizontal(lipgloss.Top, filesPane, " ", diffPane)
}

// clipToBox fits rendered content into an exact width and height. Lip Gloss
// wraps lines wider than the style's width, and each wrap becomes an extra
// line, so tall-enough content would grow the panel and push the footer off the
// frame. Truncating first keeps a panel the size it was asked to be.
func clipToBox(content string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}

	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		if ansi.StringWidth(line) > width {
			lines[i] = ansi.Truncate(line, width, "…")
		}
	}
	return strings.Join(lines, "\n")
}

func compactAge(ageStr string) string {
	s := strings.TrimSpace(ageStr)
	replacements := []struct {
		old string
		new string
	}{
		{" years ago", "y ago"}, {" year ago", "y ago"},
		{" months ago", "mo ago"}, {" month ago", "mo ago"},
		{" weeks ago", "w ago"}, {" week ago", "w ago"},
		{" days ago", "d ago"}, {" day ago", "d ago"},
		{" hours ago", "h ago"}, {" hour ago", "h ago"},
		{" minutes ago", "m ago"}, {" minute ago", "m ago"},
		{" seconds ago", "s ago"}, {" second ago", "s ago"},
	}
	for _, r := range replacements {
		if strings.HasSuffix(s, r.old) {
			return strings.TrimSuffix(s, r.old) + r.new
		}
	}
	return s
}

func compactRelativeDuration(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	if d < 7*24*time.Hour {
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
	if d < 30*24*time.Hour {
		return fmt.Sprintf("%dw", int(d.Hours()/(24*7)))
	}
	if d < 365*24*time.Hour {
		return fmt.Sprintf("%dmo", int(d.Hours()/(24*30)))
	}
	return fmt.Sprintf("%dy", int(d.Hours()/(24*365)))
}

func (m *Model) renderBeautifiedLog(log string, width int) string {
	if log == "" || log == "(no commits yet)" {
		return "  " + ui.SubtleStyle.Render(log)
	}

	var lines []string
	for _, rawLine := range strings.Split(log, "\n") {
		if rawLine == "" {
			continue
		}

		parts := strings.Split(rawLine, "||")
		if len(parts) < 5 {
			lines = append(lines, "  "+ui.ValueStyle.Render(rawLine))
			continue
		}

		graphAndHash := parts[0]
		var hash, graphPart string
		lastSpace := strings.LastIndex(graphAndHash, " ")
		if lastSpace != -1 {
			graphPart = graphAndHash[:lastSpace+1]
			hash = graphAndHash[lastSpace+1:]
		} else {
			hash = graphAndHash
		}

		var g1, g2 strings.Builder
		for i, char := range graphPart {
			idx := i % len(ui.GraphCharStyles)
			style := ui.GraphCharStyles[idx]
			switch char {
			case '*':
				g1.WriteString(ui.GraphCharBoldStyles[idx].Render("●"))
				g2.WriteString(style.Render("│"))
			case '|':
				s := style.Render("│")
				g1.WriteString(s)
				g2.WriteString(s)
			case '/':
				g1.WriteString(style.Render("╯"))
				g2.WriteByte(' ')
			case '\\':
				g1.WriteString(style.Render("╰"))
				g2.WriteByte(' ')
			case '_':
				g1.WriteString(style.Render("─"))
				g2.WriteByte(' ')
			case ' ':
				g1.WriteByte(' ')
				g2.WriteByte(' ')
			default:
				g1.WriteString(style.Render(string(char)))
				g2.WriteByte(' ')
			}
		}
		beautifiedGraph1 := g1.String()
		beautifiedGraph2 := g2.String()

		subject := parts[2]
		prNum := ""
		if idx := strings.LastIndex(subject, " (#"); idx != -1 && strings.HasSuffix(subject, ")") {
			prNum = subject[idx+2 : len(subject)-1]
			subject = strings.TrimSpace(subject[:idx])
		} else if idx := strings.LastIndex(subject, " #"); idx != -1 {
			prNum = subject[idx+1:]
			subject = strings.TrimSpace(subject[:idx])
		}

		prefix1 := fmt.Sprintf("  %s %s  ", beautifiedGraph1, ui.SubtleStyle.Render(hash))
		prefix1Width := lipgloss.Width(prefix1)

		availSubjectWidth := width - prefix1Width - 1
		if availSubjectWidth < 10 {
			availSubjectWidth = 10
		}

		subjStr := truncateRunes(subject, availSubjectWidth)
		line1 := prefix1 + ui.ValueStyle.Render(subjStr)
		lines = append(lines, line1)

		var metaParts []string
		if prNum != "" {
			metaParts = append(metaParts, prNum)
		}
		if parts[3] != "" {
			metaParts = append(metaParts, compactAge(parts[3]))
		}
		if parts[4] != "" {
			metaParts = append(metaParts, parts[4])
		}
		if parts[1] != "" {
			metaParts = append(metaParts, ui.BranchStyle.Render(parts[1]))
		}

		metaStr := strings.Join(metaParts, " · ")
		indent2 := strings.Repeat(" ", lipgloss.Width(hash)+3)
		prefix2 := fmt.Sprintf("  %s%s", beautifiedGraph2, indent2)
		prefix2Width := lipgloss.Width(prefix2)
		availMetaWidth := width - prefix2Width - 1
		if availMetaWidth < 10 {
			availMetaWidth = 10
		}
		metaStr = ansi.Truncate(metaStr, availMetaWidth, "…")
		line2 := prefix2 + ui.SubtleStyle.Render(metaStr)
		lines = append(lines, line2)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderBeautifiedDiff(diff string) string {
	if diff == "" {
		return ""
	}

	lines := strings.Split(diff, "\n")
	var beautified []string

	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			beautified = append(beautified, ui.DiffAddStyle.Render(line))
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			beautified = append(beautified, ui.DiffDelStyle.Render(line))
		case strings.HasPrefix(line, "@@"):
			beautified = append(beautified, ui.DiffHunkStyle.Render(line))
		default:
			beautified = append(beautified, line)
		}
	}

	return strings.Join(beautified, "\n")
}

func (m *Model) repoDetailCacheFor(repoPath string) *repoDetailCacheEntry {
	if entry, ok := m.detailCache[repoPath]; ok {
		return &entry
	}
	return nil
}

func (m *Model) renderRepoOverviewHeader(width int, r *domain.Repository) string {
	if r == nil {
		return ""
	}
	cache := m.repoDetailCacheFor(r.Path)

	branchVal := ui.BranchStyle.Render(r.Branch)
	if r.Branch == "" {
		branchVal = ui.SubtleStyle.Render("HEAD")
	}

	var workingTreeVal string
	if r.HasConflicts {
		workingTreeVal = ui.ErrorStyle.Render("Conflict")
	} else if r.IsDirty {
		dirtyCount := r.DirtyCount()
		if cache != nil && cache.modifiedCount+cache.untrackedCount > 0 {
			dirtyCount = cache.modifiedCount + cache.untrackedCount
		}
		if dirtyCount > 0 {
			workingTreeVal = ui.DirtyStyle.Render(fmt.Sprintf("%d modified", dirtyCount))
		} else {
			workingTreeVal = ui.DirtyStyle.Render("Dirty")
		}
	} else {
		workingTreeVal = ui.CleanStyle.Render("Clean")
	}
	var remoteVal string
	if r.Ahead == 0 && r.Behind == 0 {
		remoteVal = ui.CleanStyle.Render("Synced")
	} else if r.Ahead > 0 && r.Behind == 0 {
		remoteVal = ui.AheadStyle.Render(fmt.Sprintf("%d ahead", r.Ahead))
	} else if r.Ahead == 0 && r.Behind > 0 {
		remoteVal = ui.BehindStyle.Render(fmt.Sprintf("%d behind", r.Behind))
	} else {
		remoteVal = fmt.Sprintf("%s · %s",
			ui.AheadStyle.Render(fmt.Sprintf("%d ahead", r.Ahead)),
			ui.BehindStyle.Render(fmt.Sprintf("%d behind", r.Behind)),
		)
	}
	modifiedCount := r.ModifiedCount
	untrackedCount := r.UntrackedCount
	if cache != nil {
		modifiedCount = cache.modifiedCount
		untrackedCount = cache.untrackedCount
	}
	lastFetchStr := "Never"
	if !r.LastFetch.IsZero() {
		lastFetchStr = compactRelativeDuration(time.Since(r.LastFetch)) + " ago"
	}

	divWidth := width - 6
	if divWidth < 10 {
		divWidth = 10
	}
	div := ui.SubtleStyle.Render(strings.Repeat("─", divWidth))

	var lines []string
	if width >= 56 {
		lines = append(lines,
			fmt.Sprintf("  %s %s    %s %s    %s %s",
				ui.LabelStyle.Render("Branch:"), branchVal,
				ui.LabelStyle.Render("Tree:"), workingTreeVal,
				ui.LabelStyle.Render("Remote:"), remoteVal,
			),
			fmt.Sprintf("  %s %s    %s %s",
				ui.LabelStyle.Render("Changes:"), ui.ValueStyle.Render(fmt.Sprintf("%d modified · %d untracked", modifiedCount, untrackedCount)),
				ui.LabelStyle.Render("Fetched:"), ui.ValueStyle.Render(lastFetchStr),
			),
		)
	} else {
		lines = append(lines,
			fmt.Sprintf("  %s %s    %s %s",
				ui.LabelStyle.Render("Branch:"), branchVal,
				ui.LabelStyle.Render("Tree:"), workingTreeVal,
			),
			fmt.Sprintf("  %s %s    %s %s",
				ui.LabelStyle.Render("Remote:"), remoteVal,
				ui.LabelStyle.Render("Fetched:"), ui.ValueStyle.Render(lastFetchStr),
			),
			fmt.Sprintf("  %s %s",
				ui.LabelStyle.Render("Changes:"), ui.ValueStyle.Render(fmt.Sprintf("%d modified · %d untracked", modifiedCount, untrackedCount)),
			),
		)
	}

	healthLabels := m.repoHealthLabels(r)
	if len(healthLabels) > 0 {
		lines = append(lines, fmt.Sprintf("  %s %s",
			ui.LabelStyle.Render("Health:"),
			ui.WarningStyle.Render(strings.Join(healthLabels, " | ")),
		))
	}

	if r.Error != "" {
		lines = append(lines, ui.ErrorStyle.Render("  ✗ Error: "+r.Error))
	}

	if len(r.Tags) > 0 {
		var tagBadges []string
		for _, tag := range r.Tags {
			tagBadges = append(tagBadges, m.renderTagBadge(tag))
		}
		lines = append(lines, fmt.Sprintf("  %s %s",
			ui.LabelStyle.Render("Tags:"),
			strings.Join(tagBadges, " "),
		))
	}

	lines = append(lines,
		"",
		"  "+ui.PanelTitleStyle.Render("Recent Activity"),
		"  "+div,
	)

	return strings.Join(lines, "\n")
}

func (m *Model) renderViewportContent() string {
	r := m.selectedRepo()
	if r == nil {
		return ui.SubtleStyle.Render("No repository selected")
	}

	width := m.rightPanelWidth() - 4
	if width < 10 {
		width = 10
	}
	cache := m.repoDetailCacheFor(r.Path)

	if m.detailLoading && m.cachedDetailFor == r.Path {
		return ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading repository details…")
	}

	log := m.cachedLog
	showLog := m.cachedLogFor == r.Path && m.cachedLog != ""
	if !showLog && cache != nil && cache.log != "" {
		log = cache.log
		showLog = true
	}

	var sections []string
	if showLog {
		sections = append(sections, m.renderBeautifiedLog(log, width))
	} else if m.detailLoading {
		sections = append(sections, ui.SpinnerStyle.Render("  "+m.spinnerView()+" Loading commits…"))
	} else {
		sections = append(sections, ui.SubtleStyle.Render("  No commits yet"))
	}

	if r.LastOutput != "" {
		divWidth := width - 4
		if divWidth < 10 {
			divWidth = 10
		}
		sections = append(sections, "", ui.PanelTitleStyle.Render("Last Output"))
		sections = append(sections, ui.SubtleStyle.Render(strings.Repeat("─", divWidth)))
		for _, line := range strings.Split(r.LastOutput, "\n") {
			for _, wrapped := range wrapPlainText(line, width-4) {
				sections = append(sections, "  "+ui.ValueStyle.Render(wrapped))
			}
		}
	}

	return strings.Join(sections, "\n")
}

func renderOverviewMetric(label, value string) string {
	return ui.LabelStyle.Render(label+":") + " " + value
}

func (m *Model) repoHealthLabels(r *domain.Repository) []string {
	if r == nil {
		return nil
	}
	labels := make([]string, 0, 5)
	if r.IsDetached {
		labels = append(labels, "detached HEAD")
	}
	if !r.IsDetached && !r.HasUpstream && r.Branch != "" {
		labels = append(labels, "no upstream")
	}
	if r.HasConflicts {
		labels = append(labels, "merge conflicts")
	}
	if r.IsStale {
		labels = append(labels, "stale branch")
	}
	if r.HasUnpushedTag {
		labels = append(labels, "unpushed tag")
	}
	return labels
}

// visibleRange returns the half-open row range a viewport actually shows. Rows
// outside it are left blank: the viewport still counts them, so scrolling and
// the scrollbar stay correct, but styling them would be wasted work.
func visibleRange(offset, height, total int) (int, int) {
	if total == 0 {
		return 0, 0
	}
	if height <= 0 {
		return 0, total
	}
	first := max(offset, 0)
	last := min(first+height, total)
	if first > total {
		first = total
	}
	return first, last
}

// repoIndexByPath maps each repository path to its index in m.repos. The result
// is cached until the repository slice changes.
func (m *Model) repoIndexByPath() map[string]int {
	if m.repoIndexCache != nil && len(m.repoIndexCache) == len(m.repos) {
		return m.repoIndexCache
	}
	index := make(map[string]int, len(m.repos))
	for i, r := range m.repos {
		index[r.Path] = i
	}
	m.repoIndexCache = index
	return index
}

func (m *Model) renderRepoViewportContent() string {
	width := m.leftPanelWidth()
	repos := m.filteredRepos()
	if len(repos) == 0 {
		if len(m.repos) == 0 {
			return ui.SubtleStyle.Render("  No repositories found")
		}
		return ui.SubtleStyle.Render("  No repositories match the filter")
	}

	realIndex := m.repoIndexByPath()

	lines := make([]string, len(repos))
	first, last := visibleRange(m.repoViewport.YOffset(), m.repoViewport.Height(), len(repos))
	for i := first; i < last; i++ {
		idx, ok := realIndex[repos[i].Path]
		if !ok {
			idx = 0
		}
		lines[i] = m.renderRepoLineAt(idx, i, repos[i], width-4)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderFileViewportContent() string {
	if !m.showFiles() {
		return ""
	}

	width := m.fileViewport.Width()
	if width <= 0 {
		width = m.rightPanelWidth()
	}
	maxNameWidth := width - 15
	if maxNameWidth < 12 {
		maxNameWidth = 12
	}

	if len(m.files) == 0 {
		return ui.SubtleStyle.Render("  No modified files")
	}

	lines := make([]string, len(m.files))
	first, last := visibleRange(m.fileViewport.YOffset(), m.fileViewport.Height(), len(m.files))
	for i := first; i < last; i++ {
		lines[i] = m.renderFileListItem(i, m.files[i], width, maxNameWidth)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderFileListItem(index int, f domain.FileStatus, width, maxNameWidth int) string {
	selected := index == m.fileCursor && m.activePanel != DiffPanel
	selectedRange := m.lineSelected(LogPanel, index) && m.showFiles()
	isSelected := selected || selectedRange

	var prefix string
	if selected {
		prefix = ui.CursorMarkerStyle.Render("▶ ")
	} else if selectedRange {
		prefix = ui.CursorMarkerStyle.Render("┃ ")
	} else {
		prefix = "  "
	}

	selectedInList := m.fileSelections[index]
	checkboxStr := "○"
	cbStyle := ui.SubtleStyle
	if selectedInList {
		checkboxStr = "●"
		cbStyle = ui.SuccessStyle
	}
	checkbox := cbStyle.Render(checkboxStr)

	statusIcon, statusStyle := diffFileBadge(f)
	statusInd := statusStyle.Render(statusIcon)

	name := truncatePathLeft(f.Name, maxNameWidth)

	var nameStr string
	if isSelected {
		nameStr = ui.ValueBoldStyle.Render(name)
	} else {
		nameStr = ui.ValueStyle.Render(name)
	}

	line := prefix + checkbox + " " + statusInd + "  " + nameStr
	if isSelected {
		return renderActiveRow(line)
	}
	return line
}

func (m *Model) renderBranchesList(width, height int) string {
	if len(m.branches) == 0 {
		return ui.SubtleStyle.Render("  No branches found")
	}

	if height <= 0 {
		height = len(m.branches)
	}
	m.branchScroll = keepCursorVisible(m.branchScroll, m.branchCursor, height, len(m.branches))

	hasScrollbar := len(m.branches) > height
	rowWidth := width - 4
	if hasScrollbar {
		rowWidth = width - 5
	}
	if rowWidth < 12 {
		rowWidth = 12
	}

	end := min(m.branchScroll+height, len(m.branches))
	lines := make([]string, 0, end-m.branchScroll)
	for i := m.branchScroll; i < end; i++ {
		b := m.branches[i]
		selected := i == m.branchCursor
		selectedRange := m.lineSelected(LogPanel, i) && m.showBranches()
		isSelected := selected || selectedRange

		var prefix string
		if selected {
			prefix = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render("▶ ")
		} else if selectedRange {
			prefix = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render("┃ ")
		} else if b.IsCurrent {
			prefix = ui.CleanStyle.Render("✓ ")
		} else {
			prefix = "  "
		}

		indicators := make([]string, 0, 3)
		if b.IsLocal {
			indicators = append(indicators, "local")
		}
		if b.IsRemote {
			indicators = append(indicators, "remote")
		}
		if b.IsWorktree {
			indicators = append(indicators, "worktree")
		}

		scopeStr := ui.SubtleStyle.Render(strings.Join(indicators, " · "))

		wtBadge := ""
		if b.IsWorktree {
			wtBadge = " " + lipgloss.NewStyle().Background(ui.ColorCyan).Foreground(ui.ColorBg).Bold(true).Render("WT")
		}

		currentPrefix := ""
		if isSelected && b.IsCurrent {
			currentPrefix = ui.CleanStyle.Render("✓ ")
		}

		scopeLen := lipgloss.Width(scopeStr)
		fixedLeft := lipgloss.Width(prefix) + lipgloss.Width(currentPrefix) + lipgloss.Width(wtBadge)
		availName := rowWidth - fixedLeft - scopeLen - 1
		if availName < 4 {
			availName = 4
		}

		nameStyle := lipgloss.NewStyle().Foreground(ui.ColorFg)
		if isSelected {
			nameStyle = nameStyle.Bold(true)
		} else if b.IsWorktree {
			nameStyle = lipgloss.NewStyle().Foreground(ui.ColorCyan)
		}
		nameStr := currentPrefix + nameStyle.Render(truncateRunes(b.Name, availName))

		leftPart := prefix + nameStr + wtBadge
		leftLen := lipgloss.Width(leftPart)

		padLen := rowWidth - leftLen - scopeLen
		if padLen < 1 {
			padLen = 1
		}

		line := leftPart + strings.Repeat(" ", padLen) + scopeStr
		if isSelected {
			line = renderActiveRow(line)
		}
		lines = append(lines, line)
	}

	if hasScrollbar {
		return renderScrollbarLines(lines, m.branchScroll, height, len(m.branches), rowWidth, m.activePanel == LogPanel)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderBranchPreview(width int) string {
	if m.branchCursor < 0 || m.branchCursor >= len(m.branches) {
		return ""
	}

	b := m.branches[m.branchCursor]
	scope := make([]string, 0, 3)
	if b.IsLocal {
		scope = append(scope, "local")
	}
	if b.IsRemote {
		scope = append(scope, "remote")
	}
	if b.IsWorktree {
		scope = append(scope, "worktree")
	}
	if len(scope) == 0 {
		scope = append(scope, "unknown")
	}

	var statusBadges []string
	if b.IsCurrent {
		statusBadges = append(statusBadges, ui.CleanStyle.Render("✓ Current branch (HEAD)"))
	}
	if b.IsWorktree {
		statusBadges = append(statusBadges, ui.AheadStyle.Render("Worktree linked"))
	}

	dividerWidth := width - 6
	if dividerWidth < 12 {
		dividerWidth = 12
	}

	lines := []string{
		ui.PanelTitleStyle.Render("Selected branch"),
		ui.SubtleStyle.Render(strings.Repeat("─", dividerWidth)),
		"  " + renderOverviewMetric("Name", ui.BranchStyle.Render(truncateRunes(b.Name, width-14))),
		"  " + renderOverviewMetric("Scope", ui.ValueStyle.Render(strings.Join(scope, " · "))),
	}
	if len(statusBadges) > 0 {
		lines = append(lines, "  "+renderOverviewMetric("Status", strings.Join(statusBadges, " · ")))
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) renderStashList(width, height int) string {
	if len(m.stashes) == 0 {
		return ui.SubtleStyle.Render("  No stashes found")
	}

	if height <= 0 {
		height = len(m.stashes) + len(m.stashFiles) + 3
	}

	stashHeight := height
	filesHeight := 0
	diffHeight := 0
	if m.stashFiles != nil {
		if m.stashFilesFocus && height >= 12 {
			stashHeight = max(height/4, 2)
			filesHeight = max(height/4, 2)
			diffHeight = height - stashHeight - filesHeight - 4 // blank + headers
			if diffHeight < 3 {
				diffHeight = 0
				filesHeight = max(height/3, 3)
				stashHeight = max(height-filesHeight-2, 2)
			}
		} else if height >= 8 {
			filesHeight = max(height/3, 3)
			stashHeight = height - filesHeight - 2 // 2 lines for blank + "── Files ──" header
			if stashHeight < 3 {
				stashHeight = 3
				filesHeight = max(height-stashHeight-2, 1)
			}
		} else {
			stashHeight = max(height-3, 1)
			filesHeight = max(height-stashHeight-2, 0)
		}
	}

	m.stashScroll = keepCursorVisible(m.stashScroll, m.stashCursor, stashHeight, len(m.stashes))
	hasStashBar := len(m.stashes) > stashHeight
	rowWidth := width - 4
	if hasStashBar {
		rowWidth = width - 5
	}
	if rowWidth < 12 {
		rowWidth = 12
	}

	end := min(m.stashScroll+stashHeight, len(m.stashes))
	stashLines := make([]string, 0, end-m.stashScroll)
	for i := m.stashScroll; i < end; i++ {
		s := m.stashes[i]
		selected := i == m.stashCursor
		selectedRange := m.lineSelected(LogPanel, i) && m.showStashes()
		isSelected := selected || selectedRange

		var prefix string
		if isSelected {
			prefix = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render("▶ ")
		} else {
			prefix = "  "
		}

		indexStyle := lipgloss.NewStyle().Foreground(ui.ColorHighlight)
		if isSelected {
			indexStyle = indexStyle.Bold(true)
		}
		indexStr := indexStyle.Render(fmt.Sprintf("stash@{%d}", s.Index))

		availMsg := rowWidth - lipgloss.Width(prefix) - lipgloss.Width(indexStr) - 1
		if availMsg < 4 {
			availMsg = 4
		}

		msgStyle := lipgloss.NewStyle().Foreground(ui.ColorFg)
		if isSelected {
			msgStyle = msgStyle.Bold(true)
		}
		msgStr := msgStyle.Render(" " + truncateRunes(s.Message, availMsg))

		line := prefix + indexStr + msgStr
		if isSelected {
			line = renderActiveRow(line)
		}
		stashLines = append(stashLines, line)
	}

	var topSection string
	if hasStashBar {
		topSection = renderScrollbarLines(stashLines, m.stashScroll, stashHeight, len(m.stashes), rowWidth, m.activePanel == LogPanel && !m.stashFilesFocus)
	} else {
		topSection = strings.Join(stashLines, "\n")
	}

	if m.stashFiles == nil || filesHeight <= 0 {
		return topSection
	}

	filesHeader := ui.SubtleStyle.Render(fmt.Sprintf("  ── Files (%d) ──", len(m.stashFiles)))
	if len(m.stashFiles) == 0 {
		return lipgloss.JoinVertical(lipgloss.Left, topSection, "", filesHeader, ui.SubtleStyle.Render("   (no files)"))
	}

	m.stashFileScroll = keepCursorVisible(m.stashFileScroll, m.stashFileCursor, filesHeight, len(m.stashFiles))
	hasFileBar := len(m.stashFiles) > filesHeight
	fileRowWidth := width - 4
	if hasFileBar {
		fileRowWidth = width - 5
	}
	if fileRowWidth < 12 {
		fileRowWidth = 12
	}

	fileEnd := min(m.stashFileScroll+filesHeight, len(m.stashFiles))
	fileLines := make([]string, 0, fileEnd-m.stashFileScroll)
	for i := m.stashFileScroll; i < fileEnd; i++ {
		f := truncateRunes(m.stashFiles[i], max(fileRowWidth-5, 4))
		if m.stashFilesFocus && i == m.stashFileCursor {
			fileLines = append(fileLines, renderActiveRow(lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render("   ▶ ")+f))
		} else {
			fileLines = append(fileLines, "     "+f)
		}
	}

	var filesSection string
	if hasFileBar {
		filesSection = renderScrollbarLines(fileLines, m.stashFileScroll, filesHeight, len(m.stashFiles), fileRowWidth, m.stashFilesFocus)
	} else {
		filesSection = strings.Join(fileLines, "\n")
	}

	if diffHeight > 0 && m.stashFilesFocus {
		diffFileName := ""
		if m.stashFileCursor < len(m.stashFiles) {
			diffFileName = " — " + truncatePathLeft(m.stashFiles[m.stashFileCursor], 36)
		}
		diffTitleStyle := ui.DiffTabStyle(m.activePanel == DiffPanel)
		if m.activePanel == DiffPanel {
			diffTitleStyle = diffTitleStyle.Bold(true)
		}
		diffHeader := diffTitleStyle.Width(width - 2).Render("Diff" + diffFileName)
		m.diffViewport.SetWidth(max(width-4, 10))
		m.diffViewport.SetHeight(diffHeight)
		var diffBody string
		if m.diffFetching {
			diffBody = ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading diff…")
		} else if m.currentDiff == "" {
			diffBody = ui.SubtleStyle.Render("  No diff available")
		} else {
			diffBody = renderViewportWithScrollbar(m.diffViewport, m.activePanel == DiffPanel)
		}
		return lipgloss.JoinVertical(lipgloss.Left, topSection, "", filesHeader, filesSection, diffHeader, diffBody)
	}

	return lipgloss.JoinVertical(lipgloss.Left, topSection, "", filesHeader, filesSection)
}

func (m *Model) renderConflictList(width, height int) string {
	if len(m.conflictFiles) == 0 {
		return ui.SubtleStyle.Render("  No merge conflicts found")
	}

	hint := ui.SubtleStyle.Render("  Press enter to resolve the selected file with the mergetool")
	listHeight := height - 2 // reserve blank line + hint
	if listHeight < 1 {
		listHeight = height
	}
	if listHeight <= 0 {
		listHeight = len(m.conflictFiles)
	}

	m.conflictScroll = keepCursorVisible(m.conflictScroll, m.conflictCursor, listHeight, len(m.conflictFiles))
	hasBar := len(m.conflictFiles) > listHeight
	rowWidth := width - 4
	if hasBar {
		rowWidth = width - 5
	}
	if rowWidth < 12 {
		rowWidth = 12
	}

	end := min(m.conflictScroll+listHeight, len(m.conflictFiles))
	lines := make([]string, 0, end-m.conflictScroll)
	for i := m.conflictScroll; i < end; i++ {
		c := m.conflictFiles[i]
		selected := i == m.conflictCursor
		selectedRange := m.lineSelected(ConflictPanel, i)
		isSelected := selected || selectedRange

		var prefix string
		if isSelected {
			prefix = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render("▶ ")
		} else {
			prefix = "  "
		}

		statusStyle := lipgloss.NewStyle().Foreground(ui.ColorError).Bold(true)
		statusStr := statusStyle.Render("⬌ " + c.Status + " ")

		availName := rowWidth - lipgloss.Width(prefix) - lipgloss.Width(statusStr)
		if availName < 4 {
			availName = 4
		}
		nameStyle := lipgloss.NewStyle().Foreground(ui.ColorFg)
		if isSelected {
			nameStyle = nameStyle.Bold(true)
		}
		nameStr := nameStyle.Render(truncateRunes(c.Name, availName))

		line := prefix + statusStr + nameStr
		if isSelected {
			line = renderActiveRow(line)
		}
		lines = append(lines, line)
	}

	var listStr string
	if hasBar {
		listStr = renderScrollbarLines(lines, m.conflictScroll, listHeight, len(m.conflictFiles), rowWidth, m.activePanel == ConflictPanel)
	} else {
		listStr = strings.Join(lines, "\n")
	}

	if height >= 3 {
		return lipgloss.JoinVertical(lipgloss.Left, listStr, "", hint)
	}
	return listStr
}

func (m *Model) renderCompactDiffContent() string {
	if m.compactFetching {
		return ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading compact diff…")
	}

	if len(m.compactChanges) == 0 {
		return ui.SubtleStyle.Render("  No changes detected")
	}

	lines := make([]string, 0, len(m.compactChanges))
	for _, ch := range m.compactChanges {
		funcStyle := ui.ValueStyle.Foreground(ui.ColorGit)
		rangeStyle := ui.SubtleStyle
		location := ""
		if ch.LineRange != "" {
			location = " @" + ch.LineRange
		}
		line := fmt.Sprintf("  %s %s%s",
			ui.DiffHunkStyle.Render("Δ"),
			funcStyle.Render(ch.FunctionName),
			rangeStyle.Render(location),
		)
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) refreshFileViewport() {
	if m.fileCursor < m.fileViewport.YOffset() {
		m.fileViewport.SetYOffset(m.fileCursor)
	} else if m.fileViewport.Height() > 0 && m.fileCursor >= m.fileViewport.YOffset()+m.fileViewport.Height() {
		m.fileViewport.SetYOffset(m.fileCursor - m.fileViewport.Height() + 1)
	}

	m.fileViewport.SetContent(m.renderFileViewportContent())
}

func (m *Model) refreshLogViewport() {
	m.logViewport.SetContent(m.renderCommandLog(m.logViewport.Width()))
}

func (m *Model) renderCommandLog(width int) string {
	if len(m.commandLogs) == 0 {
		m.commandLogLineOffs = nil
		return ui.SubtleStyle.Render("  No commands executed yet.")
	}

	contentWidth := width - 6
	if contentWidth < 0 {
		contentWidth = 0
	}

	m.commandLogLineOffs = make([]int, len(m.commandLogs))
	lineNum := 0

	var sb strings.Builder
	for i, entry := range m.commandLogs {
		m.commandLogLineOffs[i] = lineNum

		timeStr := entry.Time.Format("15:04:05")
		repoStr := ui.BranchStyle.Render(entry.RepoName)
		cmdStr := ui.ValueStyle.Render(entry.Command)
		selected := i == m.commandLogCursor
		selectedRange := m.lineSelected(CommandLogPanel, i)

		status := ui.CleanStyle.Render("SUCCESS")
		if entry.Error != nil {
			status = ui.ErrorStyle.Render("FAILED")
		}

		headLine := fmt.Sprintf("  [%s] %s > %s : %s", timeStr, repoStr, cmdStr, status)
		if selected || selectedRange {
			headLine = ui.SelectedItemStyle.Render(headLine)
		}
		fmt.Fprintln(&sb, headLine)
		lineNum++

		if entry.Error != nil {
			errText := "Error: " + entry.Error.Error()
			wrappedErr := lipgloss.NewStyle().
				Foreground(ui.ColorError).
				Width(contentWidth).
				Render(errText)

			for _, line := range strings.Split(wrappedErr, "\n") {
				if selected || selectedRange {
					line = ui.SelectedItemStyle.Render(line)
				}
				fmt.Fprintf(&sb, "    %s\n", line)
				lineNum++
			}
		}

		if entry.Output != "" {
			wrappedOutput := lipgloss.NewStyle().
				Foreground(ui.ColorSubtle).
				Width(contentWidth).
				Render(strings.TrimSpace(entry.Output))

			for _, line := range strings.Split(wrappedOutput, "\n") {
				if selected || selectedRange {
					line = ui.SelectedItemStyle.Render(line)
				}
				fmt.Fprintf(&sb, "    %s\n", line)
				lineNum++
			}
		}

		if i < len(m.commandLogs)-1 {
			sb.WriteString("\n")
			lineNum++
		}
	}
	return sb.String()
}

func (m *Model) getPanelNumber(p Panel) string {
	visible := m.GetVisiblePanels()
	for i, vp := range visible {
		if vp == p {
			return fmt.Sprintf("%d", i+1)
		}
	}
	return "?"
}

func (m *Model) syncScrollPositions() {
	if m.repoViewport.Height() > 0 {
		filtered := m.filteredRepos()
		filteredIdx := 0
		if m.cursor >= 0 && m.cursor < len(m.repos) {
			for i, r := range filtered {
				if r.Path == m.repos[m.cursor].Path {
					filteredIdx = i
					break
				}
			}
		}
		if filteredIdx < m.repoViewport.YOffset() {
			m.repoViewport.SetYOffset(filteredIdx)
		} else if filteredIdx >= m.repoViewport.YOffset()+m.repoViewport.Height() {
			m.repoViewport.SetYOffset(filteredIdx - m.repoViewport.Height() + 1)
		}
	}

	if m.fileViewport.Height() > 0 {
		if m.fileCursor < m.fileViewport.YOffset() {
			m.fileViewport.SetYOffset(m.fileCursor)
		} else if m.fileCursor >= m.fileViewport.YOffset()+m.fileViewport.Height() {
			m.fileViewport.SetYOffset(m.fileCursor - m.fileViewport.Height() + 1)
		}
	}
}

// keepCursorVisible adjusts a vertical scroll offset so cursor stays within
// [offset, offset+visible) while clamping offset to valid bounds.
func keepCursorVisible(offset, cursor, visible, total int) int {
	if visible <= 0 || total <= visible {
		return 0
	}
	maxOffset := total - visible
	offset = clamp(offset, 0, maxOffset)
	cursor = clamp(cursor, 0, total-1)
	if cursor < offset {
		offset = cursor
	} else if cursor >= offset+visible {
		offset = cursor - visible + 1
	}
	return clamp(offset, 0, maxOffset)
}

// renderScrollbarLines attaches a right-edge scrollbar column to visibleLines
// when totalLines exceeds height.
func renderScrollbarLines(visibleLines []string, offset, height, totalLines, contentWidth int, active bool) string {
	if height <= 0 || totalLines <= height {
		return strings.Join(visibleLines, "\n")
	}

	thumbHeight := height * height / totalLines
	if thumbHeight < 1 {
		thumbHeight = 1
	}
	if thumbHeight > height {
		thumbHeight = height
	}

	scrollableRange := totalLines - height
	thumbRange := height - thumbHeight

	thumbStart := 0
	if scrollableRange > 0 {
		thumbStart = clamp(offset*thumbRange/scrollableRange, 0, height-thumbHeight)
	}

	activeThumbStyle := ui.ScrollbarThumbActiveStyle
	inactiveThumbStyle := ui.ScrollbarThumbInactiveStyle
	trackStyle := ui.ScrollbarTrackStyle

	outLines := make([]string, height)
	for i := 0; i < height; i++ {
		line := ""
		if i < len(visibleLines) {
			line = visibleLines[i]
		}
		w := lipgloss.Width(line)
		if contentWidth > 0 && w > contentWidth {
			line = ansi.Truncate(line, contentWidth, "…")
			w = lipgloss.Width(line)
		}
		if w < contentWidth {
			line += strings.Repeat(" ", contentWidth-w)
		}

		var glyph string
		if i >= thumbStart && i < thumbStart+thumbHeight {
			if active {
				glyph = activeThumbStyle.Render("┃")
			} else {
				glyph = inactiveThumbStyle.Render("┃")
			}
		} else {
			glyph = trackStyle.Render("│")
		}

		outLines[i] = line + " " + glyph
	}

	return strings.Join(outLines, "\n")
}

func renderViewportWithScrollbar(vp viewport.Model, active bool) string {
	view := vp.View()
	totalLines := vp.TotalLineCount()
	visibleLines := vp.Height()
	yOffset := vp.YOffset()

	if visibleLines <= 0 || totalLines <= visibleLines {
		return view
	}

	lines := strings.Split(view, "\n")
	maxWidth := vp.Width()
	if maxWidth < 1 {
		maxWidth = 1
	}

	return renderScrollbarLines(lines, yOffset, visibleLines, totalLines, maxWidth, active)
}
