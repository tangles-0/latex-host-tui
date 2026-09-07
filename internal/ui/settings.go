package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/latex-gg/latex-host-tui/internal/config"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui/styles"
	zone "github.com/lrstanley/bubblezone"
)

type settingsView int

const (
	settingsHome settingsView = iota
	settingsPickKey
	settingsPathModal
)

type fileKeyEntry struct {
	path        string
	fingerprint string
	userIDs     []string
	valid       bool
	err         string
}

func (e fileKeyEntry) DisplayName() string {
	if len(e.userIDs) > 0 {
		return e.userIDs[0]
	}
	return e.path
}

type pickKind int

const (
	pickGPG pickKind = iota
	pickFile
	pickSpecify
	pickGenerate
)

type pickItem struct {
	kind    pickKind
	gpgIdx  int
	fileIdx int
}

type settingsModel struct {
	session    *Session
	width      int
	height     int
	err        string
	status     string
	view       settingsView
	gpgKeys    []crypto.SecretKeyInfo
	fileKeys   []fileKeyEntry
	gpgOK      bool
	gpgErr     string
	cursor     Cursor
	pathInput  textinput.Model
	generating bool
	loaded     bool
}

func newSettingsModel(s *Session) settingsModel {
	ti := textinput.New()
	ti.Placeholder = "/path/to/secret-key.asc"
	ti.CharLimit = 512
	ti.Width = 56
	ti.PromptStyle = styles.Accent
	ti.TextStyle = styles.Bright
	ti.PlaceholderStyle = styles.Muted

	m := settingsModel{session: s, pathInput: ti}
	if !s.Keys.HasKeyConfigured() {
		if s.Keys.HadSelectedKey() {
			m.status = "Selected key is no longer available — choose another."
		} else {
			m.status = "Select a private key to decrypt messages."
		}
	}
	return m
}

func (m *settingsModel) SetSize(w, h int) {
	m.width, m.height = w, h
	m.pathInput.Width = max(24, w-16)
}

func (m settingsModel) Init() tea.Cmd {
	return loadSettingsKeysCmd(m.session)
}

func loadSettingsKeysCmd(s *Session) tea.Cmd {
	return func() tea.Msg {
		msg := settingsKeysMsg{}
		msg.gpgOK = crypto.GPGAvailable()
		if msg.gpgOK {
			keys, err := crypto.ListGPGSecretKeys()
			if err != nil {
				msg.gpgErr = err.Error()
			} else {
				msg.gpgKeys = keys
			}
		}
		paths := append([]string{}, s.Cfg.SecretKeyFiles...)
		if s.Cfg.SecretKeyFile != "" {
			paths = config.AddSecretKeyFile(paths, s.Cfg.SecretKeyFile)
		}
		for _, p := range paths {
			e := fileKeyEntry{path: p}
			info, err := crypto.InspectSecretKeyFile(p)
			if err != nil {
				e.valid = false
				e.err = err.Error()
				e.path = info.Path
				if e.path == "" {
					e.path = p
				}
			} else {
				e.valid = true
				e.path = info.Path
				e.fingerprint = info.Fingerprint
				e.userIDs = info.UserIDs
			}
			msg.files = append(msg.files, e)
		}
		return msg
	}
}

type settingsKeysMsg struct {
	gpgOK   bool
	gpgKeys []crypto.SecretKeyInfo
	gpgErr  string
	files   []fileKeyEntry
}

func (m settingsModel) Update(msg tea.Msg) (settingsModel, tea.Cmd) {
	switch msg := msg.(type) {
	case settingsKeysMsg:
		m.gpgOK = msg.gpgOK
		m.gpgKeys = msg.gpgKeys
		m.gpgErr = msg.gpgErr
		m.fileKeys = msg.files
		m.loaded = true
		if m.view == settingsPickKey {
			m.ensurePickCursor()
		}
		return m, nil
	case errMsg:
		m.generating = false
		m.err = crypto.FriendlyUnlockError(msg.err)
		return m, nil
	case statusMsg:
		m.status = string(msg)
		return m, nil
	case tea.KeyMsg:
		if m.generating {
			return m, nil
		}
		if m.view == settingsPathModal {
			return m.updatePathModal(msg)
		}
		if m.view == settingsPickKey {
			return m.updatePickKey(msg)
		}
		return m.updateHome(msg)
	case tea.MouseMsg:
		if m.generating {
			return m, nil
		}
		if msg.Action != tea.MouseActionRelease || msg.Button != tea.MouseButtonLeft {
			return m, nil
		}
		if m.view == settingsPathModal {
			return m, nil
		}
		if m.view == settingsPickKey {
			return m.clickPick(msg)
		}
		return m.clickHome(msg)
	}
	return m, nil
}

