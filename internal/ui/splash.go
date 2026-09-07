package ui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type splashModel struct {
	session  *Session
	width    int
	height   int
	next     Screen
	finished bool
}

func newSplashModel(s *Session, next Screen) splashModel {
	return splashModel{session: s, next: next}
}

func (m *splashModel) SetSize(w, h int) {
	m.width, m.height = w, h
}

func (m splashModel) Init() tea.Cmd {
	return nil
}

func (m splashModel) continueNext() (splashModel, tea.Cmd) {
	if m.finished {
		return m, nil
	}
	m.finished = true
	next := m.next
	return m, func() tea.Msg { return navigateMsg{screen: next} }
}

func (m splashModel) Update(msg tea.Msg) (splashModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		default:
			return m.continueNext()
		}
	case tea.MouseMsg:
		if msg.Action == tea.MouseActionRelease && msg.Button == tea.MouseButtonLeft {
			return m.continueNext()
		}
	}
	return m, nil
}

func (m splashModel) View() string {
	w, h := m.width, m.height
	if w < 1 {
		w = 80
	}
	if h < 1 {
		h = 24
	}

	figure := styles.FigureLogo(h)
	word := styles.Wordmark(w)
	tag := styles.Subtitle.Render("pgp messaging  ·  local decrypt  ·  device login")
	prompt := zone.Mark("splash-continue", styles.Amber.Render("press any key to continue"))

	stack := lipgloss.JoinVertical(lipgloss.Center,
		figure,
		"",
		word,
		tag,
		"",
		prompt,
	)
	return styles.CenterBlock(w, h, stack)
}
