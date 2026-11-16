package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joaooliveiratech/monogit/internal/domain"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

const (
	// diffMinFileListWidth is the minimum width of the file column.
	diffMinFileListWidth = 26

	// diffGutterWidth is the width of one line-number column.
	diffGutterWidth = 4
)

// diffFileListWidth computes responsive width for the left-hand files column.
func diffFileListWidth(totalWidth int) int {
	switch {
	case totalWidth < 90:
		return 28
	case totalWidth < 120:
		return 34
	case totalWidth < 160:
		return 40
	default:
		return 44
	}
}

// renderDiffViewer draws the full-screen diff: files on the left, the selected
// file's diff on the right with old and new line numbers.
func (m *Model) renderDiffViewer(width, height int) string {
	listWidth := diffFileListWidth(width)
	if listWidth > width/2 {
		listWidth = width / 2
	}
	const separatorWidth = 3

	diffWidth := width - listWidth - separatorWidth
	if diffWidth < 20 {
		diffWidth = 20
	}

	files := m.renderDiffFileList(listWidth, height)
	diff := m.renderDiffPane(diffWidth, height)

	rule := ui.SubtleStyle.Render("│")
	rows := make([]string, height)
	for i := range rows {
		rows[i] = " " + rule + " "
	}
	separator := strings.Join(rows, "\n")

	return lipgloss.JoinHorizontal(lipgloss.Top, files, separator, diff)
}

// diffFileBadge returns the single-letter status marker and its colour.
func diffFileBadge(f domain.FileStatus) (string, lipgloss.Style) {
	switch {
	case f.Deleted:
		return "D", ui.DiffDelStyle
	case f.Untracked:
		return "A", ui.DiffAddStyle
	case f.Staged && !f.Modified:
		return "S", ui.SuccessStyle
	case f.Modified:
		return "M", ui.WarningStyle
	default:
		return "M", ui.WarningStyle
	}
}

func (m *Model) renderDiffFileList(width, height int) string {
	title := ui.PanelTitleStyle.Render(fmt.Sprintf("Files (%d)", len(m.files)))
	rows := []string{title, ui.SubtleStyle.Render(strings.Repeat("─", max(width, 1)))}

	if len(m.files) == 0 {
		rows = append(rows, ui.SubtleStyle.Render(" working tree clean"))
	}

	visible := height - len(rows)
	first := 0
	if visible > 0 && m.fileCursor >= visible {
		first = m.fileCursor - visible + 1
	}

	for i := first; i < len(m.files) && len(rows) < height; i++ {
		f := m.files[i]
		badge, badgeStyle := diffFileBadge(f)

		marker := "  "
		if i == m.fileCursor {
			marker = ui.CursorMarkerStyle.Render("▌ ")
		}
		selected := " "
		if m.fileSelections[i] {
			selected = ui.SuccessStyle.Render("✓")
		}

		statsStr := ""
		if f.AddedLines > 0 || f.DeletedLines > 0 {
			var parts []string
			if f.AddedLines > 0 {
				parts = append(parts, ui.DiffAddStyle.Render(fmt.Sprintf("+%d", f.AddedLines)))
			}
			if f.DeletedLines > 0 {
				parts = append(parts, ui.DiffDelStyle.Render(fmt.Sprintf("-%d", f.DeletedLines)))
			}
			statsStr = strings.Join(parts, " ")
		}

		statsWidth := ansi.StringWidth(statsStr)
		prefix := marker + badgeStyle.Render(badge) + selected + " "
		prefixWidth := ansi.StringWidth(prefix)

		availNameWidth := width - prefixWidth - statsWidth - 1
		if availNameWidth < 5 {
			availNameWidth = 5
		}

		baseName := filepath.Base(f.Name)
		dirName := filepath.Dir(f.Name)
		if dirName == "." {
			dirName = ""
		} else if !strings.HasSuffix(dirName, "/") {
			dirName += "/"
		}

		nameStyle := ui.ValueStyle
		if i == m.fileCursor {
			nameStyle = nameStyle.Bold(true)
		}

		var namePart string
		baseWidth := ansi.StringWidth(baseName)
		if baseWidth > availNameWidth {
			namePart = nameStyle.Render(truncateRunes(baseName, availNameWidth))
		} else if dirName != "" && availNameWidth-baseWidth >= 7 {
			dirAvail := availNameWidth - baseWidth - 1
			dirTrunc := truncatePathLeft(dirName, dirAvail)
			namePart = nameStyle.Render(baseName) + " " + ui.SubtleStyle.Render(dirTrunc)
		} else {
			namePart = nameStyle.Render(baseName)
		}

		leftPart := prefix + namePart
		gap := width - ansi.StringWidth(leftPart) - statsWidth
		if gap < 1 {
			gap = 1
		}

		row := leftPart + strings.Repeat(" ", gap) + statsStr
		rows = append(rows, truncateRunes(row, width))
	}

	return lipgloss.NewStyle().Width(width).Render(
		clipToBox(strings.Join(rows, "\n"), width, height))
}