func (m settingsModel) updateHome(msg tea.KeyMsg) (settingsModel, tea.Cmd) {
	switch msg.String() {
	case "k", "K":
		return m.openPick()
	case "l", "L":
		return m.logout()
	case "esc", "b":
		return m.leave()
	case "ctrl+c", "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m settingsModel) updatePickKey(msg tea.KeyMsg) (settingsModel, tea.Cmd) {
	items := m.pickItems()
	switch msg.String() {
	case "esc", "b":
		m.view = settingsHome
		m.err = ""
		return m, nil
	case "ctrl+c", "q":
		return m, tea.Quit
	case "enter":
		return m.activatePick()
	case "j", "down":
		m.cursor.Move(1, len(items), max(4, m.height-12))
		return m, nil
	case "k", "up":
		m.cursor.Move(-1, len(items), max(4, m.height-12))
		return m, nil
	}
	return m, nil
}

func (m settingsModel) updatePathModal(msg tea.KeyMsg) (settingsModel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.view = settingsPickKey
		m.pathInput.Blur()
		m.err = ""
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "enter":
		return m.confirmPath()
	}
	var cmd tea.Cmd
	m.pathInput, cmd = m.pathInput.Update(msg)
	return m, cmd
}

func (m settingsModel) openPick() (settingsModel, tea.Cmd) {
	m.view = settingsPickKey
	m.err = ""
	m.ensurePickCursor()
	return m, loadSettingsKeysCmd(m.session)
}

func (m *settingsModel) ensurePickCursor() {
	items := m.pickItems()
	if len(items) == 0 {
		m.cursor.Index = 0
		return
	}
	if m.cursor.Index >= len(items) {
		m.cursor.Index = len(items) - 1
	}
	if m.cursor.Index < 0 {
		m.cursor.Index = 0
	}
	selected := m.selectedIndex(items)
	if selected >= 0 {
		m.cursor.Index = selected
	}
}

func (m settingsModel) selectedIndex(items []pickItem) int {
	src := m.session.Keys.Source()
	fp := m.session.Cfg.GPGFingerprint
	path := m.session.Cfg.SecretKeyFile
	for i, it := range items {
		switch it.kind {
		case pickGPG:
			if src == crypto.KeySourceGPG && crypto.FingerprintsEqual(m.gpgKeys[it.gpgIdx].Fingerprint, fp) {
				return i
			}
		case pickFile:
			if src == crypto.KeySourceFile && m.fileKeys[it.fileIdx].path == path {
				return i
			}
		}
	}
	return -1
}

func (m settingsModel) pickItems() []pickItem {
	var items []pickItem
	for i := range m.gpgKeys {
		items = append(items, pickItem{kind: pickGPG, gpgIdx: i})
	}
	for i := range m.fileKeys {
		items = append(items, pickItem{kind: pickFile, fileIdx: i})
	}
	items = append(items, pickItem{kind: pickSpecify})
	if m.gpgOK && len(m.gpgKeys) == 0 && !m.generating {
		items = append(items, pickItem{kind: pickGenerate})
	}
	return items
}

func (m settingsModel) activatePick() (settingsModel, tea.Cmd) {
	items := m.pickItems()
	if m.cursor.Index < 0 || m.cursor.Index >= len(items) {
		return m, nil
	}
	it := items[m.cursor.Index]
	switch it.kind {
	case pickGPG:
		return m.selectGPG(it.gpgIdx)
	case pickFile:
		return m.selectFile(it.fileIdx)
	case pickSpecify:
		m.view = settingsPathModal
		m.err = ""
		m.pathInput.SetValue("")
		m.pathInput.Focus()
		return m, textinput.Blink
	case pickGenerate:
		m.generating = true
		m.err = ""
		m.status = "generating OpenPGP key…"
		return m, generateGPGKeyCmd()
	}
	return m, nil
}

func (m settingsModel) selectGPG(idx int) (settingsModel, tea.Cmd) {
	if idx < 0 || idx >= len(m.gpgKeys) {
		return m, nil
	}
	key := m.gpgKeys[idx]
	err := m.session.UpdateConfig(func(c *config.Config) {
		c.KeySource = "gpg"
		c.GPGFingerprint = key.Fingerprint
	})
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.view = settingsHome
	m.err = ""
	m.status = "selected " + crypto.ShortFingerprint(key.Fingerprint)
	return m, nil
}

