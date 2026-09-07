package styles

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Ink theme: deep charcoal canvas, seafoam accent, warm amber highlights.
// Tuned for dense terminals — high contrast without neon glow.

var (
	ColorBg       = lipgloss.Color("#0e1210")
	ColorPanel    = lipgloss.Color("#151b18")
	ColorBorder   = lipgloss.Color("#2a3530")
	ColorMuted    = lipgloss.Color("#6b7c74")
	ColorText     = lipgloss.Color("#d7e3dc")
	ColorBright   = lipgloss.Color("#f2f7f4")
	ColorAccent   = lipgloss.Color("#3ecf9a")
	ColorAccent2  = lipgloss.Color("#e8b86d")
	ColorDanger   = lipgloss.Color("#e36d6d")
	ColorUnread   = lipgloss.Color("#6ec8ff")
	ColorSelected = lipgloss.Color("#1c2a24")
)

var (
	AppTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent).
			Padding(0, 1)

	Subtitle = lipgloss.NewStyle().
			Foreground(ColorMuted)

	Header = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorBright).
			Padding(0, 1)

	StatusBar = lipgloss.NewStyle().
			Foreground(ColorText).
			Background(ColorPanel).
			Padding(0, 1)

	StatusKey = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent2).
			Background(ColorPanel)

	StatusVal = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Background(ColorPanel)

	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Background(ColorPanel).
		Padding(1, 2)

	HeroPanel = lipgloss.NewStyle().
			Border(lipgloss.DoubleBorder()).
			BorderForeground(ColorAccent).
			Background(ColorPanel).
			Padding(1, 3)

	SelectedRow = lipgloss.NewStyle().
			Foreground(ColorBright).
			Background(ColorSelected).
			Bold(true).
			Padding(0, 1)

	NormalRow = lipgloss.NewStyle().
			Foreground(ColorText).
			Padding(0, 1)

	Muted = lipgloss.NewStyle().Foreground(ColorMuted)
	Accent = lipgloss.NewStyle().Foreground(ColorAccent).Bold(true)
	Amber  = lipgloss.NewStyle().Foreground(ColorAccent2).Bold(true)
	Danger = lipgloss.NewStyle().Foreground(ColorDanger).Bold(true)
	Unread = lipgloss.NewStyle().Foreground(ColorUnread).Bold(true)
	Bright = lipgloss.NewStyle().Foreground(ColorBright).Bold(true)

	CodeBadge = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorBg).
			Background(ColorAccent).
			Padding(0, 2).
			Margin(1, 0)

	HelpBar = lipgloss.NewStyle().
		Foreground(ColorMuted).
		Padding(0, 1)

	HelpKey = lipgloss.NewStyle().
			Foreground(ColorAccent2).
			Bold(true)

	HelpDesc = lipgloss.NewStyle().
			Foreground(ColorMuted)

	ErrorBanner = lipgloss.NewStyle().
			Foreground(ColorDanger).
			Border(lipgloss.NormalBorder()).
			BorderForeground(ColorDanger).
			Padding(0, 1)

	SuccessBanner = lipgloss.NewStyle().
			Foreground(ColorAccent).
			Border(lipgloss.NormalBorder()).
			BorderForeground(ColorAccent).
			Padding(0, 1)

	Input = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorAccent).
		Padding(0, 1)

	DimBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)
)

func Logo(width int) string {
	tag := Subtitle.Render("  PGP messaging · local decrypt · device login")
	if width < 50 {
		return Accent.Bold(true).Render("LATEX") + Subtitle.Render("  pgp tui")
	}
	return lipgloss.JoinVertical(lipgloss.Left, Wordmark(width), "", tag)
}

func HelpPair(key, desc string) string {
	return HelpKey.Render(key) + HelpDesc.Render(" "+desc+"  ")
}

func Truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}

func PadRight(s string, width int) string {
	runes := []rune(s)
	if width <= 0 {
		return ""
	}
	if len(runes) >= width {
		return string(runes[:width])
	}
	return s + strings.Repeat(" ", width-len(runes))
}

// PanelOuterWidth is the panel block width for a full-bleed list in a terminal of width w.
func PanelOuterWidth(termWidth int) int {
	if termWidth < 12 {
		return termWidth
	}
	return termWidth - 2
}

// PanelContentWidth is the usable width inside Panel (border + padding deducted).
func PanelContentWidth(termWidth int) int {
	outer := PanelOuterWidth(termWidth)
	inner := outer - Panel.GetHorizontalFrameSize()
	if inner < 8 {
		return 8
	}
	return inner
}

// ListRowContentWidth is space for row text inside NormalRow/SelectedRow padding.
func ListRowContentWidth(termWidth int) int {
	inner := PanelContentWidth(termWidth) - NormalRow.GetHorizontalFrameSize()
	if inner < 4 {
		return 4
	}
	return inner
}
