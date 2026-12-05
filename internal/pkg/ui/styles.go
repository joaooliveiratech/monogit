package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

var (
	ColorBg        color.Color
	ColorFg        color.Color
	ColorHighlight color.Color
	ColorSelected  color.Color
	ColorAccent    color.Color
	ColorSuccess   color.Color
	ColorError     color.Color
	ColorWarning   color.Color
	ColorSubtle    color.Color
	ColorBorder    color.Color
	ColorCyan      color.Color
	ColorOrange    color.Color
	ColorIndigo    color.Color
	ColorAmber     color.Color
	ColorMono      color.Color
	ColorGit       color.Color
)

const (
	IconAhead  = "↑"
	IconBehind = "↓"
	IconDirty  = "✎"
	IconClean  = "✓"
)

var (
	LeftPanelStyle    lipgloss.Style
	ActivePanelStyle  lipgloss.Style
	RightPanelStyle   lipgloss.Style
	HeaderStyle       lipgloss.Style
	BrandMonoStyle    lipgloss.Style
	BrandGitStyle     lipgloss.Style
	BrandTitleStyle   lipgloss.Style
	FooterStyle       lipgloss.Style
	FooterKeyStyle    lipgloss.Style
	FooterActionStyle lipgloss.Style
	PanelTitleStyle   lipgloss.Style
	LabelStyle        lipgloss.Style
)

var (
	SelectedItemStyle  lipgloss.Style
	CursorMarkerStyle  lipgloss.Style
	GutterStyle        lipgloss.Style
	GutterCurrentStyle lipgloss.Style
)

var (
	BranchStyle  lipgloss.Style
	AheadStyle   lipgloss.Style
	BehindStyle  lipgloss.Style
	DirtyStyle   lipgloss.Style
	CleanStyle   lipgloss.Style
	ErrorStyle   lipgloss.Style
	SuccessStyle lipgloss.Style
	WarningStyle lipgloss.Style
	SubtleStyle    lipgloss.Style
	SpinnerStyle   lipgloss.Style
	ValueStyle     lipgloss.Style
	ValueBoldStyle lipgloss.Style
	InputStyle     lipgloss.Style
)

var (
	GraphColors         []color.Color
	GraphCharStyles     []lipgloss.Style
	GraphCharBoldStyles []lipgloss.Style
)

var (
	BadgeWarningStyle           lipgloss.Style
	BadgeAmberStyle             lipgloss.Style
	BadgeOrangeStyle            lipgloss.Style
	BadgeCyanStyle              lipgloss.Style
	ScrollbarThumbActiveStyle   lipgloss.Style
	ScrollbarThumbInactiveStyle lipgloss.Style
	ScrollbarTrackStyle         lipgloss.Style
)

var (
	DiffAddStyle         lipgloss.Style
	DiffDelStyle         lipgloss.Style
	DiffHunkStyle        lipgloss.Style
	DiffHunkRangeStyle   lipgloss.Style
	DiffHunkContextStyle lipgloss.Style
	DiffAddBgStyle       lipgloss.Style
	DiffDelBgStyle       lipgloss.Style
	DiffAddEmphasisStyle lipgloss.Style
	DiffDelEmphasisStyle lipgloss.Style
	DiffEmptyBgStyle     lipgloss.Style
	DiffBarAddStyle      lipgloss.Style
	DiffBarDelStyle      lipgloss.Style
	DiffGutterStyle      lipgloss.Style
	DiffGutterAddStyle   lipgloss.Style
	DiffGutterDelStyle   lipgloss.Style
	DiffWrapIndicator    lipgloss.Style
)

// Modal styles
var (
	ModalTitleStyle  lipgloss.Style
	ModalFooterStyle lipgloss.Style
)

// Config panel styles
var (
	ConfigItemStyle  lipgloss.Style
	ConfigValueStyle lipgloss.Style
	ConfigSepStyle   lipgloss.Style
)

func DiffTabStyle(active bool) lipgloss.Style {
	style := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		Padding(0, 1)
	if active {
		return style.Foreground(ColorHighlight).BorderForeground(ColorHighlight)
	}
	return style.Foreground(ColorSubtle).BorderForeground(ColorBorder)
}

func init() {
	ApplyTheme("Tokyo Night")
}

