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
	diffMinFileListWidth = 22

	// diffSplitMinWidth is the minimum diff viewport width required to render
	// a readable side-by-side split view before falling back to unified mode.
	diffSplitMinWidth = 76

	// diffTabWidth is the visual tab stop width used when rendering diff lines.
	diffTabWidth = 4

	// diffHScrollStep is the horizontal pan step in columns when wrap is off.
	diffHScrollStep = 8
)

// diffFileListWidth computes responsive width for the left-hand files column.
// In split mode it stays slightly tighter so both code columns have maximum room.
func diffFileListWidth(totalWidth int, split bool) int {
	if split {
		switch {
		case totalWidth < 100:
			return 24
		case totalWidth < 130:
			return 28
		case totalWidth < 170:
			return 32
		default:
			return 36
		}
	}
	switch {
	case totalWidth < 90:
		return 24
	case totalWidth < 120:
		return 30
	case totalWidth < 160:
		return 36
	default:
		return 40
	}
}

// renderDiffViewer draws the full-screen diff: collapsible files sidebar on the
// left, and the selected file's diff on the right.
func (m *Model) renderDiffViewer(width, height int) string {
	if m.diffHideFiles {
		return m.renderDiffPane(width, height)
	}

	listWidth := diffFileListWidth(width, m.splitDiff)
	if listWidth > width/2 {
		listWidth = width / 2
	}
	if listWidth < diffMinFileListWidth && width >= diffMinFileListWidth*2 {
		listWidth = diffMinFileListWidth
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
		rows = append(rows, ansi.Truncate(row, width, "…"))
	}

	return lipgloss.NewStyle().Width(width).Render(
		clipToBox(strings.Join(rows, "\n"), width, height))
}

// runeDisplayWidth returns the terminal cell width of r, with a fast path for
// printable ASCII runes to avoid per-rune string allocation in hot diff loops.
func runeDisplayWidth(r rune) int {
	if r >= 0x20 && r < 0x7f {
		return 1
	}
	w := ansi.StringWidth(string(r))
	if w < 0 {
		return 0
	}
	return w
}

// truncatePathLeft shortens a path from the left, keeping directory suffixes
// and respecting terminal cell width for multi-byte / wide Unicode characters.
func truncatePathLeft(path string, width int) string {
	if width <= 1 {
		return ""
	}
	if ansi.StringWidth(path) <= width {
		return path
	}
	runes := []rune(path)
	budget := width - 1 // reserve 1 column for "…"
	used := 0
	start := len(runes)
	for i := len(runes) - 1; i >= 0; i-- {
		rw := runeDisplayWidth(runes[i])
		if used+rw > budget {
			break
		}
		used += rw
		start = i
	}
	return "…" + string(runes[start:])
}

func (m *Model) isEffectiveSplit(vpWidth int) bool {
	return m.splitDiff && vpWidth >= diffSplitMinWidth
}