func (m settingsModel) selectFile(idx int) (settingsModel, tea.Cmd) {
	if idx < 0 || idx >= len(m.fileKeys) {
		return m, nil
	}
	e := m.fileKeys[idx]
	if !e.valid {
		m.err = "That key file is not readable or is not a valid secret key."
		return m, nil
	}
	err := m.session.UpdateConfig(func(c *config.Config) {
		c.KeySource = "file"
		c.SecretKeyFile = e.path
		c.SecretKeyFiles = config.AddSecretKeyFile(c.SecretKeyFiles, e.path)
		c.GPGFingerprint = ""
	})
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	m.view = settingsHome
	m.err = ""
	short := crypto.ShortFingerprint(e.fingerprint)
	if short == "" {
		short = filepath.Base(e.path)
	}
	m.status = "selected " + short
	return m, nil
}

func (m settingsModel) confirmPath() (settingsModel, tea.Cmd) {
	raw := strings.TrimSpace(m.pathInput.Value())
	if raw == "" {
		m.err = "Enter a path to a secret key file."
		return m, nil
	}
	info, err := crypto.InspectSecretKeyFile(raw)
	if err != nil {
		m.err = err.Error()
		return m, nil
	}
	path := info.Path
	if abs, aerr := filepath.Abs(path); aerr == nil {
		path = abs
	}
	saveErr := m.session.UpdateConfig(func(c *config.Config) {
		c.KeySource = "file"
		c.SecretKeyFile = path
		c.SecretKeyFiles = config.AddSecretKeyFile(c.SecretKeyFiles, path)
		c.GPGFingerprint = ""
	})
	if saveErr != nil {
		m.err = saveErr.Error()
		return m, nil
	}
	m.fileKeys = appendOrReplaceFileKey(m.fileKeys, fileKeyEntry{
		path:        path,
		fingerprint: info.Fingerprint,
		userIDs:     info.UserIDs,
		valid:       true,
	})
	m.view = settingsHome
	m.pathInput.Blur()
	m.err = ""
	m.status = "selected " + crypto.ShortFingerprint(info.Fingerprint)
	return m, nil
}

func appendOrReplaceFileKey(keys []fileKeyEntry, next fileKeyEntry) []fileKeyEntry {
	for i, e := range keys {
		if e.path == next.path {
			keys[i] = next
			return keys
		}
	}
	return append(keys, next)
}

func (m settingsModel) clickHome(msg tea.MouseMsg) (settingsModel, tea.Cmd) {
	if zone.Get("set-select-key").InBounds(msg) {
		return m.openPick()
	}
	if zone.Get("set-logout").InBounds(msg) {
		return m.logout()
	}
	if zone.Get("set-back").InBounds(msg) {
		return m.leave()
	}
	return m, nil
}

func (m settingsModel) clickPick(msg tea.MouseMsg) (settingsModel, tea.Cmd) {
	items := m.pickItems()
	for i := range items {
		if zone.Get(fmt.Sprintf("pick-%d", i)).InBounds(msg) {
			m.cursor.Index = i
			return m.activatePick()
		}
	}
	if zone.Get("set-back").InBounds(msg) {
		m.view = settingsHome
		m.err = ""
		return m, nil
	}
	return m, nil
}

func (m settingsModel) leave() (settingsModel, tea.Cmd) {
	if m.session.Keys.HasKeyConfigured() && !m.session.Keys.IsUnlocked() {
		return m, func() tea.Msg { return navigateMsg{screen: ScreenUnlock} }
	}
	return m, func() tea.Msg { return navigateMsg{screen: ScreenInbox} }
}

func (m settingsModel) logout() (settingsModel, tea.Cmd) {
	if err := m.session.Logout(); err != nil {
		m.err = err.Error()
		return m, nil
	}
	return m, func() tea.Msg { return navigateMsg{screen: ScreenLogin} }
}

func (m settingsModel) View() string {
	switch m.view {
	case settingsPathModal:
		return m.viewPathModal()
	case settingsPickKey:
		return m.viewPickKey()
	default:
		return m.viewHome()
	}
}

