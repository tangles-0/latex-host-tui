package ui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/latex-gg/latex-host-tui/internal/crypto"
)

// claimAndVerifyPgpCmd uploads the local public key, decrypts the server
// challenge, and completes verification so the account is claimed.
func claimAndVerifyPgpCmd(s *Session, fingerprint string) tea.Cmd {
	return func() tea.Msg {
		fp := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(fingerprint, " ", ""), ":", ""))
		if fp == "" {
			return errMsg{fmt.Errorf("missing fingerprint for claim")}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		existing, err := s.Client.AccountPgpKey(ctx)
		if err != nil {
			return errMsg{fmt.Errorf("check account key: %w", err)}
		}
		if existing.Key != nil && existing.Key.Status == "claimed" {
			if strings.EqualFold(existing.Key.Fingerprint, fp) {
				return pgpVerifiedMsg{key: existing.Key, already: true}
			}
			return errMsg{fmt.Errorf(
				"account already has claimed key %s — delete it on the website to claim this one",
				crypto.ShortFingerprint(existing.Key.Fingerprint),
			)}
		}

		pub, err := crypto.ExportGPGPublicKeyArmored(fp)
		if err != nil {
			return errMsg{fmt.Errorf("export public key: %w", err)}
		}

		pending, err := s.Client.PutPgpKey(ctx, pub)
		if err != nil {
			return errMsg{fmt.Errorf("upload public key: %w", err)}
		}
		if pending.Key == nil {
			return errMsg{fmt.Errorf("server returned no pending key")}
		}
		challenge := ""
		if pending.Key.VerifyChallengeCiphertext != nil {
			challenge = *pending.Key.VerifyChallengeCiphertext
		}
		if challenge == "" {
			return errMsg{fmt.Errorf("server did not return a verification challenge")}
		}

		if !s.Keys.IsUnlocked() {
			if err := s.Keys.Unlock(""); err != nil {
				return errMsg{fmt.Errorf("unlock key to decrypt challenge: %w", err)}
			}
		}

		plain, err := s.Keys.Decrypt(challenge)
		if err != nil {
			return errMsg{fmt.Errorf("decrypt verification challenge: %w", err)}
		}
		code := extractVerifyCode(plain)
		if code == "" {
			return errMsg{fmt.Errorf("decrypted challenge did not contain a hex verification code")}
		}

		verified, err := s.Client.VerifyPgpKey(ctx, code)
		if err != nil {
			return errMsg{fmt.Errorf("submit verification: %w", err)}
		}
		if verified.Key == nil {
			return errMsg{fmt.Errorf("verification succeeded but no key returned")}
		}
		return pgpVerifiedMsg{key: verified.Key}
	}
}

func extractVerifyCode(plain string) string {
	// Challenge plaintext is the hex code; tolerate surrounding whitespace/newlines.
	var b strings.Builder
	for _, r := range strings.TrimSpace(plain) {
		if unicode.IsSpace(r) {
			continue
		}
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		// Non-hex character — fall back to first whitespace-delimited token.
		break
	}
	if b.Len() >= 8 {
		return b.String()
	}
	fields := strings.Fields(strings.TrimSpace(plain))
	if len(fields) == 0 {
		return ""
	}
	tok := strings.ToLower(fields[0])
	for _, r := range tok {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return ""
		}
	}
	return tok
}