// truncatePathLeft shortens a path from the left, keeping directory suffixes.
func truncatePathLeft(path string, width int) string {
	if width <= 1 {
		return ""
	}
	if ansi.StringWidth(path) <= width {
		return path
	}
	runes := []rune(path)
	keep := width - 1
	if keep >= len(runes) {
		return path
	}
	return "…" + string(runes[len(runes)-keep:])
}

func (m *Model) renderDiffPane(width, height int) string {
	header := m.renderDiffHeader(width)
	headerHeight := lipgloss.Height(header)

	bodyHeight := height - headerHeight
	if bodyHeight < 1 {
		bodyHeight = 1
	}

	// renderViewportWithScrollbar appends 2 characters (" " + glyph) when the scrollbar is drawn.
	// We size the viewport to width - 2 so the total rendered line width never exceeds width.
	// This prevents clipToBox from truncating lines and replacing the scrollbar with '…'.
	vpWidth := width - 2
	if vpWidth < 10 {
		vpWidth = 10
	}

	if m.diffViewport.Width() != vpWidth || m.diffViewport.Height() != bodyHeight || m.diffContentStale {
		m.diffViewport.SetWidth(vpWidth)
		m.diffViewport.SetHeight(bodyHeight)
		m.diffViewport.SetContent(m.renderDiffBody(vpWidth))
		m.diffContentStale = false
	}

	body := renderViewportWithScrollbar(m.diffViewport, true)
	return lipgloss.JoinVertical(lipgloss.Left, header, clipToBox(body, width, bodyHeight))
}

func (m *Model) renderDiffHeader(width int) string {
	name := "No file selected"
	var currentFile domain.FileStatus
	if m.fileCursor < len(m.files) {
		currentFile = m.files[m.fileCursor]
		name = currentFile.Name
	}

	baseName := filepath.Base(name)
	dirName := filepath.Dir(name)
	if dirName == "." {
		dirName = ""
	} else if dirName != "" && !strings.HasSuffix(dirName, "/") {
		dirName += "/"
	}

	badge, badgeStyle := diffFileBadge(currentFile)
	badgePill := badgeStyle.Render("[" + badge + "] ")

	stats := ""
	if m.parsedDiff.Added > 0 || m.parsedDiff.Removed > 0 {
		stats = ui.DiffAddStyle.Render(fmt.Sprintf("+%d", m.parsedDiff.Added)) + " " +
			ui.DiffDelStyle.Render(fmt.Sprintf("−%d", m.parsedDiff.Removed))
	} else if currentFile.AddedLines > 0 || currentFile.DeletedLines > 0 {
		stats = ui.DiffAddStyle.Render(fmt.Sprintf("+%d", currentFile.AddedLines)) + " " +
			ui.DiffDelStyle.Render(fmt.Sprintf("−%d", currentFile.DeletedLines))
	}
	if m.diffFetching {
		stats = ui.SpinnerStyle.Render(m.spinnerView() + " loading")
	}

	viewModePill := ""
	if m.splitDiff {
		viewModePill = ui.SubtleStyle.Render("[split] ")
	} else {
		viewModePill = ui.SubtleStyle.Render("[unified] ")
	}

	rightPart := viewModePill + stats
	rightWidth := ansi.StringWidth(rightPart)

	availLeft := width - rightWidth - 2
	if availLeft < 5 {
		availLeft = 5
	}

	title := badgePill + ui.ValueStyle.Bold(true).Render(baseName)
	if dirName != "" && ansi.StringWidth(title)+len(dirName)+2 < availLeft {
		title += "  " + ui.SubtleStyle.Render(dirName)
	}
	title = truncateRunes(title, availLeft)

	gap := width - ansi.StringWidth(title) - rightWidth
	if gap < 1 {
		gap = 1
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		title+strings.Repeat(" ", gap)+rightPart,
		ui.SubtleStyle.Render(strings.Repeat("─", max(width, 1))),
	)
}