func (m settingsModel) viewHome() string {
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  settings")
	panelW := max(40, m.width-2)
	innerW := panelW - 6

	keyLines := []string{styles.Bright.Render("Selected private key")}
	if !m.loaded {
		keyLines = append(keyLines, styles.Muted.Render("checking keys…"))
	} else if summary, ok := m.selectedSummary(innerW); ok {
		keyLines = append(keyLines, summary...)
	} else if m.session.Keys.HadSelectedKey() {
		keyLines = append(keyLines,
			styles.Danger.Render("Previously selected key is no longer available."),
			styles.Muted.Render("Press K to choose another."),
		)
	} else {
		keyLines = append(keyLines,
			styles.Muted.Render("No private key selected."),
			styles.Muted.Render("Press K to choose one."),
		)
	}
	keyLines = append(keyLines, "",
		zone.Mark("set-select-key", HotkeyBracket("select new key", 'k', false, styles.Muted)),
	)
	panel := styles.PanelBlock(panelW, keyLines...)

	cfgDir, _ := config.Dir()
	note := styles.Muted.Render(fmt.Sprintf("config dir: %s", cfgDir))

	privacyLines := []string{styles.Bright.Render("Privacy")}
	for _, b := range []string{
		"• Server never sees plaintext or your private key.",
		"• GnuPG keys stay in ~/.gnupg; the TUI asks gpg-agent / pinentry when needed.",
		"• Key file paths stay on this machine and are never uploaded.",
	} {
		for _, wrapped := range styles.WrapPlain(b, innerW) {
			privacyLines = append(privacyLines, styles.Muted.Render(wrapped))
		}
	}
	privacy := styles.PanelBlock(panelW, privacyLines...)

	actions := lipgloss.JoinHorizontal(lipgloss.Top,
		zone.Mark("set-logout", HotkeyBracket("logout", 'l', false, styles.Danger)),
		"  ",
		zone.Mark("set-back", HotkeyBracket("back", 'b', false, styles.Muted)),
	)

	var errBlock string
	if m.err != "" {
		wrapped := strings.Join(styles.WrapPlain(m.err, max(24, panelW-4)), "\n")
		errBlock = styles.ErrorBanner.Width(panelW).Render(wrapped)
	}

	help := styles.HelpBar.Render(
		styles.HelpPair("k", "select key") +
			styles.HelpPair("l", "logout") +
			styles.HelpPair("esc/b", "back") +
			styles.HelpPair("q", "quit"),
	)

	parts := []string{header, "", panel, note, "", privacy}
	if errBlock != "" {
		parts = append(parts, "", errBlock)
	}
	parts = append(parts, "", actions, help, styles.Muted.Render(m.status))
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m settingsModel) selectedSummary(innerW int) ([]string, bool) {
	if !m.session.Keys.HasKeyConfigured() {
		return nil, false
	}
	src := m.session.Keys.Source()
	if src == crypto.KeySourceGPG {
		fp := m.session.Cfg.GPGFingerprint
		for _, k := range m.gpgKeys {
			if crypto.FingerprintsEqual(k.Fingerprint, fp) {
				uid := styles.Truncate(k.DisplayName(), max(12, innerW-16))
				created := ""
				if !k.Created.IsZero() {
					created = k.Created.Local().Format("2006-01-02")
				}
				lines := []string{
					styles.Accent.Render(crypto.ShortFingerprint(k.Fingerprint)) + "  " + styles.Bright.Render(uid),
					styles.Muted.Render("GnuPG keyring"),
				}
				if created != "" {
					lines[1] = styles.Muted.Render("GnuPG keyring · created " + created)
				}
				return lines, true
			}
		}
		return nil, false
	}
	path := m.session.Cfg.SecretKeyFile
	for _, e := range m.fileKeys {
		if e.path == path || e.path == crypto.ExpandUserPath(path) {
			if !e.valid {
				return nil, false
			}
			uid := styles.Truncate(e.DisplayName(), max(12, innerW-16))
			return []string{
				styles.Accent.Render(crypto.ShortFingerprint(e.fingerprint)) + "  " + styles.Bright.Render(uid),
				styles.Muted.Render(styles.Truncate(e.path, max(16, innerW-2))),
			}, true
		}
	}
	if path != "" {
		if info, err := crypto.InspectSecretKeyFile(path); err == nil {
			uid := styles.Truncate(info.DisplayName(), max(12, innerW-16))
			return []string{
				styles.Accent.Render(crypto.ShortFingerprint(info.Fingerprint)) + "  " + styles.Bright.Render(uid),
				styles.Muted.Render(styles.Truncate(info.Path, max(16, innerW-2))),
			}, true
		}
	}
	return nil, false
}

