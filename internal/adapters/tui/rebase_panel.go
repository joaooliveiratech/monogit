package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

func (m *Model) renderRebasePanel(width, height int) string {
	contentWidth := width - 6
	if contentWidth < 12 {
		contentWidth = 12
	}

	if m.rebaseFetching {
		return ui.SpinnerStyle.Render("   " + m.spinnerView() + " Loading commits for rebase...")
	}

	if len(m.rebaseItems) == 0 {
		return ui.SubtleStyle.Render("   No commits available for interactive rebase.")
	}

	sep := ui.ConfigSepStyle.Render(strings.Repeat("─", contentWidth))
	header := lipgloss.JoinVertical(lipgloss.Left,
		"",
		"  "+ui.LabelStyle.Render(fmt.Sprintf("🔀 Interactive Rebase (%d commits) — Select actions", len(m.rebaseItems))),
		"  "+sep,
		"",
	)
	footer := lipgloss.JoinVertical(lipgloss.Left,
		"",
		"  "+sep,
		ui.SubtleStyle.Render("  Actions: (p)ick  •  (s)quash  •  (f)ixup  •  (r)eword  •  (d)rop"),
		ui.SubtleStyle.Render("  Move: (J)/(K) or (Shift+↓/↑) reorder  •  (Enter) Run Rebase  •  (Esc) Cancel"),
	)

	listHeight := height - lipgloss.Height(header) - lipgloss.Height(footer)
	if listHeight <= 0 {
		listHeight = len(m.rebaseItems)
	}

	m.rebaseScroll = keepCursorVisible(m.rebaseScroll, m.rebaseCursor, listHeight, len(m.rebaseItems))
	hasBar := len(m.rebaseItems) > listHeight
	rowWidth := contentWidth
	if hasBar {
		rowWidth = width - 5
	}
	if rowWidth < 12 {
		rowWidth = 12
	}

	end := min(m.rebaseScroll+listHeight, len(m.rebaseItems))
	lines := make([]string, 0, end-m.rebaseScroll)
	for i := m.rebaseScroll; i < end; i++ {
		item := m.rebaseItems[i]
		selected := i == m.rebaseCursor

		pointer := "   "
		if selected {
			pointer = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render(" ▶ ")
		}

		var badge string
		switch item.Action {
		case "pick":
			badge = lipgloss.NewStyle().Background(ui.ColorSuccess).Foreground(ui.ColorBg).Bold(true).Render(" PICK ")
		case "squash":
			badge = lipgloss.NewStyle().Background(ui.ColorWarning).Foreground(ui.ColorBg).Bold(true).Render(" SQUASH ")
		case "fixup":
			badge = lipgloss.NewStyle().Background(ui.ColorCyan).Foreground(ui.ColorBg).Bold(true).Render(" FIXUP ")
		case "reword":
			badge = lipgloss.NewStyle().Background(ui.ColorHighlight).Foreground(ui.ColorBg).Bold(true).Render(" REWORD ")
		case "drop":
			badge = lipgloss.NewStyle().Background(ui.ColorError).Foreground(ui.ColorBg).Bold(true).Render(" DROP ")
		default:
			badge = lipgloss.NewStyle().Background(ui.ColorSubtle).Foreground(ui.ColorBg).Render(" " + strings.ToUpper(item.Action) + " ")
		}

		hashStr := ui.BranchStyle.Render(item.Hash)
		if selected {
			hashStr = ui.BranchStyle.Bold(true).Render(item.Hash)
		}

		msgLen := rowWidth - lipgloss.Width(pointer) - lipgloss.Width(badge) - lipgloss.Width(hashStr) - 6
		if msgLen < 5 {
			msgLen = 5
		}
		msgStr := truncateRunes(item.Message, msgLen)
		if selected {
			msgStr = lipgloss.NewStyle().Foreground(ui.ColorFg).Bold(true).Render(msgStr)
		} else {
			msgStr = ui.ValueStyle.Render(msgStr)
		}

		line := fmt.Sprintf("%s%s  %s  %s", pointer, badge, hashStr, msgStr)
		lines = append(lines, line)
	}

	var listBody string
	if hasBar {
		listBody = renderScrollbarLines(lines, m.rebaseScroll, listHeight, len(m.rebaseItems), rowWidth, m.activePanel == RebasePanel)
	} else {
		listBody = strings.Join(lines, "\n")
	}

	return lipgloss.JoinVertical(lipgloss.Left, header, listBody, footer)
}
