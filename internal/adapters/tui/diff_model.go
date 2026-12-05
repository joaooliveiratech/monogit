package tui

import (
	"strconv"
	"strings"
)

// diffLineKind classifies one row of a unified diff.
type diffLineKind int

const (
	diffContext diffLineKind = iota
	diffAdded
	diffRemoved
	diffHunkHeader
	diffFileHeader
	diffMeta
)

// diffLine is one rendered row: the text plus the line numbers it carries on
// each side. A zero number means the row does not exist on that side.
type diffLine struct {
	Kind    diffLineKind
	Text    string
	OldLine int
	NewLine int
	// HunkIndex is the index of the hunk this line belongs to, or -1 outside
	// any hunk. Hunk motions use it to find the next header.
	HunkIndex int
}

// splitDiffLine represents one row in a side-by-side diff.
type splitDiffLine struct {
	IsHunkHeader bool
	IsMeta       bool
	HunkText     string
	HunkIndex    int

	LeftLineNum  int
	LeftText     string
	LeftKind     diffLineKind

	RightLineNum int
	RightText    string
	RightKind    diffLineKind
}

// parsedDiff is a unified diff broken into rows with line numbers resolved.
type parsedDiff struct {
	Lines           []diffLine
	HunkStarts      []int
	SplitLines      []splitDiffLine
	SplitHunkStarts []int
	Added           int
	Removed         int
	MaxLineNum      int
	MaxLineWidth    int
}

// inlineSpan is a contiguous run of text within a diff line, optionally marked
// as changed relative to its paired opposite line.
type inlineSpan struct {
	Text       string
	Emphasized bool
}

var hunkHeaderPrefix = "@@"

