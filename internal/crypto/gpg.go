package crypto

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// SecretKeyInfo is a primary secret key from the local GnuPG keyring.
type SecretKeyInfo struct {
	Fingerprint string
	KeyID       string
	UserIDs     []string
	Created     time.Time
}

var (
	gpgMu       sync.RWMutex
	gpgDisabled bool
	gpgBinary   string // resolved path, empty if missing
)

// SetGPGDisabled forces GnuPG integration off (e.g. --no-gpg). Session-only.
func SetGPGDisabled(v bool) {
	gpgMu.Lock()
	defer gpgMu.Unlock()
	gpgDisabled = v
	gpgBinary = ""
}

// GPGAvailable reports whether a usable gpg binary is on PATH.
// --no-gpg makes this false so the UI matches a machine without GnuPG.
// Works on Linux, macOS (Homebrew / GPG Suite), and Windows (Gpg4win → gpg.exe).
func GPGAvailable() bool {
	return gpgPath() != ""
}

func gpgPath() string {
	gpgMu.RLock()
	disabled := gpgDisabled
	cached := gpgBinary
	gpgMu.RUnlock()
	if disabled {
		return ""
	}
	if cached != "" {
		return cached
	}

	candidates := []string{"gpg", "gpg2"}
	if runtime.GOOS == "windows" {
		candidates = []string{"gpg.exe", "gpg", "gpg2.exe", "gpg2"}
	}
	var found string
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			found = p
			break
		}
	}
	gpgMu.Lock()
	gpgBinary = found
	gpgMu.Unlock()
	return found
}

func gpgCmd(args ...string) *exec.Cmd {
	bin := gpgPath()
	if bin == "" {
		bin = "gpg"
	}
	cmd := exec.Command(bin, args...)
	env := os.Environ()
	if tty := os.Getenv("GPG_TTY"); tty != "" {
		env = append(env, "GPG_TTY="+tty)
	}
	cmd.Env = env
	return cmd
}

// EnsureGPGTTY sets GPG_TTY when possible so pinentry can prompt.
// No-op on Windows (pinentry-qt / pinentry-w32 does not need GPG_TTY).
func EnsureGPGTTY() {
	if runtime.GOOS == "windows" {
		return
	}
	if os.Getenv("GPG_TTY") != "" {
		return
	}
	out, err := exec.Command("tty").Output()
	if err != nil {
		return
	}
	tty := strings.TrimSpace(string(out))
	if tty != "" && tty != "not a tty" {
		_ = os.Setenv("GPG_TTY", tty)
	}
}

// ListGPGSecretKeys returns primary secret keys from the GnuPG keyring.
func ListGPGSecretKeys() ([]SecretKeyInfo, error) {
	if !GPGAvailable() {
		return nil, fmt.Errorf("gpg not found on PATH — install GnuPG to use the system keyring")
	}
	cmd := gpgCmd("--list-secret-keys", "--with-colons", "--fixed-list-mode")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gpg list-secret-keys failed: %w", err)
	}

	var keys []SecretKeyInfo
	var cur *SecretKeyInfo
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		fields := strings.Split(sc.Text(), ":")
		if len(fields) < 10 {
			continue
		}
		switch fields[0] {
		case "sec", "sec#":
			if cur != nil && cur.Fingerprint != "" {
				keys = append(keys, *cur)
			}
			cur = &SecretKeyInfo{KeyID: fields[4]}
			if created, err := parseGPGEpoch(fields[5]); err == nil {
				cur.Created = created
			}
		case "fpr", "fp2":
			if cur == nil {
				continue
			}
			fp := strings.ToUpper(fields[9])
			if cur.Fingerprint == "" || (len(fp) == 40 && len(cur.Fingerprint) != 40) {
				cur.Fingerprint = fp
			}
		case "uid":
			if cur == nil {
				continue
			}
			if uid := fields[9]; uid != "" {
				cur.UserIDs = append(cur.UserIDs, uid)
			}
		}
	}
	if cur != nil && cur.Fingerprint != "" {
		keys = append(keys, *cur)
	}
	return keys, sc.Err()
}

func parseGPGEpoch(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fmt.Errorf("empty")
	}
	var n int64
	if _, err := fmt.Sscan(s, &n); err != nil {
		return time.Time{}, err
	}
	return time.Unix(n, 0), nil
}

// ExportGPGPublicKeyArmored exports the public key for the given fingerprint.
func ExportGPGPublicKeyArmored(fingerprint string) (string, error) {
	if !GPGAvailable() {
		return "", fmt.Errorf("gpg not found on PATH")
	}
	fp := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(fingerprint, " ", ""), ":", ""))
	if len(fp) < 8 {
		return "", fmt.Errorf("invalid key fingerprint/id")
	}
	cmd := gpgCmd("--batch", "--yes", "--armor", "--export", fp)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("gpg export public key failed: %s", shortErr(msg))
	}
	armored := stdout.String()
	if !strings.Contains(armored, "BEGIN PGP PUBLIC KEY") {
		return "", fmt.Errorf("gpg did not return a public key for %s", ShortFingerprint(fp))
	}
	return armored, nil
}

