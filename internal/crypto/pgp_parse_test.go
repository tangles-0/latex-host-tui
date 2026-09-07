package crypto

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pgp "github.com/ProtonMail/gopenpgp/v3/crypto"
)

func TestParseArmoredPublicKey(t *testing.T) {
	key, err := pgp.PGP().KeyGeneration().AddUserId("t", "t@example.test").New().GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	t.Cleanup(func() { key.ClearPrivateParams() })

	pubArmor, err := key.GetArmoredPublicKey()
	if err != nil {
		t.Fatalf("armor public: %v", err)
	}
	wantFP := strings.ToUpper(key.GetFingerprint())

	fp, cleaned, err := ParseArmoredPublicKey("  \n" + pubArmor + "\n")
	if err != nil {
		t.Fatalf("parse public: %v", err)
	}
	if fp != wantFP {
		t.Fatalf("fingerprint: got %s want %s", fp, wantFP)
	}
	if !strings.Contains(cleaned, "BEGIN PGP PUBLIC KEY") {
		t.Fatalf("cleaned armor missing public key header")
	}

	if _, _, err := ParseArmoredPublicKey(""); err == nil {
		t.Fatal("expected error for empty paste")
	}
	if _, _, err := ParseArmoredPublicKey("not a key"); err == nil {
		t.Fatal("expected error for garbage")
	}

	privArmor, err := key.Armor()
	if err != nil {
		t.Fatalf("armor private: %v", err)
	}
	if _, _, err := ParseArmoredPublicKey(privArmor); err == nil {
		t.Fatal("expected error for private key")
	}
}

func TestInspectSecretKeyFile(t *testing.T) {
	key, err := pgp.PGP().KeyGeneration().AddUserId("t", "t@example.test").New().GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	t.Cleanup(func() { key.ClearPrivateParams() })

	privArmor, err := key.Armor()
	if err != nil {
		t.Fatalf("armor private: %v", err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.asc")
	if err := os.WriteFile(path, []byte(privArmor), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := InspectSecretKeyFile(path)
	if err != nil {
		t.Fatalf("inspect: %v", err)
	}
	if info.Fingerprint != strings.ToUpper(key.GetFingerprint()) {
		t.Fatalf("fingerprint: got %s want %s", info.Fingerprint, key.GetFingerprint())
	}

	if _, err := InspectSecretKeyFile(filepath.Join(dir, "missing.asc")); err == nil {
		t.Fatal("expected error for missing file")
	}
	pubPath := filepath.Join(dir, "public.asc")
	pubArmor, err := key.GetArmoredPublicKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, []byte(pubArmor), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSecretKeyFile(pubPath); err == nil {
		t.Fatal("expected error for public key")
	}
}

func TestFriendlyUnlockError(t *testing.T) {
	if got := FriendlyUnlockError(ErrWrongPassphrase); !strings.Contains(strings.ToLower(got), "wrong passphrase") {
		t.Fatalf("friendly: %q", got)
	}
	raw := fmt.Errorf("gpg export failed: gpg: key ABC: error receiving key from agent: Bad passphrase - skipped")
	if got := FriendlyUnlockError(raw); !strings.Contains(strings.ToLower(got), "wrong passphrase") {
		t.Fatalf("friendly from gpg dump: %q", got)
	}
}