// renderDiffBody lays out the parsed diff in either Side-by-Side (split)
// or Unified mode with clear visual indicators.
func (m *Model) renderDiffBody(width int) string {
	if m.diffFetching {
		return ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading diff…")
	}
	if len(m.parsedDiff.Lines) == 0 {
		if m.currentDiff != "" {
			return ui.SubtleStyle.Render("  " + m.currentDiff)
		}
		return ui.SubtleStyle.Render("  No changes to show")
	}

	if m.splitDiff && width >= 70 {
		return m.renderSplitDiffBody(width)
	}
	return m.renderUnifiedDiffBody(width)
}

func (m *Model) renderSplitDiffBody(width int) string {
	if len(m.parsedDiff.Lines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}

	hasContext := false
	for _, dl := range m.parsedDiff.Lines {
		if dl.Kind == diffContext {
			hasContext = true
			break
		}
	}

	// When a file is purely deleted or purely added without any context lines, a side-by-side
	// view leaves half the screen completely blank. For these files, render full width with clean banners.
	if !hasContext && m.parsedDiff.Added == 0 && m.parsedDiff.Removed > 0 {
		return m.renderDeletedOnlyBody(width)
	}
	if !hasContext && m.parsedDiff.Removed == 0 && m.parsedDiff.Added > 0 {
		return m.renderAddedOnlyBody(width)
	}

	if len(m.parsedDiff.SplitLines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}

	const separator = " │ "
	sepWidth := ansi.StringWidth(separator)

	colWidth := (width - sepWidth) / 2
	if colWidth < 20 {
		colWidth = 20
	}
	rightColWidth := width - colWidth - sepWidth
	if rightColWidth < 20 {
		rightColWidth = 20
	}

	leftCodeWidth := colWidth - diffGutterWidth - 4
	if leftCodeWidth < 5 {
		leftCodeWidth = 5
	}
	rightCodeWidth := rightColWidth - diffGutterWidth - 4
	if rightCodeWidth < 5 {
		rightCodeWidth = 5
	}

	lines := make([]string, 0, len(m.parsedDiff.SplitLines))
	for _, sl := range m.parsedDiff.SplitLines {
		if sl.IsHunkHeader {
			hunkText := sl.HunkText
			ruleLen := width - ansi.StringWidth(hunkText) - 4
			if ruleLen < 0 {
				ruleLen = 0
			}
			hunkRow := "── " + hunkText + " " + strings.Repeat("─", ruleLen)
			lines = append(lines, ui.DiffHunkStyle.Render(truncateRunes(hunkRow, width)))
			continue
		}

		// Left cell (old)
		leftGutter := blankNumber()
		if sl.LeftLineNum > 0 {
			leftGutter = fmt.Sprintf("%*d", diffGutterWidth, sl.LeftLineNum)
		}
		leftGutterStr := ui.DiffGutterStyle.Render(leftGutter) + ui.SubtleStyle.Render(" │ ")

		var leftMarker string
		var leftCode string
		switch sl.LeftKind {
		case diffRemoved:
			leftMarker = ui.DiffBarDelStyle.Render("▌")
			codeText := truncateRunes(sl.LeftText, leftCodeWidth)
			leftCode = ui.DiffDelBgStyle.Render(padRight(codeText, leftCodeWidth))
		case diffContext:
			leftMarker = " "
			leftCode = ui.ValueStyle.Render(truncateRunes(sl.LeftText, leftCodeWidth))
		default:
			leftMarker = " "
			leftCode = strings.Repeat(" ", leftCodeWidth)
		}
		leftCell := padRight(leftGutterStr+leftMarker+" "+leftCode, colWidth)

		// Right cell (new)
		rightGutter := blankNumber()
		if sl.RightLineNum > 0 {
			rightGutter = fmt.Sprintf("%*d", diffGutterWidth, sl.RightLineNum)
		}
		rightGutterStr := ui.DiffGutterStyle.Render(rightGutter) + ui.SubtleStyle.Render(" │ ")

		var rightMarker string
		var rightCode string
		switch sl.RightKind {
		case diffAdded:
			rightMarker = ui.DiffBarAddStyle.Render("▌")
			codeText := truncateRunes(sl.RightText, rightCodeWidth)
			rightCode = ui.DiffAddBgStyle.Render(padRight(codeText, rightCodeWidth))
		case diffContext:
			rightMarker = " "
			rightCode = ui.ValueStyle.Render(truncateRunes(sl.RightText, rightCodeWidth))
		default:
			rightMarker = " "
			rightCode = strings.Repeat(" ", rightCodeWidth)
		}
		rightCell := padRight(rightGutterStr+rightMarker+" "+rightCode, rightColWidth)

		lines = append(lines, leftCell+ui.SubtleStyle.Render(separator)+rightCell)
	}

	return strings.Join(lines, "\n")
}