// ExportGPGSecretKeyArmored asks GnuPG for secret key material in memory only.
// Empty passphrase → pinentry / gpg-agent (GUI keyring/keychain cache when configured).
// Non-empty → --pinentry-mode loopback with the TUI-supplied passphrase.
func ExportGPGSecretKeyArmored(fingerprint, passphrase string) (string, error) {
	if !GPGAvailable() {
		return "", fmt.Errorf("gpg not found on PATH")
	}
	fp := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(fingerprint, " ", ""), ":", ""))
	if len(fp) < 8 {
		return "", fmt.Errorf("invalid key fingerprint/id")
	}

	var cmd *exec.Cmd
	if passphrase != "" {
		cmd = gpgCmd(
			"--batch", "--yes",
			"--pinentry-mode", "loopback",
			"--passphrase-fd", "0",
			"--armor", "--export-secret-keys", fp,
		)
		cmd.Stdin = strings.NewReader(passphrase + "\n")
	} else {
		EnsureGPGTTY()
		cmd = gpgCmd("--armor", "--export-secret-keys", fp)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if isBadPassphraseMessage(msg) {
			return "", ErrWrongPassphrase
		}
		if passphrase == "" {
			return "", fmt.Errorf("gpg-agent/pinentry export failed. Enter your passphrase below to use loopback mode")
		}
		return "", fmt.Errorf("could not export the secret key from GnuPG")
	}
	armored := stdout.String()
	if !strings.Contains(armored, "BEGIN PGP PRIVATE KEY") && !strings.Contains(armored, "BEGIN PGP SECRET KEY") {
		return "", fmt.Errorf("gpg did not return a secret key (wrong id, or pinentry cancelled)")
	}
	return armored, nil
}

func shortErr(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

func (k SecretKeyInfo) DisplayName() string {
	if len(k.UserIDs) > 0 {
		return k.UserIDs[0]
	}
	return ShortFingerprint(k.Fingerprint)
}

// DecryptWithGPG decrypts via the system GnuPG agent.
// Empty passphrase → pinentry / agent cache. Non-empty → loopback on fd 3.
func DecryptWithGPG(ciphertext, fingerprint, passphrase string) (string, error) {
	if !GPGAvailable() {
		return "", fmt.Errorf("gpg not found on PATH")
	}
	args := []string{"--quiet", "--decrypt"}
	if fingerprint != "" {
		args = append([]string{"--try-secret-key", fingerprint}, args...)
	}

	var cmd *exec.Cmd
	if passphrase != "" {
		pr, pw, err := os.Pipe()
		if err != nil {
			return "", err
		}
		cmd = gpgCmd(append([]string{
			"--batch", "--yes",
			"--pinentry-mode", "loopback",
			"--passphrase-fd", "3",
		}, args...)...)
		cmd.ExtraFiles = []*os.File{pr}
		cmd.Stdin = strings.NewReader(ciphertext)
		go func() {
			_, _ = pw.Write([]byte(passphrase + "\n"))
			_ = pw.Close()
		}()
		defer pr.Close()
	} else {
		EnsureGPGTTY()
		cmd = gpgCmd(args...)
		cmd.Stdin = strings.NewReader(ciphertext)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		if isBadPassphraseMessage(msg) {
			return "", ErrWrongPassphrase
		}
		return "", fmt.Errorf("gpg decrypt failed: %s", shortErr(msg))
	}
	plain := stdout.String()
	if len(plain) > MaxPlaintextBytes {
		return "", fmt.Errorf("plaintext exceeds size limit")
	}
	return plain, nil
}

var anonNames = []string{
	"Cedar Hollow", "River Stone", "North Gale", "Quiet Ember",
	"Maple Drift", "Silver Dune", "Copper Finch", "Amber Vale",
}

var anonEmails = []string{
	"cedar.hollow@example.invalid",
	"river.stone@example.invalid",
	"north.gale@example.invalid",
	"quiet.ember@example.invalid",
	"maple.drift@example.invalid",
	"silver.dune@example.invalid",
}

func pickAnon(list []string) string {
	if len(list) == 0 {
		return "anon@example.invalid"
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(list))))
	if err != nil {
		return list[0]
	}
	return list[n.Int64()]
}

// GenerateAnonymousGPGKey creates a new RSA4096 key in the local GnuPG keyring
// with meaningless placeholder UID fields (no interactive prompts).
func GenerateAnonymousGPGKey() (SecretKeyInfo, error) {
	if !GPGAvailable() {
		return SecretKeyInfo{}, fmt.Errorf("gpg not found on PATH")
	}
	before, _ := ListGPGSecretKeys()
	beforeFP := map[string]struct{}{}
	for _, k := range before {
		beforeFP[k.Fingerprint] = struct{}{}
	}

	name := pickAnon(anonNames)
	email := pickAnon(anonEmails)
	// %no-protection: no passphrase so unlock works without pinentry friction.
	batch := fmt.Sprintf(`%%echo Generating OpenPGP key
Key-Type: RSA
Key-Length: 4096
Key-Usage: sign
Subkey-Type: RSA
Subkey-Length: 4096
Subkey-Usage: encrypt
Name-Real: %s
Name-Email: %s
Expire-Date: 5y
%%no-protection
%%commit
%%echo done
`, name, email)

	cmd := gpgCmd("--batch", "--yes", "--generate-key")
	cmd.Stdin = strings.NewReader(batch)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return SecretKeyInfo{}, fmt.Errorf("gpg generate-key failed: %s", shortErr(msg))
	}

	after, err := ListGPGSecretKeys()
	if err != nil {
		return SecretKeyInfo{}, err
	}
	var created SecretKeyInfo
	for _, k := range after {
		if _, seen := beforeFP[k.Fingerprint]; !seen {
			created = k
			break
		}
	}
	if created.Fingerprint == "" {
		// Fallback: newest by Created timestamp
		for _, k := range after {
			if created.Fingerprint == "" || k.Created.After(created.Created) {
				created = k
			}
		}
	}
	if created.Fingerprint == "" {
		return SecretKeyInfo{}, fmt.Errorf("key generated but could not be listed — check: gpg --list-secret-keys")
	}
	return created, nil
}
