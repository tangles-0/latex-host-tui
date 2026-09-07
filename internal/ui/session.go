package ui

import (
	"sync"

	"github.com/latex-gg/latex-host-tui/internal/api"
	"github.com/latex-gg/latex-host-tui/internal/config"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
)

// Session holds shared runtime state for the TUI.
type Session struct {
	mu      sync.RWMutex
	Cfg     config.Config
	Tokens  *config.Tokens
	Client  *api.Client
	Keys    *crypto.Keyring
	Account *api.PgpKeyStatus
}

func NewSession(cfg config.Config, tokens *config.Tokens) *Session {
	crypto.EnsureGPGTTY()
	cfg.Normalize()
	s := &Session{
		Cfg:    cfg,
		Tokens: tokens,
		Keys: crypto.NewKeyring(crypto.KeyringOpts{
			Source:         crypto.KeySource(cfg.KeySource),
			SecretKeyFile:  cfg.SecretKeyFile,
			GPGFingerprint: cfg.GPGFingerprint,
		}),
	}
	s.Client = api.New(config.DefaultBaseURL, s)
	return s
}

func (s *Session) AccessToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Tokens == nil {
		return ""
	}
	return s.Tokens.AccessToken
}

func (s *Session) RefreshToken() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.Tokens == nil {
		return ""
	}
	return s.Tokens.RefreshToken
}

func (s *Session) OnTokens(access, refresh string, expiresIn int, scope string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Tokens == nil {
		s.Tokens = &config.Tokens{}
	}
	s.Tokens.AccessToken = access
	if refresh != "" {
		s.Tokens.RefreshToken = refresh
	}
	s.Tokens.TokenType = "Bearer"
	s.Tokens.Scope = scope
	s.Tokens.SetExpiry(expiresIn)
	return config.SaveTokens(*s.Tokens)
}

func (s *Session) LoggedIn() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Tokens != nil && s.Tokens.RefreshToken != ""
}

func (s *Session) Logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Tokens = nil
	s.Account = nil
	s.Keys.Clear()
	return config.ClearTokens()
}

// ClearAuth implements api.TokenProvider — wipe tokens without touching the keyring.
func (s *Session) ClearAuth() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Tokens = nil
	s.Account = nil
	return config.ClearTokens()
}

func (s *Session) SaveConfig() error {
	s.mu.RLock()
	cfg := s.Cfg
	s.mu.RUnlock()
	return config.Save(cfg)
}

func (s *Session) UpdateConfig(fn func(*config.Config)) error {
	s.mu.Lock()
	fn(&s.Cfg)
	s.Cfg.Normalize()
	cfg := s.Cfg
	s.Client.SetBaseURL(config.DefaultBaseURL)
	s.Keys.SetConfig(crypto.KeyringOpts{
		Source:         crypto.KeySource(cfg.KeySource),
		SecretKeyFile:  cfg.SecretKeyFile,
		GPGFingerprint: cfg.GPGFingerprint,
	})
	s.mu.Unlock()
	return config.Save(cfg)
}