func (m *Model) renderDeletedOnlyBody(width int) string {
	codeWidth := width - diffGutterWidth - 7
	if codeWidth < 10 {
		codeWidth = 10
	}
	lines := make([]string, 0, len(m.parsedDiff.Lines)+1)
	banner := fmt.Sprintf("── ✕ File Deleted (%d lines removed) ", m.parsedDiff.Removed)
	ruleLen := max(width-ansi.StringWidth(banner), 0)
	lines = append(lines, ui.DiffDelStyle.Render(banner+strings.Repeat("─", ruleLen)))

	for _, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		if dl.Kind == diffHunkHeader {
			hunkRow := "── " + dl.Text + " " + strings.Repeat("─", max(width-len(dl.Text)-4, 0))
			lines = append(lines, ui.DiffHunkStyle.Render(truncateRunes(hunkRow, width)))
			continue
		}
		lineNum := blankNumber()
		if dl.OldLine > 0 {
			lineNum = fmt.Sprintf("%*d", diffGutterWidth, dl.OldLine)
		}
		gutter := ui.DiffGutterStyle.Render(lineNum) + ui.SubtleStyle.Render(" │ ")
		marker := ui.DiffBarDelStyle.Render("▌ ")
		code := ui.DiffDelBgStyle.Render(padRight("- "+truncateRunes(dl.Text, codeWidth-2), codeWidth))
		lines = append(lines, gutter+marker+code)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderAddedOnlyBody(width int) string {
	codeWidth := width - diffGutterWidth - 7
	if codeWidth < 10 {
		codeWidth = 10
	}
	lines := make([]string, 0, len(m.parsedDiff.Lines)+1)
	banner := fmt.Sprintf("── ＋ New File (%d lines added) ", m.parsedDiff.Added)
	ruleLen := max(width-ansi.StringWidth(banner), 0)
	lines = append(lines, ui.DiffAddStyle.Render(banner+strings.Repeat("─", ruleLen)))

	for _, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		if dl.Kind == diffHunkHeader {
			hunkRow := "── " + dl.Text + " " + strings.Repeat("─", max(width-len(dl.Text)-4, 0))
			lines = append(lines, ui.DiffHunkStyle.Render(truncateRunes(hunkRow, width)))
			continue
		}
		lineNum := blankNumber()
		if dl.NewLine > 0 {
			lineNum = fmt.Sprintf("%*d", diffGutterWidth, dl.NewLine)
		}
		gutter := ui.DiffGutterStyle.Render(lineNum) + ui.SubtleStyle.Render(" │ ")
		marker := ui.DiffBarAddStyle.Render("▌ ")
		code := ui.DiffAddBgStyle.Render(padRight("+ "+truncateRunes(dl.Text, codeWidth-2), codeWidth))
		lines = append(lines, gutter+marker+code)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderUnifiedDiffBody(width int) string {
	if len(m.parsedDiff.Lines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}

	const prefixWidth = diffGutterWidth*2 + 4 + 2
	textWidth := width - prefixWidth
	if textWidth < 10 {
		textWidth = 10
	}

	lines := make([]string, 0, len(m.parsedDiff.Lines))
	for _, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		lines = append(lines, m.renderUnifiedDiffRow(dl, textWidth, width))
	}
	if len(lines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}
	return strings.Join(lines, "\n")
}

// isDiffNoise reports rows that repeat what the header already says. The blob
// hashes and the a/b paths carry nothing a reader needs while the file name is
// on screen; the mode and rename lines do, so they stay.
func isDiffNoise(dl diffLine) bool {
	switch dl.Kind {
	case diffFileHeader:
		return true
	case diffMeta:
		return strings.HasPrefix(dl.Text, "diff --git") ||
			strings.HasPrefix(dl.Text, "index ") ||
			strings.HasPrefix(dl.Text, "similarity index")
	}
	return false
}

func (m *Model) renderUnifiedDiffRow(dl diffLine, textWidth, totalWidth int) string {
	switch dl.Kind {
	case diffHunkHeader:
		hunkRow := "── " + dl.Text + " " + strings.Repeat("─", max(totalWidth-len(dl.Text)-4, 0))
		return ui.DiffHunkStyle.Render(truncateRunes(hunkRow, totalWidth))
	case diffFileHeader, diffMeta:
		return ui.SubtleStyle.Render(truncateRunes(dl.Text, totalWidth))
	}

	oldNum := blankNumber()
	newNum := blankNumber()
	if dl.OldLine > 0 {
		oldNum = fmt.Sprintf("%*d", diffGutterWidth, dl.OldLine)
	}
	if dl.NewLine > 0 {
		newNum = fmt.Sprintf("%*d", diffGutterWidth, dl.NewLine)
	}
	gutter := ui.DiffGutterStyle.Render(oldNum+" "+newNum) + ui.SubtleStyle.Render(" │ ")

	var marker string
	var code string
	switch dl.Kind {
	case diffAdded:
		marker = ui.DiffBarAddStyle.Render("▌ ")
		code = ui.DiffAddBgStyle.Render(padRight("+ "+truncateRunes(dl.Text, textWidth-2), textWidth))
	case diffRemoved:
		marker = ui.DiffBarDelStyle.Render("▌ ")
		code = ui.DiffDelBgStyle.Render(padRight("- "+truncateRunes(dl.Text, textWidth-2), textWidth))
	default:
		marker = "  "
		code = ui.ValueStyle.Render("  " + truncateRunes(dl.Text, textWidth-2))
	}

	return gutter + marker + code
}

func blankNumber() string {
	return strings.Repeat(" ", diffGutterWidth)
}

// refreshDiffViewport re-renders the diff into its viewport. Called whenever the
// diff, the selected file or the available width changes.
func (m *Model) refreshDiffViewport() {
	m.diffContentStale = true
	width := m.diffViewport.Width()
	if width <= 0 {
		width = 80
	}
	m.diffViewport.SetContent(m.renderDiffBody(width))
}

// jumpHunk moves the diff viewport to the next or previous hunk header.
func (m *Model) jumpHunk(direction int) {
	if m.splitDiff {
		if len(m.parsedDiff.SplitHunkStarts) == 0 {
			m.statusMsg = "No hunks in this diff"
			return
		}
		current := m.diffViewport.YOffset()
		target := -1
		if direction > 0 {
			target = m.parsedDiff.splitHunkAfter(current)
		} else {
			target = m.parsedDiff.splitHunkBefore(current)
		}
		if target < 0 {
			if direction > 0 {
				m.statusMsg = "Last hunk"
			} else {
				m.statusMsg = "First hunk"
			}
			return
		}
		m.diffViewport.SetYOffset(target)
		return
	}

	if len(m.parsedDiff.HunkStarts) == 0 {
		m.statusMsg = "No hunks in this diff"
		return
	}

	current := m.diffViewport.YOffset()
	target := -1
	if direction > 0 {
		target = m.parsedDiff.hunkAfter(current)
	} else {
		target = m.parsedDiff.hunkBefore(current)
	}

	if target < 0 {
		if direction > 0 {
			m.statusMsg = "Last hunk"
		} else {
			m.statusMsg = "First hunk"
		}
		return
	}
	m.diffViewport.SetYOffset(target)
}

// toggleDiffViewer opens the full-screen diff, or closes it when already open.
func (m *Model) toggleDiffViewer() (tea.Model, tea.Cmd) {
	if m.showDiff() {
		m.setDetailView(DetailLog)
		m.activePanel = RepoPanel
		m.refreshViewports()
		return m, nil
	}

	r := m.selectedRepo()
	if r == nil {
		return m, nil
	}

	m.cancelSpecialModes()
	m.setDetailView(DetailDiff)
	m.activePanel = DiffPanel
	m.fileCursor = 0
	m.splitDiff = m.width >= 100
	m.statusMsg = ""
	return m, m.fetchFilesCmd(r.Path)
}

// handleDiffKeys drives the full-screen diff: files with j/k, hunks with J/K,
// view toggle with v, and the diff body with scrolling motions.
func (m *Model) handleDiffKeys(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	seq, absorbed := m.consumePending(msg)
	if absorbed {
		return m, nil
	}
	count := m.countOr(1)
	m.clearPending()

	switch {
	case seq == "esc" || matchesSeq(seq, keys.Diff...) || seq == "q":
		m.setDetailView(DetailLog)
		m.activePanel = RepoPanel
		m.refreshViewports()
		return m, nil

	case seq == "ctrl+c":
		m.quitting = true
		return m, tea.Quit

	case matchesSeq(seq, keys.Help...) || matchesSeq(seq, keys.HelpAlt...):
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()

	case seq == "v" || seq == "tab":
		m.splitDiff = !m.splitDiff
		m.refreshDiffViewport()
		return m, nil

	case seq == "e" || seq == "o":
		r := m.selectedRepo()
		if r != nil {
			m.statusMsg = "Scanning for editors..."
			return m, m.scanEditorsCmd()
		}
		return m, nil

	case seq == "j" || seq == "down":
		return m.moveDiffFile(count)

	case seq == "k" || seq == "up":
		return m.moveDiffFile(-count)

	case seq == "J":
		for range count {
			m.jumpHunk(1)
		}
		return m, nil

	case seq == "K":
		for range count {
			m.jumpHunk(-1)
		}
		return m, nil

	case matchesSeq(seq, keys.HalfPageDown...):
		m.diffViewport.ScrollDown(m.diffViewport.Height() / 2 * count)
		return m, nil

	case matchesSeq(seq, keys.HalfPageUp...):
		m.diffViewport.ScrollUp(m.diffViewport.Height() / 2 * count)
		return m, nil

	case seq == "gg":
		m.diffViewport.GotoTop()
		return m, nil

	case matchesSeq(seq, keys.Bottom...):
		m.diffViewport.GotoBottom()
		return m, nil

	case matchesSeq(seq, keys.Space...):
		return m.toggleDiffFileStaged()

	case matchesSeq(seq, keys.Discard...):
		if m.fileCursor < len(m.files) {
			file := m.files[m.fileCursor]
			return m.promptConfirm(
				"Discard changes in '"+file.Name+"'?",
				"This will restore the file from Git.",
				"discard",
			)
		}
		return m, nil

	case matchesSeq(seq, keys.Copy...):
		return m.copyCurrentSelection()
	}

	return m, nil
}

func (m *Model) moveDiffFile(delta int) (tea.Model, tea.Cmd) {
	if len(m.files) == 0 {
		return m, nil
	}
	next := clamp(m.fileCursor+delta, 0, len(m.files)-1)
	if next == m.fileCursor {
		return m, nil
	}
	m.fileCursor = next

	r := m.selectedRepo()
	if r == nil {
		return m, nil
	}
	m.diffFetching = true
	m.currentDiff = ""
	m.parsedDiff = parsedDiff{}
	m.diffViewport.GotoTop()
	return m, m.fetchDiffCmd(r.Path, m.files[m.fileCursor])
}

func (m *Model) toggleDiffFileStaged() (tea.Model, tea.Cmd) {
	if m.fileCursor >= len(m.files) {
		return m, nil
	}
	r := m.selectedRepo()
	if r == nil {
		return m, nil
	}
	file := m.files[m.fileCursor]
	return m, m.toggleFileCmd(r.Path, file)
}
