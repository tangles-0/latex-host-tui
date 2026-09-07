package crypto

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	pgp "github.com/ProtonMail/gopenpgp/v3/crypto"
)

var ErrWrongPassphrase = errors.New("wrong passphrase")

const (
	MaxPlaintextBytes  = 128 * 1024
	MaxCiphertextBytes = 256 * 1024
	MaxPublicKeyBytes  = 64 * 1024
)

// KeySource selects where the secret key comes from.
type KeySource string

const (
	KeySourceAuto KeySource = "auto" // prefer GnuPG keyring, else file
	KeySourceGPG  KeySource = "gpg"  // system GnuPG / gpg-agent
	KeySourceFile KeySource = "file" // armored/binary secret key file
)

type Keyring struct {
	mu sync.Mutex

	source         KeySource
	path           string
	gpgFingerprint string

	resolved KeySource // auto → gpg|file after Resolve
	unlocked *pgp.Key
	fp       string

	// gpgAgentReady means decrypt via `gpg --decrypt` (agent/pinentry), no in-process key.
	gpgAgentReady bool
	sessionPass   string // optional loopback passphrase for gpg decrypt (memory only)
}

type KeyringOpts struct {
	Source         KeySource
	SecretKeyFile  string
	GPGFingerprint string
}

func NewKeyring(opts KeyringOpts) *Keyring {
	src := opts.Source
	if src == "" {
		src = KeySourceAuto
	}
	k := &Keyring{
		source:         src,
		path:           opts.SecretKeyFile,
		gpgFingerprint: strings.ToUpper(strings.ReplaceAll(opts.GPGFingerprint, " ", "")),
	}
	k.Resolve()
	return k
}

func (k *Keyring) Resolve() KeySource {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.resolveLocked()
}

func (k *Keyring) resolveLocked() KeySource {
	switch k.source {
	case KeySourceGPG:
		if GPGAvailable() {
			k.resolved = KeySourceGPG
		} else {
			// Explicit gpg requested but unavailable/disabled → file fallback.
			k.resolved = KeySourceFile
		}
	case KeySourceFile:
		k.resolved = KeySourceFile
	default: // auto
		if GPGAvailable() && k.gpgFingerprint != "" {
			k.resolved = KeySourceGPG
		} else if k.path != "" {
			k.resolved = KeySourceFile
		} else if GPGAvailable() {
			k.resolved = KeySourceGPG
		} else {
			k.resolved = KeySourceFile
		}
	}
	return k.resolved
}

func (k *Keyring) Source() KeySource {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.resolved == "" {
		k.resolveLocked()
	}
	return k.resolved
}

func (k *Keyring) ConfigSource() KeySource { return k.source }

func (k *Keyring) Path() string { return k.path }

func (k *Keyring) GPGFingerprint() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.gpgFingerprint
}

func (k *Keyring) SetConfig(opts KeyringOpts) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.clearLocked()
	if opts.Source != "" {
		k.source = opts.Source
	}
	k.path = opts.SecretKeyFile
	k.gpgFingerprint = strings.ToUpper(strings.ReplaceAll(opts.GPGFingerprint, " ", ""))
	k.resolveLocked()
}

func (k *Keyring) SetPath(path string) {
	k.SetConfig(KeyringOpts{Source: k.source, SecretKeyFile: path, GPGFingerprint: k.gpgFingerprint})
}

func (k *Keyring) Fingerprint() string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fp != "" {
		return k.fp
	}
	return k.gpgFingerprint
}

func (k *Keyring) IsUnlocked() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.unlocked != nil || k.gpgAgentReady
}

func (k *Keyring) UsesAgent() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.gpgAgentReady && k.unlocked == nil
}

func (k *Keyring) HasKeyConfigured() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.hasSelectedKeyLocked()
}

func (k *Keyring) hasSelectedKeyLocked() bool {
	src := k.resolveLocked()
	if src == KeySourceGPG {
		if k.gpgFingerprint == "" || !GPGAvailable() {
			return false
		}
		keys, err := ListGPGSecretKeys()
		if err != nil {
			return false
		}
		for _, key := range keys {
			if FingerprintsEqual(key.Fingerprint, k.gpgFingerprint) {
				return true
			}
		}
		return false
	}
	if k.path == "" {
		return false
	}
	_, err := InspectSecretKeyFile(k.path)
	return err == nil
}