func (m *Model) renderDiffPane(width, height int) string {
	// renderViewportWithScrollbar appends 2 characters (" " + glyph) when the
	// scrollbar is drawn. Sizing the viewport to width - 2 guarantees total
	// rendered line width never exceeds width and the scrollbar is never clipped.
	vpWidth := width - 2
	if vpWidth < 10 {
		vpWidth = 10
	}

	header := m.renderDiffHeader(width, vpWidth)
	headerHeight := lipgloss.Height(header)

	bodyHeight := height - headerHeight
	if bodyHeight < 1 {
		bodyHeight = 1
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

func (m *Model) renderDiffHeader(width, vpWidth int) string {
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
			ui.DiffDelStyle.Render(fmt.Sprintf("-%d", m.parsedDiff.Removed))
	} else if currentFile.AddedLines > 0 || currentFile.DeletedLines > 0 {
		stats = ui.DiffAddStyle.Render(fmt.Sprintf("+%d", currentFile.AddedLines)) + " " +
			ui.DiffDelStyle.Render(fmt.Sprintf("-%d", currentFile.DeletedLines))
	}
	if m.diffFetching {
		stats = ui.SpinnerStyle.Render(m.spinnerView() + " loading")
	}

	var modeTags []string
	if m.isEffectiveSplit(vpWidth) {
		modeTags = append(modeTags, "[split]")
	} else {
		modeTags = append(modeTags, "[unified]")
	}
	if m.diffWrap {
		modeTags = append(modeTags, "[wrap]")
	} else if m.diffHScroll > 0 {
		modeTags = append(modeTags, fmt.Sprintf("[+%d]", m.diffHScroll))
	}
	if m.diffHideFiles {
		modeTags = append(modeTags, "[zoom]")
	}
	if m.diffIgnoreWhitespace {
		modeTags = append(modeTags, "[no-ws]")
	}
	if m.diffSearchQuery != "" {
		modeTags = append(modeTags, "[/"+truncateRunes(m.diffSearchQuery, 12)+"]")
	}
	viewModePill := ui.SubtleStyle.Render(strings.Join(modeTags, " ") + " ")

	rightPart := viewModePill + stats + " "
	rightWidth := ansi.StringWidth(rightPart)

	availLeft := width - rightWidth - 1
	if availLeft < 5 {
		availLeft = 5
	}

	title := badgePill + ui.ValueStyle.Bold(true).Render(baseName)
	if dirName != "" && ansi.StringWidth(title)+ansi.StringWidth(dirName)+2 <= availLeft {
		title += "  " + ui.SubtleStyle.Render(dirName)
	}
	if ansi.StringWidth(title) > availLeft {
		title = ansi.Truncate(title, availLeft, "…")
	}

	gap := width - ansi.StringWidth(title) - rightWidth
	if gap < 1 {
		gap = 1
	}

	headerLine := ansi.Truncate(title+strings.Repeat(" ", gap)+rightPart, width, "…")

	return lipgloss.JoinVertical(lipgloss.Left,
		headerLine,
		ui.SubtleStyle.Render(strings.Repeat("─", max(width, 1))),
	)
}

// renderDiffBody lays out the parsed diff in either Side-by-Side (split)
// or Unified mode with soft wrapping or horizontal scrolling and inline diff
// highlights.
func (m *Model) renderDiffBody(width int) string {
	m.diffHunkRows = m.diffHunkRows[:0]

	if m.diffFetching {
		return ui.SpinnerStyle.Render("  " + m.spinnerView() + " Loading diff…")
	}
	if len(m.parsedDiff.Lines) == 0 {
		if m.currentDiff != "" {
			return ui.SubtleStyle.Render("  " + m.currentDiff)
		}
		return ui.SubtleStyle.Render("  No changes to show")
	}

	var out string
	if m.isEffectiveSplit(width) {
		out = m.renderSplitDiffBody(width)
	} else {
		out = m.renderUnifiedDiffBody(width)
	}
	m.diffRenderedRaw = out
	m.diffRenderedLines = nil
	return out
}

func renderHunkBanner(hunkText string, width int) string {
	rangePart, contextPart := parseHunkHeader(hunkText)
	left := " " + rangePart + " "
	leftW := ansi.StringWidth(left)

	if leftW >= width {
		return ui.DiffHunkRangeStyle.Render(ansi.Truncate(left, width, "…"))
	}

	rem := width - leftW
	if contextPart == "" {
		return ui.DiffHunkRangeStyle.Render(left) +
			ui.DiffHunkContextStyle.Render(strings.Repeat(" ", rem))
	}

	ctx := " " + contextPart
	if ansi.StringWidth(ctx) > rem {
		ctx = ansi.Truncate(ctx, rem, "…")
	}
	pad := rem - ansi.StringWidth(ctx)
	if pad < 0 {
		pad = 0
	}
	return ui.DiffHunkRangeStyle.Render(left) +
		ui.DiffHunkContextStyle.Render(ctx+strings.Repeat(" ", pad))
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

	// When a file is purely deleted or purely added without any context lines,
	// a side-by-side view leaves half the screen completely blank. Render full
	// width with a clear file status banner instead.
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
	const sepWidth = 3

	leftColWidth := (width - sepWidth) / 2
	rightColWidth := width - leftColWidth - sepWidth

	gw := gutterWidthFor(m.parsedDiff.MaxLineNum)
	// Per-side prefix is: lineNum (gw) + " " (1) + sign (1) + " " (1) = gw + 3.
	prefixW := gw + 3
	leftCodeWidth := max(leftColWidth-prefixW, 4)
	rightCodeWidth := max(rightColWidth-prefixW, 4)

	styledSep := ui.SubtleStyle.Render(separator)
	lines := make([]string, 0, len(m.parsedDiff.SplitLines))

	for _, sl := range m.parsedDiff.SplitLines {
		if sl.IsHunkHeader {
			m.diffHunkRows = append(m.diffHunkRows, len(lines))
			lines = append(lines, renderHunkBanner(sl.HunkText, width))
			continue
		}
		if sl.IsMeta {
			lines = append(lines, ui.SubtleStyle.Render("  "+ansi.Truncate(sl.HunkText, max(width-2, 1), "…")))
			continue
		}

		leftExpanded := expandDiffTabs(sl.LeftText, diffTabWidth)
		rightExpanded := expandDiffTabs(sl.RightText, diffTabWidth)

		var leftSpans, rightSpans []inlineSpan
		if sl.LeftKind == diffRemoved && sl.RightKind == diffAdded {
			leftSpans, rightSpans = computeInlineDiff(leftExpanded, rightExpanded)
		} else {
			if sl.LeftLineNum > 0 || sl.LeftKind != diffContext {
				leftSpans = []inlineSpan{{Text: leftExpanded}}
			}
			if sl.RightLineNum > 0 || sl.RightKind != diffContext {
				rightSpans = []inlineSpan{{Text: rightExpanded}}
			}
		}

		leftExists := sl.LeftLineNum > 0 || sl.LeftKind == diffRemoved
		rightExists := sl.RightLineNum > 0 || sl.RightKind == diffAdded

		var leftRows, rightRows [][]inlineSpan
		if m.diffWrap {
			if leftExists {
				leftRows = wrapSpans(leftSpans, leftCodeWidth)
			}
			if rightExists {
				rightRows = wrapSpans(rightSpans, rightCodeWidth)
			}
		} else {
			if leftExists {
				leftRows = [][]inlineSpan{sliceSpansForDisplay(leftSpans, m.diffHScroll, leftCodeWidth)}
			}
			if rightExists {
				rightRows = [][]inlineSpan{sliceSpansForDisplay(rightSpans, m.diffHScroll, rightCodeWidth)}
			}
		}

		rowCount := max(len(leftRows), len(rightRows), 1)
		for r := 0; r < rowCount; r++ {
			var leftCell, rightCell string

			if r < len(leftRows) {
				lineNum := 0
				if r == 0 {
					lineNum = sl.LeftLineNum
				}
				leftCell = renderSplitCell(
					lineNum, r > 0, sl.LeftKind, leftRows[r],
					gw, leftCodeWidth, leftColWidth,
				)
			} else {
				leftCell = renderEmptySplitCell(leftColWidth)
			}

			if r < len(rightRows) {
				lineNum := 0
				if r == 0 {
					lineNum = sl.RightLineNum
				}
				rightCell = renderSplitCell(
					lineNum, r > 0, sl.RightKind, rightRows[r],
					gw, rightCodeWidth, rightColWidth,
				)
			} else {
				rightCell = renderEmptySplitCell(rightColWidth)
			}

			lines = append(lines, leftCell+styledSep+rightCell)
		}
	}

	return strings.Join(lines, "\n")
}

func renderSplitCell(lineNum int, isContinuation bool, kind diffLineKind, spans []inlineSpan, gw, codeWidth, colWidth int) string {
	numStr := strings.Repeat(" ", gw)
	if lineNum > 0 {
		numStr = fmt.Sprintf("%*d", gw, lineNum)
	} else if isContinuation {
		numStr = strings.Repeat(" ", max(gw-1, 0)) + "↪"
	}

	var gutter, sign, code string
	switch kind {
	case diffRemoved:
		gutter = ui.DiffGutterDelStyle.Render(numStr + " ")
		signChar := "- "
		if isContinuation {
			signChar = "  "
		}
		sign = ui.DiffGutterDelStyle.Render(signChar)
		code = renderSpansCell(spans, codeWidth, ui.DiffDelBgStyle, ui.DiffDelEmphasisStyle, true)
	case diffAdded:
		gutter = ui.DiffGutterAddStyle.Render(numStr + " ")
		signChar := "+ "
		if isContinuation {
			signChar = "  "
		}
		sign = ui.DiffGutterAddStyle.Render(signChar)
		code = renderSpansCell(spans, codeWidth, ui.DiffAddBgStyle, ui.DiffAddEmphasisStyle, true)
	default:
		if isContinuation {
			gutter = ui.DiffWrapIndicator.Render(numStr + " ")
		} else {
			gutter = ui.DiffGutterStyle.Render(numStr + " ")
		}
		sign = "  "
		code = renderSpansCell(spans, codeWidth, ui.ValueStyle, ui.ValueStyle, false)
	}

	cell := gutter + sign + code
	if w := ansi.StringWidth(cell); w < colWidth {
		cell += strings.Repeat(" ", colWidth-w)
	} else if w > colWidth {
		cell = ansi.Truncate(cell, colWidth, "")
	}
	return cell
}

func renderEmptySplitCell(colWidth int) string {
	if colWidth <= 0 {
		return ""
	}
	return ui.DiffEmptyBgStyle.Render(strings.Repeat(" ", colWidth))
}

func (m *Model) renderDeletedOnlyBody(width int) string {
	gw := gutterWidthFor(m.parsedDiff.MaxLineNum)
	prefixW := gw + 3
	codeWidth := max(width-prefixW, 10)

	lines := make([]string, 0, len(m.parsedDiff.Lines)+1)
	banner := fmt.Sprintf(" ✕ File Deleted (%d lines removed) ", m.parsedDiff.Removed)
	pad := max(width-ansi.StringWidth(banner), 0)
	lines = append(lines, ui.DiffGutterDelStyle.Bold(true).Render(banner+strings.Repeat(" ", pad)))

	for _, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		if dl.Kind == diffHunkHeader {
			m.diffHunkRows = append(m.diffHunkRows, len(lines))
			lines = append(lines, renderHunkBanner(dl.Text, width))
			continue
		}
		expanded := expandDiffTabs(dl.Text, diffTabWidth)
		spans := []inlineSpan{{Text: expanded}}
		var rows [][]inlineSpan
		if m.diffWrap {
			rows = wrapSpans(spans, codeWidth)
		} else {
			rows = [][]inlineSpan{sliceSpansForDisplay(spans, m.diffHScroll, codeWidth)}
		}
		for r, rowSpans := range rows {
			lineNum := 0
			if r == 0 {
				lineNum = dl.OldLine
			}
			lines = append(lines, renderSplitCell(lineNum, r > 0, diffRemoved, rowSpans, gw, codeWidth, width))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderAddedOnlyBody(width int) string {
	gw := gutterWidthFor(m.parsedDiff.MaxLineNum)
	prefixW := gw + 3
	codeWidth := max(width-prefixW, 10)

	lines := make([]string, 0, len(m.parsedDiff.Lines)+1)
	banner := fmt.Sprintf(" + New File (%d lines added) ", m.parsedDiff.Added)
	pad := max(width-ansi.StringWidth(banner), 0)
	lines = append(lines, ui.DiffGutterAddStyle.Bold(true).Render(banner+strings.Repeat(" ", pad)))

	for _, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		if dl.Kind == diffHunkHeader {
			m.diffHunkRows = append(m.diffHunkRows, len(lines))
			lines = append(lines, renderHunkBanner(dl.Text, width))
			continue
		}
		expanded := expandDiffTabs(dl.Text, diffTabWidth)
		spans := []inlineSpan{{Text: expanded}}
		var rows [][]inlineSpan
		if m.diffWrap {
			rows = wrapSpans(spans, codeWidth)
		} else {
			rows = [][]inlineSpan{sliceSpansForDisplay(spans, m.diffHScroll, codeWidth)}
		}
		for r, rowSpans := range rows {
			lineNum := 0
			if r == 0 {
				lineNum = dl.NewLine
			}
			lines = append(lines, renderSplitCell(lineNum, r > 0, diffAdded, rowSpans, gw, codeWidth, width))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderUnifiedDiffBody(width int) string {
	if len(m.parsedDiff.Lines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}

	gw := gutterWidthFor(m.parsedDiff.MaxLineNum)
	// Unified prefix: oldNum(gw) + " " + newNum(gw) + " │ " (3) + sign(1) + " " (1) = 2*gw + 6
	prefixWidth := gw*2 + 6
	codeWidth := max(width-prefixWidth, 10)

	// Precompute intraline diff spans for paired contiguous removed/added blocks.
	inlineMap := computeUnifiedInlineSpans(m.parsedDiff.Lines)

	lines := make([]string, 0, len(m.parsedDiff.Lines))
	for i, dl := range m.parsedDiff.Lines {
		if isDiffNoise(dl) {
			continue
		}
		switch dl.Kind {
		case diffHunkHeader:
			m.diffHunkRows = append(m.diffHunkRows, len(lines))
			lines = append(lines, renderHunkBanner(dl.Text, width))
			continue
		case diffFileHeader, diffMeta:
			lines = append(lines, ui.SubtleStyle.Render(ansi.Truncate(expandDiffTabs(dl.Text, diffTabWidth), width, "…")))
			continue
		}

		spans, ok := inlineMap[i]
		if !ok {
			spans = []inlineSpan{{Text: expandDiffTabs(dl.Text, diffTabWidth)}}
		}

		var rows [][]inlineSpan
		if m.diffWrap {
			rows = wrapSpans(spans, codeWidth)
		} else {
			rows = [][]inlineSpan{sliceSpansForDisplay(spans, m.diffHScroll, codeWidth)}
		}

		for r, rowSpans := range rows {
			lines = append(lines, renderUnifiedDiffRow(dl, r > 0, rowSpans, gw, codeWidth, width))
		}
	}

	if len(lines) == 0 {
		return ui.SubtleStyle.Render("  No changes to show")
	}
	return strings.Join(lines, "\n")
}

// computeUnifiedInlineSpans pairs contiguous blocks of removed and added lines
// so unified view gets the same word-level intraline highlights as split view.
func computeUnifiedInlineSpans(lines []diffLine) map[int][]inlineSpan {
	result := make(map[int][]inlineSpan)
	i := 0
	for i < len(lines) {
		if lines[i].Kind != diffRemoved {
			i++
			continue
		}
		remStart := i
		for i < len(lines) && lines[i].Kind == diffRemoved {
			i++
		}
		remEnd := i
		addStart := i
		for i < len(lines) && lines[i].Kind == diffAdded {
			i++
		}
		addEnd := i

		pairs := min(remEnd-remStart, addEnd-addStart)
		for k := 0; k < pairs; k++ {
			oldText := expandDiffTabs(lines[remStart+k].Text, diffTabWidth)
			newText := expandDiffTabs(lines[addStart+k].Text, diffTabWidth)
			oldSpans, newSpans := computeInlineDiff(oldText, newText)
			result[remStart+k] = oldSpans
			result[addStart+k] = newSpans
		}
	}
	return result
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

func renderUnifiedDiffRow(dl diffLine, isContinuation bool, spans []inlineSpan, gw, codeWidth, totalWidth int) string {
	oldNum := strings.Repeat(" ", gw)
	newNum := strings.Repeat(" ", gw)
	if !isContinuation {
		if dl.OldLine > 0 {
			oldNum = fmt.Sprintf("%*d", gw, dl.OldLine)
		}
		if dl.NewLine > 0 {
			newNum = fmt.Sprintf("%*d", gw, dl.NewLine)
		}
	} else {
		newNum = strings.Repeat(" ", max(gw-1, 0)) + "↪"
	}

	var gutter, sign, code string
	sep := ui.SubtleStyle.Render(" │ ")

	switch dl.Kind {
	case diffAdded:
		gutter = ui.DiffGutterAddStyle.Render(oldNum+" "+newNum) + sep
		signStr := "+ "
		if isContinuation {
			signStr = "  "
		}
		sign = ui.DiffGutterAddStyle.Render(signStr)
		code = renderSpansCell(spans, codeWidth, ui.DiffAddBgStyle, ui.DiffAddEmphasisStyle, true)
	case diffRemoved:
		gutter = ui.DiffGutterDelStyle.Render(oldNum+" "+newNum) + sep
		signStr := "- "
		if isContinuation {
			signStr = "  "
		}
		sign = ui.DiffGutterDelStyle.Render(signStr)
		code = renderSpansCell(spans, codeWidth, ui.DiffDelBgStyle, ui.DiffDelEmphasisStyle, true)
	default:
		if isContinuation {
			gutter = ui.DiffWrapIndicator.Render(oldNum+" "+newNum) + sep
		} else {
			gutter = ui.DiffGutterStyle.Render(oldNum+" "+newNum) + sep
		}
		sign = "  "
		code = renderSpansCell(spans, codeWidth, ui.ValueStyle, ui.ValueStyle, false)
	}

	row := gutter + sign + code
	if ansi.StringWidth(row) > totalWidth {
		return ansi.Truncate(row, totalWidth, "")
	}
	return row
}

// wrapSpans splits styled inline spans into visual rows of at most maxWidth
// terminal columns, preserving emphasis across line breaks.
func wrapSpans(spans []inlineSpan, maxWidth int) [][]inlineSpan {
	if maxWidth < 1 {
		maxWidth = 1
	}

	var rows [][]inlineSpan
	var curRow []inlineSpan
	curW := 0

	flushRow := func() {
		rows = append(rows, curRow)
		curRow = nil
		curW = 0
	}

	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		var seg strings.Builder
		flushSeg := func() {
			if seg.Len() > 0 {
				curRow = append(curRow, inlineSpan{Text: seg.String(), Emphasized: sp.Emphasized})
				seg.Reset()
			}
		}

		for _, r := range sp.Text {
			rw := runeDisplayWidth(r)
			if curW+rw > maxWidth && curW > 0 {
				flushSeg()
				flushRow()
			}
			seg.WriteRune(r)
			curW += rw
			if curW >= maxWidth {
				flushSeg()
				flushRow()
			}
		}
		flushSeg()
	}

	if len(curRow) > 0 || len(rows) == 0 {
		rows = append(rows, curRow)
	}
	return rows
}

// sliceSpansForDisplay extracts a horizontal window [offset, offset+maxWidth)
// from spans for nowrap horizontal scrolling, adding subtle edge markers when
// content extends past the viewport.
func sliceSpansForDisplay(spans []inlineSpan, offset, maxWidth int) []inlineSpan {
	if maxWidth < 1 {
		return nil
	}
	if offset < 0 {
		offset = 0
	}

	var out []inlineSpan
	col := 0
	taken := 0
	clippedRight := false

	for _, sp := range spans {
		var seg strings.Builder
		for _, r := range sp.Text {
			rw := runeDisplayWidth(r)
			if col+rw <= offset {
				col += rw
				continue
			}
			if taken+rw > maxWidth {
				clippedRight = true
				break
			}
			seg.WriteRune(r)
			col += rw
			taken += rw
		}
		if seg.Len() > 0 {
			out = append(out, inlineSpan{Text: seg.String(), Emphasized: sp.Emphasized})
		}
		if clippedRight {
			break
		}
	}

	if clippedRight && maxWidth >= 2 {
		out = replaceLastDisplayColumn(out, "›")
	}
	return out
}

func replaceLastDisplayColumn(spans []inlineSpan, marker string) []inlineSpan {
	if len(spans) == 0 {
		return []inlineSpan{{Text: marker}}
	}
	last := &spans[len(spans)-1]
	runes := []rune(last.Text)
	if len(runes) > 0 {
		last.Text = string(runes[:len(runes)-1]) + marker
	}
	return spans
}

// renderSpansCell renders spans with baseStyle/emphStyle and pads to exact width.
func renderSpansCell(spans []inlineSpan, width int, baseStyle, emphStyle lipgloss.Style, fillBg bool) string {
	var b strings.Builder
	used := 0
	for _, sp := range spans {
		if sp.Text == "" {
			continue
		}
		w := ansi.StringWidth(sp.Text)
		if used+w > width {
			rem := width - used
			if rem <= 0 {
				break
			}
			text := ansi.Truncate(sp.Text, rem, "")
			w = ansi.StringWidth(text)
			if sp.Emphasized {
				b.WriteString(emphStyle.Render(text))
			} else {
				b.WriteString(baseStyle.Render(text))
			}
			used += w
			break
		}
		if sp.Emphasized {
			b.WriteString(emphStyle.Render(sp.Text))
		} else {
			b.WriteString(baseStyle.Render(sp.Text))
		}
		used += w
	}

	if used < width {
		pad := strings.Repeat(" ", width-used)
		if fillBg {
			b.WriteString(baseStyle.Render(pad))
		} else {
			b.WriteString(pad)
		}
	}
	return b.String()
}

// markDiffStale marks the diff viewport as needing a single re-render on the
// next View() pass, avoiding double renders and obeying RULES.md.
func (m *Model) markDiffStale() {
	m.diffContentStale = true
}

// refreshDiffViewport re-renders the diff into its viewport immediately.
func (m *Model) refreshDiffViewport() {
	width := m.diffViewport.Width()
	if width <= 0 {
		width = 80
	}
	m.diffViewport.SetContent(m.renderDiffBody(width))
	m.diffContentStale = false
}

// jumpHunk moves the diff viewport to the next or previous hunk header.
func (m *Model) jumpHunk(direction int) {
	if m.diffContentStale {
		m.refreshDiffViewport()
	}
	starts := m.diffHunkRows
	if len(starts) == 0 {
		if m.splitDiff {
			starts = m.parsedDiff.SplitHunkStarts
		} else {
			starts = m.parsedDiff.HunkStarts
		}
	}
	if len(starts) == 0 {
		m.statusMsg = "No hunks in this diff"
		return
	}

	current := m.diffViewport.YOffset()
	target := -1
	if direction > 0 {
		for _, start := range starts {
			if start > current {
				target = start
				break
			}
		}
	} else {
		for _, start := range starts {
			if start < current {
				target = start
				continue
			}
			break
		}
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
	if direction > 0 && m.diffViewport.YOffset() <= current {
		m.statusMsg = "Last hunk"
	} else if direction < 0 && m.diffViewport.YOffset() >= current {
		m.statusMsg = "First hunk"
	}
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
	m.diffHScroll = 0
	m.statusMsg = ""
	return m, m.fetchFilesCmd(r.Path)
}

// handleDiffKeys drives the full-screen diff: files with j/k, hunks with J/K,
// view toggle with v, wrap with w, sidebar zoom with z, horizontal scroll with
// h/l when unwrapped, and the diff body with scrolling motions.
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
		m.previousPanel = m.activePanel
		m.pushOverlay(OverlayHelp)
		m.activePanel = HelpPanel
		m.helpSearchInput.Reset()
		m.helpViewport.GotoTop()
		return m, m.helpSearchInput.Focus()

	case seq == "v" || seq == "tab":
		m.splitDiff = !m.splitDiff
		m.diffHScroll = 0
		m.markDiffStale()
		return m, nil

	case seq == "w":
		m.diffWrap = !m.diffWrap
		m.diffHScroll = 0
		m.markDiffStale()
		return m, nil

	case seq == "W":
		m.diffIgnoreWhitespace = !m.diffIgnoreWhitespace
		if m.diffIgnoreWhitespace {
			m.statusMsg = "Whitespace changes hidden (-w)"
		} else {
			m.statusMsg = "Whitespace changes shown"
		}
		if r := m.selectedRepo(); r != nil && m.fileCursor < len(m.files) {
			m.diffFetching = true
			return m, m.fetchDiffCmd(r.Path, m.files[m.fileCursor])
		}
		return m, nil

	case seq == "/":
		m.pushOverlay(OverlayInput)
		m.inputAction = "diff_search"
		m.commitInput.Reset()
		m.commitInput.Placeholder = "Search in diff..."
		m.commitInput.SetValue(m.diffSearchQuery)
		m.commitInput.CursorEnd()
		return m, m.commitInput.Focus()

	case seq == "n":
		m.jumpDiffSearch(1)
		return m, nil

	case seq == "N":
		m.jumpDiffSearch(-1)
		return m, nil

	case seq == "s":
		if m.diffCommitHash != "" {
			m.statusMsg = "Cannot stage hunks while inspecting a commit"
			return m, nil
		}
		r := m.selectedRepo()
		if r == nil || m.fileCursor >= len(m.files) {
			return m, nil
		}
		if m.files[m.fileCursor].Untracked {
			m.statusMsg = "Untracked file — press space to stage the whole file"
			return m, nil
		}
		hunkIdx := m.currentDiffHunkIndex()
		patch := extractHunkPatch(m.currentDiff, hunkIdx)
		if patch == "" {
			m.statusMsg = "No hunk available to stage"
			return m, nil
		}
		m.pendingHunkPatch = patch
		return m.promptConfirm(
			fmt.Sprintf("Stage hunk #%d?", hunkIdx+1),
			"This will apply only this hunk to the staging area (git apply --cached).",
			"stage_hunk",
		)

	case seq == "z":
		m.diffHideFiles = !m.diffHideFiles
		m.markDiffStale()
		return m, nil

	case seq == "l" || seq == "right":
		if !m.diffWrap {
			maxScroll := max(m.parsedDiff.MaxLineWidth, 200)
			next := min(m.diffHScroll+diffHScrollStep*count, maxScroll)
			if next != m.diffHScroll {
				m.diffHScroll = next
				m.markDiffStale()
			}
		}
		return m, nil

	case seq == "h" || seq == "left":
		if !m.diffWrap && m.diffHScroll > 0 {
			m.diffHScroll = max(0, m.diffHScroll-diffHScrollStep*count)
			m.markDiffStale()
		}
		return m, nil

	case seq == "0" || (seq == "" && msg.String() == "0"):
		if !m.diffWrap && m.diffHScroll != 0 {
			m.diffHScroll = 0
			m.markDiffStale()
		}
		return m, nil

	case seq == "e" || seq == "o":
		if m.diffCommitHash != "" {
			m.statusMsg = "Cannot open file while inspecting a commit"
			return m, nil
		}
		r := m.selectedRepo()
		if r != nil {
			if m.fileCursor >= 0 && m.fileCursor < len(m.files) {
				m.pendingEditorTarget = filepath.Join(r.Path, m.files[m.fileCursor].Name)
			} else {
				m.pendingEditorTarget = ""
			}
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

	case matchesSeq(seq, keys.Top...):
		m.diffViewport.GotoTop()
		return m, nil

	case matchesSeq(seq, keys.Bottom...):
		m.diffViewport.GotoBottom()
		return m, nil

	case matchesSeq(seq, keys.Space...):
		if m.diffCommitHash != "" {
			m.statusMsg = "Cannot stage while inspecting a commit"
			return m, nil
		}
		return m.toggleDiffFileStaged()

	case matchesSeq(seq, keys.Discard...):
		if m.diffCommitHash != "" {
			m.statusMsg = "Cannot discard while inspecting a commit"
			return m, nil
		}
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
	m.diffHScroll = 0
	m.diffHunkRows = m.diffHunkRows[:0]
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

func (m *Model) currentDiffHunkIndex() int {
	if m.diffContentStale {
		m.refreshDiffViewport()
	}
	starts := m.diffHunkRows
	if len(starts) == 0 {
		if m.splitDiff {
			starts = m.parsedDiff.SplitHunkStarts
		} else {
			starts = m.parsedDiff.HunkStarts
		}
	}
	if len(starts) == 0 {
		return -1
	}
	y := m.diffViewport.YOffset()
	idx := 0
	for i, row := range starts {
		if row <= y {
			idx = i
		} else {
			break
		}
	}
	return idx
}

func (m *Model) jumpDiffSearch(direction int) {
	q := strings.ToLower(strings.TrimSpace(m.diffSearchQuery))
	if q == "" {
		m.statusMsg = "Press / to search in diff"
		return
	}
	if m.diffContentStale {
		m.refreshDiffViewport()
	}
	if len(m.diffRenderedLines) == 0 && m.diffRenderedRaw != "" {
		m.diffRenderedLines = strings.Split(ansi.Strip(m.diffRenderedRaw), "\n")
	}
	if len(m.diffRenderedLines) == 0 {
		m.statusMsg = "No matches for " + m.diffSearchQuery
		return
	}

	var matches []int
	for i, line := range m.diffRenderedLines {
		if strings.Contains(strings.ToLower(line), q) {
			matches = append(matches, i)
		}
	}
	if len(matches) == 0 {
		m.statusMsg = "No matches for " + m.diffSearchQuery
		return
	}

	cur := m.diffViewport.YOffset()
	targetIdx := -1
	if direction >= 0 {
		for i, row := range matches {
			if row > cur {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			targetIdx = 0
		}
	} else {
		for i := len(matches) - 1; i >= 0; i-- {
			if matches[i] < cur {
				targetIdx = i
				break
			}
		}
		if targetIdx < 0 {
			targetIdx = len(matches) - 1
		}
	}

	m.diffViewport.SetYOffset(matches[targetIdx])
	m.statusMsg = fmt.Sprintf("Match %d/%d for %q", targetIdx+1, len(matches), m.diffSearchQuery)
}
