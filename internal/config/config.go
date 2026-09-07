package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	AppDirName     = "latex-host-tui"
	ConfigFileName = "config.json"
	TokenFileName  = "tokens.json"
	DefaultBaseURL = "https://latex.gg"
)

type Config struct {
	BaseURL string `json:"base_url"`
	// KeySource: "auto" (default) | "gpg" | "file"
	KeySource string `json:"key_source,omitempty"`
	// GPGFingerprint selects a secret key from the GnuPG keyring (40 hex).
	GPGFingerprint string `json:"gpg_fingerprint,omitempty"`
	// SecretKeyFile is the currently selected key file (when KeySource is "file").
	SecretKeyFile string `json:"secret_key_file,omitempty"`
	// SecretKeyFiles is the list of known secret-key file paths.
	SecretKeyFiles []string `json:"secret_key_files,omitempty"`
	Theme          string   `json:"theme,omitempty"`
}

type Tokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	Scope        string    `json:"scope"`
	ExpiresAt    time.Time `json:"expires_at"`
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	dir := filepath.Join(base, AppDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

func ConfigPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFileName), nil
}

func TokenPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, TokenFileName), nil
}

func Default() Config {
	return Config{
		BaseURL:   DefaultBaseURL,
		KeySource: "auto",
		Theme:     "ink",
	}
}

func (c *Config) Normalize() {
	c.BaseURL = DefaultBaseURL
	if c.Theme == "" {
		c.Theme = "ink"
	}
	if c.KeySource == "" {
		c.KeySource = "auto"
	}
	if c.SecretKeyFile != "" {
		c.SecretKeyFiles = AddSecretKeyFile(c.SecretKeyFiles, c.SecretKeyFile)
	}
	cleaned := make([]string, 0, len(c.SecretKeyFiles))
	seen := map[string]struct{}{}
	for _, p := range c.SecretKeyFiles {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		cleaned = append(cleaned, p)
	}
	c.SecretKeyFiles = cleaned
}

func AddSecretKeyFile(files []string, path string) []string {
	path = strings.TrimSpace(path)
	if path == "" {
		return files
	}
	for _, f := range files {
		if f == path {
			return files
		}
	}
	return append(append([]string{}, files...), path)
}

func Load() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return Default(), err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.Normalize()
	return cfg, nil
}

func Save(cfg Config) error {
	cfg.Normalize()
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func LoadTokens() (*Tokens, error) {
	path, err := TokenPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var t Tokens
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func SaveTokens(t Tokens) error {
	path, err := TokenPath()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func ClearTokens() error {
	path, err := TokenPath()
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (t *Tokens) SetExpiry(expiresInSeconds int) {
	if expiresInSeconds <= 0 {
		expiresInSeconds = 1800
	}
	t.ExpiresAt = time.Now().Add(time.Duration(expiresInSeconds) * time.Second)
}

// NeedsRefresh reports whether the access token should be refreshed soon.
func (t *Tokens) NeedsRefresh() bool {
	if t == nil || t.AccessToken == "" {
		return true
	}
	return time.Now().After(t.ExpiresAt.Add(-2 * time.Minute))
}

func (t *Tokens) HasRefresh() bool {
	return t != nil && t.RefreshToken != ""
}