// HadSelectedKey reports whether config points at a key, even if it is gone.
func (k *Keyring) HadSelectedKey() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.gpgFingerprint != "" || k.path != ""
}

func (k *Keyring) Clear() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.clearLocked()
}

func (k *Keyring) clearLocked() {
	if k.unlocked != nil {
		k.unlocked.ClearPrivateParams()
		k.unlocked = nil
	}
	k.fp = ""
	k.gpgAgentReady = false
	k.sessionPass = ""
}

func (k *Keyring) NeedsPassphrase() (bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	src := k.resolveLocked()
	if src == KeySourceGPG {
		// Optional: empty enter uses pinentry/agent; passphrase uses loopback.
		return true, nil
	}
	if k.path == "" {
		return false, fmt.Errorf("secret key file is not configured")
	}
	data, err := os.ReadFile(k.path)
	if err != nil {
		return false, fmt.Errorf("cannot read secret key file: %w", err)
	}
	key, err := pgp.NewKeyFromReader(bytes.NewReader(data))
	if err != nil {
		return false, fmt.Errorf("invalid secret key: %w", err)
	}
	defer key.ClearPrivateParams()
	if !key.IsPrivate() {
		return false, fmt.Errorf("key file does not contain a private key")
	}
	return key.IsLocked()
}

func (k *Keyring) Unlock(passphrase string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	src := k.resolveLocked()
	if src == KeySourceGPG {
		return k.unlockGPGLocked(passphrase)
	}
	return k.unlockFileLocked(passphrase)
}

func (k *Keyring) unlockGPGLocked(passphrase string) error {
	fp := k.gpgFingerprint
	if fp == "" {
		keys, err := ListGPGSecretKeys()
		if err != nil {
			return err
		}
		switch len(keys) {
		case 0:
			return fmt.Errorf("no secret keys in GnuPG keyring — generate one with gpg --full-generate-key")
		case 1:
			fp = keys[0].Fingerprint
			k.gpgFingerprint = fp
		default:
			return fmt.Errorf("multiple GnuPG secret keys found — pick one in Settings")
		}
	}

	// Prefer loading into-process when we have a passphrase (export is still encrypted;
	// we unlock with the same passphrase via gopenpgp).
	if passphrase != "" {
		armored, err := ExportGPGSecretKeyArmored(fp, passphrase)
		if err != nil {
			return err
		}
		if err := k.loadKeyBytesLocked([]byte(armored), passphrase); err != nil {
			return err
		}
		k.gpgAgentReady = false
		k.sessionPass = ""
		return nil
	}

	// No passphrase in TUI: use gpg-agent / pinentry on each decrypt (or cached by agent).
	// Verify the key is present.
	keys, err := ListGPGSecretKeys()
	if err != nil {
		return err
	}
	found := false
	for _, key := range keys {
		if strings.EqualFold(key.Fingerprint, fp) || strings.HasSuffix(strings.ToUpper(key.Fingerprint), strings.ToUpper(fp)) {
			found = true
			k.gpgFingerprint = key.Fingerprint
			fp = key.Fingerprint
			break
		}
	}
	if !found {
		return fmt.Errorf("GnuPG secret key %s not found", ShortFingerprint(fp))
	}

	k.clearLocked()
	k.gpgFingerprint = fp
	k.fp = fp
	k.gpgAgentReady = true
	return nil
}

func (k *Keyring) unlockFileLocked(passphrase string) error {
	if k.path == "" {
		return fmt.Errorf("secret key file is not configured")
	}
	data, err := os.ReadFile(k.path)
	if err != nil {
		return fmt.Errorf("cannot read secret key file: %w", err)
	}
	return k.loadKeyBytesLocked(data, passphrase)
}

func (k *Keyring) loadKeyBytesLocked(data []byte, passphrase string) error {
	lockedKey, err := pgp.NewKeyFromReader(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("invalid secret key: %w", err)
	}
	if !lockedKey.IsPrivate() {
		lockedKey.ClearPrivateParams()
		return fmt.Errorf("key material is not a private key")
	}

	isLocked, err := lockedKey.IsLocked()
	if err != nil {
		lockedKey.ClearPrivateParams()
		return err
	}

	var unlocked *pgp.Key
	if isLocked {
		unlocked, err = lockedKey.Unlock([]byte(passphrase))
		lockedKey.ClearPrivateParams()
		if err != nil {
			return ErrWrongPassphrase
		}
	} else {
		unlocked = lockedKey
	}

	if k.unlocked != nil {
		k.unlocked.ClearPrivateParams()
	}
	k.unlocked = unlocked
	k.fp = strings.ToUpper(unlocked.GetFingerprint())
	k.gpgAgentReady = false
	k.sessionPass = ""
	return nil
}

