package styles

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// FigureLogoLines is a hardcoded braille splash figure —
// hooded latex silhouette, hand on hip, one leg tucked.
var FigureLogoLines = []string{
	`       ⢠⣾⣿⣿⣷⡀`,
	`       ⢸⣿⣟⣿⣿⡇`,
	`       ⠸⣿⣿⣿⣿`,
	`      ⣠⣤⣬⣿⣿⡿⢦⣤⡀`,
	`     ⢀⣿⣶⢏⢁⣠⣤⣶⣾⣿⣆`,
	`     ⣟⣩⣤⣼⣿⣿⣿⣿⠻⣿⣿⣧⡀`,
	`     ⣸⣿⠿⠛⢿⣿⡿⠃ ⠈⣿⣟⣷`,
	`    ⢠⣿⣟⣈⣸⣿⣿⡇ ⣠⣾⣿⠟⠃`,
	`    ⣾⣿⣿⠿⢿⣿⣿⣿⣿⡿⠟⠁`,
	`   ⢰⣿⡏⣿⣶⣾⣿⠉⣸⣿⡄`,
	`  ⣠⣿⣿⡿⠛⣿⣿⠿⠼⠿⣿⡇`,
	` ⢠⣿⣿⣿⣤⣼⣿⣿ ⣀⣤⡿⠁`,
	`⣠⡾⣿⣿⣛⣻⠿⢻⡇⣾⢿⣿⠁`,
	`⣿⣶⣠⣼⣿⣷⣤⣾⣘⣠⣼⠇`,
	`⠈⠛⠻⠿⣿⣭⣽⣿⣹⣿⣯⣤⣄`,
	`      ⠉⣿⣽⣽⣿⣿⣿⡄`,
	`       ⣿⣼⣿⡇⠙⠻⣿⡄`,
	`       ⣿⢽⣿   ⠙⠁`,
	`      ⢰⣿⣿⠃`,
	`     ⢀⣾⣿⡇`,
	`     ⣼⣿⣿⠗`,
	`   ⢠⣾⣿⡿⠁`,
}

// Compact figure for short terminals.
var FigureLogoLinesCompact = []string{
	`    ⢠⣾⣿⣷`,
	`    ⢸⣿⣿⡇`,
	`   ⣠⣿⣿⣿⣤⡀`,
	`  ⣿⣿⣿⣿⠻⣿⣧`,
	`  ⣿⡿⠋ ⣿⣟⠁`,
	` ⣾⣿⣧⣠⣾⠟`,
	`⢰⣿⣿⣿⠉⣿⡄`,
	`⣿⣿⣿ ⣤⡿`,
	`⢿⣿⣷⣤⣼⠇`,
	` ⠉⣿⣽⣿⡄`,
	`  ⣿⢽⠙⠁`,
	` ⢰⣿⠃`,
	` ⣾⣿⠗`,
}

func FigureLogo(height int) string {
	lines := FigureLogoLines
	if height > 0 && height < 28 {
		lines = FigureLogoLinesCompact
	}
	styled := make([]string, len(lines))
	fg := lipgloss.NewStyle().Foreground(ColorBright)
	accentEdge := lipgloss.NewStyle().Foreground(ColorAccent)
	for i, l := range lines {
		// Soft fade: top accent, body bright, legs muted
		switch {
		case i < 3:
			styled[i] = accentEdge.Render(l)
		case i > len(lines)-5:
			styled[i] = Muted.Render(l)
		default:
			styled[i] = fg.Render(l)
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, styled...)
}

// PanelBlock renders a bordered panel whose every content line fills the
// inner width with the panel background — avoids lipgloss gaps/indent bugs
// when nested styled strings contain newlines.
func PanelBlock(width int, lines ...string) string {
	if width < 10 {
		width = 10
	}
	inner := width - 4 // rounded border (2) + horizontal padding (2)
	if inner < 4 {
		inner = 4
	}
	filled := make([]string, 0, len(lines))
	for _, line := range lines {
		// Place pre-colored segments onto a background-filled row so the
		// panel colour runs the full width (no “missing” grey gaps).
		h := lipgloss.Height(line)
		if h < 1 {
			h = 1
		}
		filled = append(filled, lipgloss.Place(
			inner, h,
			lipgloss.Left, lipgloss.Top,
			line,
			lipgloss.WithWhitespaceBackground(ColorPanel),
		))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, filled...)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(ColorBorder).
		Background(ColorPanel).
		Padding(1, 2).
		Render(body)
}

func Wordmark(width int) string {
	if width < 44 {
		return Accent.Render("LATEX")
	}
	lines := []string{
		" ██╗      █████╗ ████████╗███████╗██╗  ██╗",
		" ██║     ██╔══██╗╚══██╔══╝██╔════╝╚██╗██╔╝",
		" ██║     ███████║   ██║   █████╗   ╚███╔╝ ",
		" ██║     ██╔══██║   ██║   ██╔══╝   ██╔██╗ ",
		" ███████╗██║  ██║   ██║   ███████╗██╔╝ ██╗",
		" ╚══════╝╚═╝  ╚═╝   ╚═╝   ╚══════╝╚═╝  ╚═╝",
	}
	styled := make([]string, len(lines))
	for i, l := range lines {
		styled[i] = Accent.Render(l)
	}
	return lipgloss.JoinVertical(lipgloss.Left, styled...)
}

func CenterBlock(width, height int, content string) string {
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

func WrapPlain(s string, width int) []string {
	if width < 8 {
		width = 8
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	var cur strings.Builder
	for _, w := range words {
		if cur.Len() == 0 {
			cur.WriteString(w)
			continue
		}
		if cur.Len()+1+len(w) > width {
			lines = append(lines, cur.String())
			cur.Reset()
			cur.WriteString(w)
			continue
		}
		cur.WriteByte(' ')
		cur.WriteString(w)
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}
