package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/joaooliveiratech/monogit/internal/pkg/ui"
)

const (
	configPanelRatioIdx     = 0
	configMergeToolIdx      = 1
	configScanExcludesIdx   = 2
	configThemeIdx          = 3
	configRelativeNumberIdx = 4
	numConfigOptions        = 5
)

// configOption defines a single row in the config panel.
type configOption struct {
	icon  string
	name  string
	value string
	desc  string
}

func (m *Model) configOptions() []configOption {
	return []configOption{
		{
			icon:  "⇄",
			name:  "Left Panel Width Ratio",
			value: fmt.Sprintf("%d%%", int(m.leftPanelRatio*100)),
			desc:  "Use '←'/'→' or '<'/'>' keys to adjust the panel width ratio",
		},
		{
			icon:  "⚙",
			name:  "Merge Tool Command",
			value: m.cfg.MergeTool,
			desc:  "Git merge tool command — press Enter to edit",
		},
		{
			icon:  "⊘",
			name:  "Scan Exclude Folders",
			value: strings.Join(m.cfg.ScanExcludes, ", "),
			desc:  "Comma-separated folder names to skip during scan — press Enter to edit",
		},
		{
			icon:  "◑",
			name:  "Color Theme",
			value: m.cfg.Theme,
			desc:  "Visual color theme — press Enter to cycle through themes",
		},
		{
			icon:  "№",
			name:  "Relative Line Numbers",
			value: onOff(m.cfg.RelativeNumber),
			desc:  "Show each repository's distance from the cursor, so 4j reaches the one marked 4",
		},
	}
}

func (m *Model) renderConfigPanel(width, height int) string {
	contentWidth := width - 6
	if contentWidth < 12 {
		contentWidth = 12
	}

	sep := ui.ConfigSepStyle.Render(strings.Repeat("─", contentWidth))
	header := lipgloss.JoinVertical(lipgloss.Left,
		"",
		"  "+ui.LabelStyle.Render("⚡ Configuration"),
		"  "+sep,
		"",
	)
	note := truncateRunes("↑↓ navigate  •  Enter edit/select  •  Esc close", contentWidth)
	footer := lipgloss.JoinVertical(lipgloss.Left,
		"  "+sep,
		"  "+ui.SubtleStyle.Render(note),
	)

	options := m.configOptions()
	var bodyLines []string
	optionStartLines := make([]int, len(options))
	optionEndLines := make([]int, len(options))

	for i, opt := range options {
		selected := i == m.configCursor
		optionStartLines[i] = len(bodyLines)

		pointer := "   "
		if selected {
			pointer = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render(" ▶ ")
		}

		icon := opt.icon + " "
		var nameStr string
		if selected {
			nameStr = lipgloss.NewStyle().Foreground(ui.ColorFg).Bold(true).Render(icon + truncateRunes(opt.name, contentWidth-6))
		} else {
			nameStr = ui.ConfigItemStyle.Render(icon + truncateRunes(opt.name, contentWidth-6))
		}

		value := opt.value
		var valueStr string
		if value == "" {
			valueStr = ui.SubtleStyle.Render("(not set)")
		} else if selected {
			valueStr = lipgloss.NewStyle().Foreground(ui.ColorCyan).Bold(true).Render(truncateRunes(value, contentWidth-5))
		} else {
			valueStr = ui.ConfigValueStyle.Foreground(ui.ColorHighlight).Render(truncateRunes(value, contentWidth-5))
		}

		bodyLines = append(bodyLines, pointer+nameStr)
		bodyLines = append(bodyLines, "     "+valueStr)
		if selected {
			desc := truncateRunes(opt.desc, contentWidth-5)
			bodyLines = append(bodyLines, "     "+ui.SubtleStyle.Italic(true).Render(desc))
		}
		optionEndLines[i] = len(bodyLines) - 1
		bodyLines = append(bodyLines, "")
	}

	bodyHeight := height - lipgloss.Height(header) - lipgloss.Height(footer)
	if bodyHeight <= 0 || len(bodyLines) <= bodyHeight {
		m.configScroll = 0
		return lipgloss.JoinVertical(lipgloss.Left, header, strings.Join(bodyLines, "\n"), footer)
	}

	cursorIdx := clamp(m.configCursor, 0, len(options)-1)
	if optionEndLines[cursorIdx] >= m.configScroll+bodyHeight {
		m.configScroll = optionEndLines[cursorIdx] - bodyHeight + 1
	}
	if optionStartLines[cursorIdx] < m.configScroll {
		m.configScroll = optionStartLines[cursorIdx]
	}
	m.configScroll = clamp(m.configScroll, 0, max(len(bodyLines)-bodyHeight, 0))

	end := min(m.configScroll+bodyHeight, len(bodyLines))
	visible := bodyLines[m.configScroll:end]
	body := renderScrollbarLines(visible, m.configScroll, bodyHeight, len(bodyLines), width-5, m.activePanel == ConfigPanel)

	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}

func onOff(enabled bool) string {
	if enabled {
		return "on"
	}
	return "off"
}