func (k *Keyring) Decrypt(ciphertext string) (string, error) {
	k.mu.Lock()
	unlocked := k.unlocked
	agent := k.gpgAgentReady
	fp := k.gpgFingerprint
	pass := k.sessionPass
	k.mu.Unlock()

	if unlocked == nil && !agent {
		return "", fmt.Errorf("secret key is locked — unlock it first")
	}
	if !strings.Contains(ciphertext, "-----BEGIN PGP MESSAGE-----") {
		return "", fmt.Errorf("message is not an armored OpenPGP encrypted message")
	}
	if len(ciphertext) > MaxCiphertextBytes {
		return "", fmt.Errorf("ciphertext exceeds size limit (%d KiB)", MaxCiphertextBytes/1024)
	}

	if unlocked != nil {
		handle, err := pgp.PGP().Decryption().DecryptionKey(unlocked).New()
		if err != nil {
			return "", fmt.Errorf("decrypt setup failed: %w", err)
		}
		result, err := handle.Decrypt([]byte(ciphertext), pgp.Armor)
		if err != nil {
			return "", fmt.Errorf("decryption failed — wrong key or corrupt message: %w", err)
		}
		plain := result.Bytes()
		if len(plain) > MaxPlaintextBytes {
			return "", fmt.Errorf("plaintext exceeds size limit (%d KiB)", MaxPlaintextBytes/1024)
		}
		return string(plain), nil
	}

	return DecryptWithGPG(ciphertext, fp, pass)
}

// ParseArmoredPublicKey reads a pasted OpenPGP public key block and returns
// its fingerprint plus a normalized public-only armored form.
func ParseArmoredPublicKey(armored string) (fingerprint, publicArmor string, err error) {
	trimmed := strings.TrimSpace(armored)
	if trimmed == "" {
		return "", "", fmt.Errorf("paste the recipient's PGP public key")
	}
	if len(trimmed) > MaxPublicKeyBytes {
		return "", "", fmt.Errorf("public key exceeds size limit")
	}
	if strings.Contains(trimmed, "BEGIN PGP PRIVATE KEY") || strings.Contains(trimmed, "BEGIN PGP SECRET KEY") {
		return "", "", fmt.Errorf("that is a private key - paste a public key instead")
	}
	if !strings.Contains(trimmed, "BEGIN PGP PUBLIC KEY") {
		return "", "", fmt.Errorf("paste an armored PGP public key block")
	}
	key, err := pgp.NewKeyFromArmored(trimmed)
	if err != nil {
		return "", "", fmt.Errorf("invalid public key: %w", err)
	}
	if key.IsPrivate() {
		key.ClearPrivateParams()
		return "", "", fmt.Errorf("that is a private key - paste a public key instead")
	}
	fp := strings.ToUpper(key.GetFingerprint())
	if fp == "" {
		return "", "", fmt.Errorf("could not read key fingerprint")
	}
	cleaned, err := key.GetArmoredPublicKey()
	if err != nil {
		return "", "", fmt.Errorf("could not armor public key: %w", err)
	}
	return fp, cleaned, nil
}

func EncryptToArmored(publicKeyArmored, plaintext string) (string, error) {
	if len(plaintext) > MaxPlaintextBytes {
		return "", fmt.Errorf("plaintext exceeds size limit (%d KiB)", MaxPlaintextBytes/1024)
	}
	if len(publicKeyArmored) > MaxPublicKeyBytes {
		return "", fmt.Errorf("public key exceeds size limit")
	}
	pub, err := pgp.NewKeyFromArmored(publicKeyArmored)
	if err != nil {
		return "", fmt.Errorf("invalid recipient public key: %w", err)
	}
	handle, err := pgp.PGP().Encryption().Recipient(pub).New()
	if err != nil {
		return "", fmt.Errorf("encrypt setup failed: %w", err)
	}
	msg, err := handle.Encrypt([]byte(plaintext))
	if err != nil {
		return "", fmt.Errorf("encryption failed: %w", err)
	}
	armored, err := msg.Armor()
	if err != nil {
		return "", err
	}
	if len(armored) > MaxCiphertextBytes {
		return "", fmt.Errorf("encrypted message exceeds size limit (%d KiB)", MaxCiphertextBytes/1024)
	}
	if !strings.Contains(armored, "-----BEGIN PGP MESSAGE-----") {
		return "", fmt.Errorf("encryption did not produce armored OpenPGP message")
	}
	return armored, nil
}