// parseUnifiedDiff turns `git diff` output into numbered rows. Malformed or
// unparseable headers degrade to rows without numbers rather than failing, so a
// diff always renders something.
func parseUnifiedDiff(raw string) parsedDiff {
	var out parsedDiff
	if strings.TrimSpace(raw) == "" {
		return out
	}

	oldLine, newLine := 0, 0
	hunkIndex := -1

	lines := strings.Split(raw, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	for _, text := range lines {
		switch {
		case strings.HasPrefix(text, hunkHeaderPrefix):
			hunkIndex++
			out.HunkStarts = append(out.HunkStarts, len(out.Lines))
			oldLine, newLine = parseHunkStarts(text)
			out.Lines = append(out.Lines, diffLine{
				Kind: diffHunkHeader, Text: text, HunkIndex: hunkIndex,
			})

		case strings.HasPrefix(text, "diff --git"),
			strings.HasPrefix(text, "index "),
			strings.HasPrefix(text, "new file"),
			strings.HasPrefix(text, "deleted file"),
			strings.HasPrefix(text, "similarity index"),
			strings.HasPrefix(text, "rename "),
			strings.HasPrefix(text, "old mode"),
			strings.HasPrefix(text, "new mode"):
			out.Lines = append(out.Lines, diffLine{Kind: diffMeta, Text: text, HunkIndex: hunkIndex})

		case strings.HasPrefix(text, "--- "), strings.HasPrefix(text, "+++ "):
			out.Lines = append(out.Lines, diffLine{Kind: diffFileHeader, Text: text, HunkIndex: hunkIndex})

		case strings.HasPrefix(text, "+"):
			out.Added++
			out.Lines = append(out.Lines, diffLine{
				Kind: diffAdded, Text: text[1:], NewLine: newLine, HunkIndex: hunkIndex,
			})
			if newLine > out.MaxLineNum {
				out.MaxLineNum = newLine
			}
			newLine++

		case strings.HasPrefix(text, "-"):
			out.Removed++
			out.Lines = append(out.Lines, diffLine{
				Kind: diffRemoved, Text: text[1:], OldLine: oldLine, HunkIndex: hunkIndex,
			})
			if oldLine > out.MaxLineNum {
				out.MaxLineNum = oldLine
			}
			oldLine++

		case strings.HasPrefix(text, "\\"),
			strings.HasPrefix(text, "Binary files "),
			strings.HasPrefix(text, "Binary file "),
			strings.HasPrefix(text, "Untracked file "):
			// Metadata / notice lines belong to neither side.
			out.Lines = append(out.Lines, diffLine{Kind: diffMeta, Text: text, HunkIndex: hunkIndex})

		default:
			// Context rows advance both sides. A leading space is the unified
			// diff marker and is not part of the content.
			content := strings.TrimPrefix(text, " ")
			out.Lines = append(out.Lines, diffLine{
				Kind: diffContext, Text: content, OldLine: oldLine, NewLine: newLine, HunkIndex: hunkIndex,
			})
			if oldLine > out.MaxLineNum {
				out.MaxLineNum = oldLine
			}
			if newLine > out.MaxLineNum {
				out.MaxLineNum = newLine
			}
			oldLine++
			newLine++
		}
		if w := len(text); w > out.MaxLineWidth {
			out.MaxLineWidth = w
		}
	}

	out.SplitLines, out.SplitHunkStarts = buildSplitDiff(out.Lines)

	return out
}

func buildSplitDiff(lines []diffLine) ([]splitDiffLine, []int) {
	var splitLines []splitDiffLine
	var splitHunkStarts []int

	var removedBuf []diffLine
	var addedBuf []diffLine

	flushBuffers := func(hunkIdx int) {
		maxLen := max(len(removedBuf), len(addedBuf))
		for k := 0; k < maxLen; k++ {
			row := splitDiffLine{HunkIndex: hunkIdx}
			if k < len(removedBuf) {
				row.LeftLineNum = removedBuf[k].OldLine
				row.LeftText = removedBuf[k].Text
				row.LeftKind = diffRemoved
			}
			if k < len(addedBuf) {
				row.RightLineNum = addedBuf[k].NewLine
				row.RightText = addedBuf[k].Text
				row.RightKind = diffAdded
			}
			splitLines = append(splitLines, row)
		}
		removedBuf = removedBuf[:0]
		addedBuf = addedBuf[:0]
	}

	currentHunkIdx := -1
	for _, dl := range lines {
		switch dl.Kind {
		case diffHunkHeader:
			flushBuffers(currentHunkIdx)
			currentHunkIdx = dl.HunkIndex
			splitHunkStarts = append(splitHunkStarts, len(splitLines))
			splitLines = append(splitLines, splitDiffLine{
				IsHunkHeader: true,
				HunkText:     dl.Text,
				HunkIndex:    dl.HunkIndex,
			})

		case diffFileHeader:
			continue

		case diffMeta:
			if isDiffNoise(dl) {
				continue
			}
			flushBuffers(currentHunkIdx)
			splitLines = append(splitLines, splitDiffLine{
				IsMeta:    true,
				HunkText:  dl.Text,
				HunkIndex: dl.HunkIndex,
			})

		case diffRemoved:
			removedBuf = append(removedBuf, dl)

		case diffAdded:
			addedBuf = append(addedBuf, dl)

		case diffContext:
			flushBuffers(currentHunkIdx)
			splitLines = append(splitLines, splitDiffLine{
				LeftLineNum:  dl.OldLine,
				LeftText:     dl.Text,
				LeftKind:     diffContext,
				RightLineNum: dl.NewLine,
				RightText:    dl.Text,
				RightKind:    diffContext,
				HunkIndex:    dl.HunkIndex,
			})
		}
	}
	flushBuffers(currentHunkIdx)

	return splitLines, splitHunkStarts
}

// parseHunkStarts reads the starting line numbers out of "@@ -a,b +c,d @@".
func parseHunkStarts(header string) (oldStart, newStart int) {
	fields := strings.Fields(header)
	for _, f := range fields {
		switch {
		case strings.HasPrefix(f, "-"):
			oldStart = leadingNumber(f[1:])
		case strings.HasPrefix(f, "+"):
			newStart = leadingNumber(f[1:])
		}
	}
	return oldStart, newStart
}

func leadingNumber(s string) int {
	if comma := strings.IndexByte(s, ','); comma >= 0 {
		s = s[:comma]
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

// hunkAfter returns the index into Lines of the first hunk header strictly
// after the given row, or -1 when there is none.
func (d parsedDiff) hunkAfter(row int) int {
	for _, start := range d.HunkStarts {
		if start > row {
			return start
		}
	}
	return -1
}

// hunkBefore returns the index into Lines of the last hunk header strictly
// before the given row, or -1 when there is none.
func (d parsedDiff) hunkBefore(row int) int {
	found := -1
	for _, start := range d.HunkStarts {
		if start < row {
			found = start
			continue
		}
		break
	}
	return found
}

func (d parsedDiff) splitHunkAfter(row int) int {
	for _, start := range d.SplitHunkStarts {
		if start > row {
			return start
		}
	}
	return -1
}

func (d parsedDiff) splitHunkBefore(row int) int {
	found := -1
	for _, start := range d.SplitHunkStarts {
		if start < row {
			found = start
			continue
		}
		break
	}
	return found
}

// extractHunkPatch extracts a valid unified patch containing the file headers
// and only the hunk at hunkIndex (0-based) so git apply --cached can stage it.
func extractHunkPatch(rawDiff string, hunkIndex int) string {
	if hunkIndex < 0 || strings.TrimSpace(rawDiff) == "" {
		return ""
	}
	lines := strings.Split(rawDiff, "\n")
	var headers []string
	var hunk []string
	curHunk := -1
	inTarget := false

	for _, line := range lines {
		if strings.HasPrefix(line, "@@") {
			curHunk++
			if curHunk == hunkIndex {
				inTarget = true
				hunk = append(hunk, line)
				continue
			}
			if inTarget {
				break
			}
			continue
		}
		if curHunk < 0 {
			headers = append(headers, line)
		} else if inTarget {
			if strings.HasPrefix(line, "diff --git ") {
				break
			}
			hunk = append(hunk, line)
		}
	}

	if len(headers) == 0 || len(hunk) == 0 {
		return ""
	}
	out := strings.Join(headers, "\n") + "\n" + strings.Join(hunk, "\n")
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

// expandDiffTabs strips carriage returns and expands tab characters to fixed
// tab stops so terminal column widths match rendered output exactly.
func expandDiffTabs(s string, tabWidth int) string {
	if tabWidth <= 0 {
		tabWidth = 4
	}
	if !strings.ContainsAny(s, "\t\r") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	col := 0
	for _, r := range s {
		switch r {
		case '\r':
			continue
		case '\t':
			spaces := tabWidth - (col % tabWidth)
			for range spaces {
				b.WriteByte(' ')
			}
			col += spaces
		default:
			b.WriteRune(r)
			col += runeDisplayWidth(r)
		}
	}
	return b.String()
}

// parseHunkHeader splits "@@ -8,7 +8,6 @@ func foo()" into the range badge
// ("@@ -8,7 +8,6 @@") and the optional function/class context ("func foo()").
func parseHunkHeader(header string) (rangePart, contextPart string) {
	if !strings.HasPrefix(header, "@@") {
		return header, ""
	}
	rest := header[2:]
	endIdx := strings.Index(rest, "@@")
	if endIdx < 0 {
		return header, ""
	}
	rangePart = header[:2+endIdx+2]
	contextPart = strings.TrimSpace(rest[endIdx+2:])
	return rangePart, contextPart
}

// gutterWidthFor returns a compact line-number width sized for maxLine.
func gutterWidthFor(maxLine int) int {
	switch {
	case maxLine >= 100000:
		return 6
	case maxLine >= 10000:
		return 5
	case maxLine >= 1000:
		return 4
	default:
		return 3
	}
}

// computeInlineDiff highlights the differing middle segment between a paired
// removed line and added line (common prefix + common suffix). When the two
// lines share no meaningful context (e.g., completely unrelated replacements),
// it returns plain unemphasized spans so the whole line isn't visually noisy.
func computeInlineDiff(oldText, newText string) (oldSpans, newSpans []inlineSpan) {
	if oldText == newText {
		return []inlineSpan{{Text: oldText}}, []inlineSpan{{Text: newText}}
	}
	oldRunes := []rune(oldText)
	newRunes := []rune(newText)

	prefix := 0
	for prefix < len(oldRunes) && prefix < len(newRunes) && oldRunes[prefix] == newRunes[prefix] {
		prefix++
	}

	oldEnd := len(oldRunes)
	newEnd := len(newRunes)
	for oldEnd > prefix && newEnd > prefix && oldRunes[oldEnd-1] == newRunes[newEnd-1] {
		oldEnd--
		newEnd--
	}

	// If there is almost no shared text (e.g. completely different lines), skip
	// intraline emphasis to keep the diff clean like GitHub and delta.
	shared := prefix + (len(oldRunes) - oldEnd)
	maxLen := max(len(oldRunes), len(newRunes))
	if maxLen == 0 || shared == 0 || shared*4 < maxLen {
		return []inlineSpan{{Text: oldText}}, []inlineSpan{{Text: newText}}
	}

	build := func(runes []rune, start, end int) []inlineSpan {
		var spans []inlineSpan
		if start > 0 {
			spans = append(spans, inlineSpan{Text: string(runes[:start]), Emphasized: false})
		}
		if end > start {
			spans = append(spans, inlineSpan{Text: string(runes[start:end]), Emphasized: true})
		}
		if end < len(runes) {
			spans = append(spans, inlineSpan{Text: string(runes[end:]), Emphasized: false})
		}
		if len(spans) == 0 {
			spans = []inlineSpan{{Text: ""}}
		}
		return spans
	}

	return build(oldRunes, prefix, oldEnd), build(newRunes, prefix, newEnd)
}