type Theme struct {
	Name      string
	Bg        string
	Fg        string
	Highlight string
	Selected  string
	Accent    string
	Success   string
	Error     string
	Warning   string
	Subtle    string
	Border    string
	Cyan      string
	Orange    string
	Indigo    string
	Amber     string
	Mono      string
	Git       string
}

var Themes = []Theme{
	{
		Name:      "Tokyo Night",
		Bg:        "#1a1b26",
		Fg:        "#a9b1d6",
		Highlight: "#7aa2f7",
		Selected:  "#364a82",
		Accent:    "#bb9af7",
		Success:   "#9ece6a",
		Error:     "#f7768e",
		Warning:   "#e0af68",
		Subtle:    "#565f89",
		Border:    "#414868",
		Cyan:      "#7dcfff",
		Orange:    "#ff9e64",
		Indigo:    "#6366f1",
		Amber:     "#fbbf24",
		Mono:      "#d7d7d7",
		Git:       "#b8ff3d",
	},
	{
		Name:      "Dracula",
		Bg:        "#282a36",
		Fg:        "#f8f8f2",
		Highlight: "#bd93f9",
		Selected:  "#44475a",
		Accent:    "#ff79c6",
		Success:   "#50fa7b",
		Error:     "#ff5555",
		Warning:   "#f1fa8c",
		Subtle:    "#6272a4",
		Border:    "#44475a",
		Cyan:      "#8be9fd",
		Orange:    "#ffb86c",
		Indigo:    "#6272a4",
		Amber:     "#f1fa8c",
		Mono:      "#f8f8f2",
		Git:       "#50fa7b",
	},
	{
		Name:      "Nord",
		Bg:        "#2e3440",
		Fg:        "#d8dee9",
		Highlight: "#88c0d0",
		Selected:  "#434c5e",
		Accent:    "#b48ead",
		Success:   "#a3be8c",
		Error:     "#bf616a",
		Warning:   "#ebcb8b",
		Subtle:    "#7b88a1",
		Border:    "#434c5e",
		Cyan:      "#8fbcbb",
		Orange:    "#d08770",
		Indigo:    "#5e81ac",
		Amber:     "#ebcb8b",
		Mono:      "#e5e9f0",
		Git:       "#8fbcbb",
	},
	{
		Name:      "Gruvbox",
		Bg:        "#282828",
		Fg:        "#ebdbb2",
		Highlight: "#fe8019",
		Selected:  "#504945",
		Accent:    "#b8bb26",
		Success:   "#b8bb26",
		Error:     "#fb4934",
		Warning:   "#fabd2f",
		Subtle:    "#928374",
		Border:    "#504945",
		Cyan:      "#8ec07c",
		Orange:    "#fe8019",
		Indigo:    "#83a598",
		Amber:     "#fabd2f",
		Mono:      "#ebdbb2",
		Git:       "#b8bb26",
	},
	{
		Name:      "Monokai",
		Bg:        "#272822",
		Fg:        "#f8f8f2",
		Highlight: "#a6e22e",
		Selected:  "#49483e",
		Accent:    "#f92672",
		Success:   "#a6e22e",
		Error:     "#f92672",
		Warning:   "#e6db74",
		Subtle:    "#75715e",
		Border:    "#49483e",
		Cyan:      "#66d9ef",
		Orange:    "#fd971f",
		Indigo:    "#ae81ff",
		Amber:     "#e6db74",
		Mono:      "#f8f8f2",
		Git:       "#a6e22e",
	},
	{
		Name:      "One Dark",
		Bg:        "#282c34",
		Fg:        "#abb2bf",
		Highlight: "#61afef",
		Selected:  "#3e4452",
		Accent:    "#c678dd",
		Success:   "#98c379",
		Error:     "#e06c75",
		Warning:   "#d19a66",
		Subtle:    "#5c6370",
		Border:    "#3e4452",
		Cyan:      "#56b6c2",
		Orange:    "#d19a66",
		Indigo:    "#61afef",
		Amber:     "#e2c08d",
		Mono:      "#abb2bf",
		Git:       "#98c379",
	},
}