func NormalizeFingerprint(fp string) (string, error) {
	var b strings.Builder
	for _, r := range fp {
		if unicode.IsSpace(r) || r == ':' {
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	out := b.String()
	if len(out) != 40 {
		return "", fmt.Errorf("fingerprint must be 40 hex characters")
	}
	for _, r := range out {
		if !((r >= '0' && r <= '9') || (r >= 'A' && r <= 'F')) {
			return "", fmt.Errorf("fingerprint must be 40 hex characters")
		}
	}
	return out, nil
}

func ShortHash(senderHash string) string {
	if len(senderHash) <= 12 {
		return senderHash
	}
	return senderHash[:8] + "…" + senderHash[len(senderHash)-4:]
}

func ShortFingerprint(fp string) string {
	fp = strings.ToUpper(strings.ReplaceAll(fp, " ", ""))
	if len(fp) < 8 {
		return fp
	}
	return fp[len(fp)-8:]
}

func FingerprintsEqual(a, b string) bool {
	a = strings.ToUpper(strings.ReplaceAll(a, " ", ""))
	b = strings.ToUpper(strings.ReplaceAll(b, " ", ""))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if len(a) >= 8 && strings.HasSuffix(b, a[len(a)-8:]) {
		return true
	}
	if len(b) >= 8 && strings.HasSuffix(a, b[len(b)-8:]) {
		return true
	}
	return false
}

func ExpandUserPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return p
		}
		if p == "~" {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

type FileKeyInfo struct {
	Path        string
	Fingerprint string
	UserIDs     []string
}

func (k FileKeyInfo) DisplayName() string {
	if len(k.UserIDs) > 0 {
		return k.UserIDs[0]
	}
	if k.Path != "" {
		return k.Path
	}
	return ShortFingerprint(k.Fingerprint)
}

func InspectSecretKeyFile(path string) (FileKeyInfo, error) {
	info := FileKeyInfo{Path: path}
	expanded := ExpandUserPath(path)
	if expanded == "" {
		return info, fmt.Errorf("enter a path to a secret key file")
	}
	info.Path = expanded
	st, err := os.Stat(expanded)
	if err != nil {
		if os.IsNotExist(err) {
			return info, fmt.Errorf("file not found")
		}
		return info, fmt.Errorf("cannot read file")
	}
	if st.IsDir() {
		return info, fmt.Errorf("path is a directory")
	}
	if st.Size() == 0 {
		return info, fmt.Errorf("file is empty")
	}
	data, err := os.ReadFile(expanded)
	if err != nil {
		return info, fmt.Errorf("cannot read file")
	}
	key, err := pgp.NewKeyFromReader(bytes.NewReader(data))
	if err != nil {
		return info, fmt.Errorf("not a valid OpenPGP key")
	}
	defer key.ClearPrivateParams()
	if !key.IsPrivate() {
		return info, fmt.Errorf("file is not a private key")
	}
	info.Fingerprint = strings.ToUpper(key.GetFingerprint())
	if ent := key.GetEntity(); ent != nil {
		for _, id := range ent.Identities {
			if id != nil && id.Name != "" {
				info.UserIDs = append(info.UserIDs, id.Name)
			}
		}
	}
	return info, nil
}

func FriendlyUnlockError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrWrongPassphrase) || isBadPassphraseMessage(err.Error()) {
		return "Wrong passphrase. Try again, or leave the field empty and press Enter to use pinentry."
	}
	s := strings.TrimSpace(err.Error())
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	s = strings.ReplaceAll(s, "  ", " ")
	if len(s) > 140 {
		return s[:137] + "…"
	}
	return s
}

func isBadPassphraseMessage(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "bad passphrase") || strings.Contains(low, "wrong passphrase")
}