func (m settingsModel) viewPickKey() string {
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  select key")
	panelW := max(40, m.width-2)
	innerW := panelW - 6

	lines := []string{styles.Bright.Render("Secret keys")}
	if !m.gpgOK {
		_, url := gpgDownloadHint()
		lines = append(lines,
			styles.Amber.Render("gpg not found on PATH — listing key files only."),
			styles.Muted.Render("Install: "+url),
			"",
		)
	} else if m.gpgErr != "" {
		lines = append(lines, styles.Danger.Render(m.gpgErr), "")
	}

	items := m.pickItems()
	if m.generating {
		lines = append(lines, styles.Muted.Render("Generating RSA-4096 key with placeholder identity…"))
	} else if len(items) == 0 {
		lines = append(lines, styles.Muted.Render("No keys found."))
	} else {
		for i, it := range items {
			lines = append(lines, zone.Mark(fmt.Sprintf("pick-%d", i), m.renderPickItem(it, i == m.cursor.Index, innerW)))
		}
	}
	panel := styles.PanelBlock(panelW, lines...)

	var errBlock string
	if m.err != "" {
		wrapped := strings.Join(styles.WrapPlain(m.err, max(24, panelW-4)), "\n")
		errBlock = styles.ErrorBanner.Width(panelW).Render(wrapped)
	}

	help := styles.HelpBar.Render(
		styles.HelpPair("j/k", "move") +
			styles.HelpPair("⏎", "select") +
			styles.HelpPair("esc/b", "back") +
			styles.HelpPair("q", "quit"),
	)
	parts := []string{header, "", panel}
	if errBlock != "" {
		parts = append(parts, "", errBlock)
	}
	parts = append(parts, "",
		zone.Mark("set-back", HotkeyBracket("back", 'b', false, styles.Muted)),
		help,
		styles.Muted.Render(m.status),
	)
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m settingsModel) renderPickItem(it pickItem, selected bool, innerW int) string {
	mark := "  "
	style := styles.NormalRow
	if selected {
		mark = "▸ "
		style = styles.SelectedRow
	}
	switch it.kind {
	case pickGPG:
		k := m.gpgKeys[it.gpgIdx]
		uid := styles.Truncate(k.DisplayName(), max(12, innerW-16))
		line := fmt.Sprintf("%s%s  %s", mark, crypto.ShortFingerprint(k.Fingerprint), uid)
		return style.Width(innerW).Render(line)
	case pickFile:
		e := m.fileKeys[it.fileIdx]
		label := styles.Truncate(e.path, max(16, innerW-18))
		if e.valid {
			short := crypto.ShortFingerprint(e.fingerprint)
			line := fmt.Sprintf("%s%s  %s", mark, short, label)
			return style.Width(innerW).Render(line)
		}
		line := fmt.Sprintf("%s%s  %s", mark, "invalid", label)
		if selected {
			return styles.SelectedRow.Foreground(styles.ColorDanger).Width(innerW).Render(line)
		}
		return styles.Danger.Width(innerW).Render(line)
	case pickSpecify:
		return style.Width(innerW).Render(mark + "specify path…")
	case pickGenerate:
		return style.Width(innerW).Render(mark + "generate new key")
	}
	return ""
}

func (m settingsModel) viewPathModal() string {
	header := styles.AppTitle.Render("LATEX") + styles.Subtitle.Render("  key file")
	panelW := min(72, max(42, m.width-6))
	lines := []string{
		styles.Header.Render("Secret key path"),
		"",
		styles.Muted.Render("Enter the path to an armored or binary OpenPGP secret key."),
		styles.Muted.Render("The file is checked before it is saved."),
		"",
		styles.Input.Width(max(24, panelW-8)).Render(m.pathInput.View()),
	}
	panel := styles.PanelBlock(panelW, lines...)

	var errBlock string
	if m.err != "" {
		wrapped := strings.Join(styles.WrapPlain(m.err, max(24, panelW-4)), "\n")
		errBlock = styles.ErrorBanner.Width(panelW).Render(wrapped)
	}

	help := styles.HelpBar.Render(
		styles.HelpPair("⏎", "confirm") +
			styles.HelpPair("esc", "cancel") +
			styles.HelpPair("^c", "quit"),
	)
	content := lipgloss.JoinVertical(lipgloss.Center,
		header, "", panel, "", errBlock, "", help,
	)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func generateGPGKeyCmd() tea.Cmd {
	return func() tea.Msg {
		key, err := crypto.GenerateAnonymousGPGKey()
		if err != nil {
			return errMsg{err}
		}
		return gpgKeyGeneratedMsg{key: key}
	}
}
