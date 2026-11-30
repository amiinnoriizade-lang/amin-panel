package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVaultEncryptsAndDecryptsNodeTokens(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	vault, err := NewVault(state)
	if err != nil { t.Fatal(err) }
	token := "a-long-test-node-token-that-is-not-stored-in-plain-text"
	encrypted, err := vault.Encrypt(token)
	if err != nil { t.Fatal(err) }
	if encrypted == token || encrypted == "" { t.Fatal("token was not encrypted") }
	got, err := vault.Decrypt(encrypted)
	if err != nil { t.Fatal(err) }
	if got != token { t.Fatalf("decrypted token=%q", got) }
	again, err := NewVault(state)
	if err != nil { t.Fatal(err) }
	got, err = again.Decrypt(encrypted)
	if err != nil || got != token { t.Fatalf("decrypt after restart: got=%q err=%v", got, err) }
	info, err := os.Stat(filepath.Join(filepath.Dir(state), "node-token.key"))
	if err != nil { t.Fatal(err) }
	if info.Mode().Perm() != 0600 { t.Fatalf("key file mode=%o, want 0600", info.Mode().Perm()) }
}

func TestVaultRejectsTamperedCiphertext(t *testing.T) {
	vault, err := NewVault(filepath.Join(t.TempDir(), "state.json"))
	if err != nil { t.Fatal(err) }
	encrypted, err := vault.Encrypt("valid-node-token")
	if err != nil { t.Fatal(err) }
	if _, err := vault.Decrypt(encrypted+"tampered"); err == nil { t.Fatal("tampered ciphertext was accepted") }
}
