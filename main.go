package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"

	"github.com/latex-gg/latex-host-tui/internal/config"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
	"github.com/latex-gg/latex-host-tui/internal/ui"
)

var version = "dev"

func main() {
	keyFile := flag.String("key", "", "path to OpenPGP secret key file (forces file source)")
	keySource := flag.String("key-source", "", "auto | gpg | file")
	gpgFP := flag.String("gpg-fingerprint", "", "GnuPG secret key fingerprint (40 hex)")
	noGPG := flag.Bool("no-gpg", false, "pretend gpg is not installed (session-only; not saved)")
	showHelp := flag.Bool("help", false, "show help")
	flag.Parse()

	if *showHelp || hasHelpArg() {
		printHelp()
		os.Exit(0)
	}

	if *noGPG {
		crypto.SetGPGDisabled(true)
	}
	crypto.EnsureGPGTTY()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
	persist := false
	if *keySource != "" {
		cfg.KeySource = *keySource
		persist = true
	}
	if *gpgFP != "" {
		cfg.GPGFingerprint = strings.ToUpper(strings.ReplaceAll(*gpgFP, " ", ""))
		if cfg.KeySource == "" || cfg.KeySource == "auto" {
			cfg.KeySource = "gpg"
		}
		persist = true
	}
	if *keyFile != "" {
		cfg.SecretKeyFile = *keyFile
		cfg.KeySource = "file"
		cfg.SecretKeyFiles = config.AddSecretKeyFile(cfg.SecretKeyFiles, *keyFile)
		persist = true
	}
	cfg.BaseURL = config.DefaultBaseURL
	if persist {
		_ = config.Save(cfg)
	}

	tokens, err := config.LoadTokens()
	if err != nil {
		fmt.Fprintf(os.Stderr, "tokens: %v\n", err)
		os.Exit(1)
	}

	zone.NewGlobal()
	session := ui.NewSession(cfg, tokens)
	model := ui.NewModel(session)

	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func hasHelpArg() bool {
	for _, a := range os.Args[1:] {
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

func printHelp() {
	fmt.Printf("latex-host-tui %s — local PGP decrypt client for latex-host\n\n", version)
	fmt.Print(`Reads encrypted messages from latex-host and decrypts them with a secret key
that never leaves this machine. Authenticate via browser device approval.

Key sources:
  auto (default)  Use GnuPG keyring when gpg + secret keys exist, else key file
  gpg             System GnuPG (~/.gnupg) via gpg-agent / pinentry
  file            Armored/binary secret key file

Platforms:
  Linux / macOS / Windows — same binary matrix. GnuPG mode needs gpg on PATH
  (brew/GPG Suite on macOS, Gpg4win on Windows). Without gpg, the app falls
  back to a secret key file in Settings.

OS keychain/keyring does not store OpenPGP keys — it only caches your GnuPG
passphrase for pinentry. This app talks to gpg so you do not need to export
a .asc file for normal use.

Usage:
  latex-host-tui [flags]

Flags:
  -key-source string        auto | gpg | file
  -gpg-fingerprint string   GnuPG secret key fingerprint (40 hex)
  -key string               secret key file (forces -key-source=file)
  -no-gpg                   pretend gpg is missing (same UI as no GnuPG installed)
  -help                     show this help

Config & tokens:
  Stored under your OS config dir (e.g. ~/.config/latex-host-tui/) with mode 0600.

Navigation:
  Arrows / hjkl     move
  Enter / l         open
  Esc / h           back
  g / G             top / bottom
  Ctrl+u / Ctrl+d   page
  Mouse             click rows & buttons; wheel to scroll
  d                 decrypt pasted PGP message (inbox; key must be unlocked)
  ?                 help overlay (inbox)
  q                 quit (or back on some screens)

Privacy:
  • The server never sees message plaintext or your private key.
  • The server does see that your account messaged a fingerprint, when, and size.
  • Public keys may contain User ID packets (name/email).
  • Pairwise sender hashes are per-recipient; they are not global identities.
  • Compromising your long-term secret key can expose previously downloaded ciphertext.
`)
}