func ApplyTheme(name string) {
	var selected Theme
	found := false
	for _, t := range Themes {
		if strings.EqualFold(t.Name, name) {
			selected = t
			found = true
			break
		}
	}
	if !found {
		selected = Themes[0]
	}

	ColorBg = lipgloss.Color(selected.Bg)
	ColorFg = lipgloss.Color(selected.Fg)
	ColorHighlight = lipgloss.Color(selected.Highlight)
	ColorSelected = lipgloss.Color(selected.Selected)
	ColorAccent = lipgloss.Color(selected.Accent)
	ColorSuccess = lipgloss.Color(selected.Success)
	ColorError = lipgloss.Color(selected.Error)
	ColorWarning = lipgloss.Color(selected.Warning)
	ColorSubtle = lipgloss.Color(selected.Subtle)
	ColorBorder = lipgloss.Color(selected.Border)
	ColorCyan = lipgloss.Color(selected.Cyan)
	ColorOrange = lipgloss.Color(selected.Orange)
	ColorIndigo = lipgloss.Color(selected.Indigo)
	ColorAmber = lipgloss.Color(selected.Amber)
	ColorMono = lipgloss.Color(selected.Mono)
	ColorGit = lipgloss.Color(selected.Git)

	GraphColors = []color.Color{
		ColorHighlight,
		ColorAccent,
		ColorCyan,
		ColorSuccess,
		ColorWarning,
		ColorError,
		ColorIndigo,
		ColorMono,
	}

	GraphCharStyles = make([]lipgloss.Style, len(GraphColors))
	GraphCharBoldStyles = make([]lipgloss.Style, len(GraphColors))
	for i, c := range GraphColors {
		GraphCharStyles[i] = lipgloss.NewStyle().Foreground(c)
		GraphCharBoldStyles[i] = lipgloss.NewStyle().Foreground(c).Bold(true)
	}

	BadgeWarningStyle = lipgloss.NewStyle().Foreground(ColorWarning).Bold(true)
	BadgeAmberStyle = lipgloss.NewStyle().Foreground(ColorAmber).Bold(true)
	BadgeOrangeStyle = lipgloss.NewStyle().Foreground(ColorOrange).Bold(true)
	BadgeCyanStyle = lipgloss.NewStyle().Foreground(ColorCyan).Bold(true)

	ScrollbarThumbActiveStyle = lipgloss.NewStyle().Foreground(ColorCyan).Bold(true)
	ScrollbarThumbInactiveStyle = lipgloss.NewStyle().Foreground(ColorSubtle)
	ScrollbarTrackStyle = lipgloss.NewStyle().Foreground(ColorBorder)

	LeftPanelStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 0)

	ActivePanelStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 0)

	RightPanelStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Padding(0, 0)

	HeaderStyle = lipgloss.NewStyle().
		Background(ColorHighlight).
		Foreground(ColorBg).
		Bold(true).
		Padding(0, 1)

	BrandMonoStyle = lipgloss.NewStyle().
		Foreground(ColorMono).
		Bold(true)

	BrandGitStyle = lipgloss.NewStyle().
		Foreground(ColorGit).
		Bold(true)

	BrandTitleStyle = lipgloss.NewStyle().
		Foreground(ColorFg).
		Bold(true)

	FooterStyle = lipgloss.NewStyle().
		Foreground(ColorSubtle).
		Padding(0, 1)

	FooterKeyStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true)

	FooterActionStyle = lipgloss.NewStyle().
		Foreground(ColorFg)

	PanelTitleStyle = lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true).
		Padding(0, 1)

	LabelStyle = lipgloss.NewStyle().
		Foreground(ColorSubtle)

	SelectedItemStyle = lipgloss.NewStyle().
		Foreground(ColorFg).
		Bold(true)

	CursorMarkerStyle = lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true)

	GutterStyle = lipgloss.NewStyle().
		Foreground(ColorSubtle)

	GutterCurrentStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true)

	BranchStyle = lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true)

	AheadStyle = lipgloss.NewStyle().
		Foreground(ColorCyan).
		Bold(true)

	BehindStyle = lipgloss.NewStyle().
		Foreground(ColorWarning).
		Bold(true)

	DirtyStyle = lipgloss.NewStyle().
		Foreground(ColorOrange).
		Bold(true)

	CleanStyle = lipgloss.NewStyle().
		Foreground(ColorSuccess)

	ErrorStyle = lipgloss.NewStyle().
		Foreground(ColorError).
		Bold(true)

	SuccessStyle = lipgloss.NewStyle().
		Foreground(ColorSuccess).
		Bold(true)

	WarningStyle = lipgloss.NewStyle().
		Foreground(ColorWarning).
		Bold(true)

	SubtleStyle = lipgloss.NewStyle().
		Foreground(ColorSubtle)

	SpinnerStyle = lipgloss.NewStyle().
		Foreground(ColorCyan)

	ValueStyle = lipgloss.NewStyle().
		Foreground(ColorFg)

	ValueBoldStyle = lipgloss.NewStyle().
		Foreground(ColorFg).
		Bold(true)

	InputStyle = lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(ColorHighlight).
		Padding(0, 1)

	diffHunkBg := lipgloss.Color(blendHex(selected.Bg, selected.Border, 0.45))
	diffEmptyBg := lipgloss.Color(blendHex(selected.Bg, "#000000", 0.12))
	diffGutterAddBg := lipgloss.Color(blendHex(selected.Bg, selected.Success, 0.14))
	diffGutterDelBg := lipgloss.Color(blendHex(selected.Bg, selected.Error, 0.14))
	diffAddBg := lipgloss.Color(blendHex(selected.Bg, selected.Success, 0.18))
	diffDelBg := lipgloss.Color(blendHex(selected.Bg, selected.Error, 0.18))
	diffAddEmphBg := lipgloss.Color(blendHex(selected.Bg, selected.Success, 0.34))
	diffDelEmphBg := lipgloss.Color(blendHex(selected.Bg, selected.Error, 0.34))

	DiffAddStyle = lipgloss.NewStyle().Foreground(ColorSuccess)
	DiffDelStyle = lipgloss.NewStyle().Foreground(ColorError)
	DiffHunkStyle = lipgloss.NewStyle().Foreground(ColorHighlight).Bold(true)
	DiffHunkRangeStyle = lipgloss.NewStyle().Foreground(ColorCyan).Background(diffHunkBg).Bold(true)
	DiffHunkContextStyle = lipgloss.NewStyle().Foreground(ColorSubtle).Background(diffHunkBg)
	DiffGutterStyle = lipgloss.NewStyle().Foreground(ColorSubtle)
	DiffGutterAddStyle = lipgloss.NewStyle().Foreground(ColorSuccess).Background(diffGutterAddBg)
	DiffGutterDelStyle = lipgloss.NewStyle().Foreground(ColorError).Background(diffGutterDelBg)
	DiffBarAddStyle = lipgloss.NewStyle().Foreground(ColorSuccess).Bold(true)
	DiffBarDelStyle = lipgloss.NewStyle().Foreground(ColorError).Bold(true)
	DiffAddBgStyle = lipgloss.NewStyle().Foreground(ColorFg).Background(diffAddBg)
	DiffDelBgStyle = lipgloss.NewStyle().Foreground(ColorFg).Background(diffDelBg)
	DiffAddEmphasisStyle = lipgloss.NewStyle().Foreground(ColorFg).Background(diffAddEmphBg).Bold(true)
	DiffDelEmphasisStyle = lipgloss.NewStyle().Foreground(ColorFg).Background(diffDelEmphBg).Bold(true)
	DiffEmptyBgStyle = lipgloss.NewStyle().Foreground(ColorBorder).Background(diffEmptyBg)
	DiffWrapIndicator = lipgloss.NewStyle().Foreground(ColorSubtle)

	// Modal styles
	ModalTitleStyle = lipgloss.NewStyle().
		Foreground(ColorHighlight).
		Bold(true).
		Padding(0, 1)

	ModalFooterStyle = lipgloss.NewStyle().
		Foreground(ColorSubtle).
		Padding(0, 1)

	// Config panel styles
	ConfigItemStyle = lipgloss.NewStyle().
		Foreground(ColorAccent).
		Bold(true).
		PaddingLeft(1)

	ConfigValueStyle = lipgloss.NewStyle().
		Foreground(ColorFg).
		PaddingLeft(1)

	ConfigSepStyle = lipgloss.NewStyle().
		Foreground(ColorBorder)
}

func parseHexRGB(hex string) (int, int, int, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int((v >> 16) & 0xff), int((v >> 8) & 0xff), int(v & 0xff), true
}

func blendHex(baseHex, tintHex string, alpha float64) string {
	br, bg, bb, ok1 := parseHexRGB(baseHex)
	tr, tg, tb, ok2 := parseHexRGB(tintHex)
	if !ok1 || !ok2 {
		return baseHex
	}
	mix := func(a, b int) int {
		v := int(float64(a)*(1.0-alpha) + float64(b)*alpha + 0.5)
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return v
	}
	return fmt.Sprintf("#%02x%02x%02x", mix(br, tr), mix(bg, tg), mix(bb, tb))
}
