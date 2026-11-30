package agent

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type Vault struct {
	aead cipher.AEAD
}

// NewVault loads or creates a per-install AES-256-GCM key beside the panel state.
// The key file is deliberately separate from the JSON database so a database-only
// disclosure does not reveal node bearer tokens.
func NewVault(statePath string) (*Vault, error) {
	keyPath := os.Getenv("AMIN_PANEL_NODE_KEY_FILE")
	if keyPath == "" {
		keyPath = filepath.Join(filepath.Dir(statePath), "node-token.key")
	}
	if !filepath.IsAbs(keyPath) {
		return nil, errors.New("node credential key path must be absolute")
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0700); err != nil {
		return nil, err
	}

	key, err := os.ReadFile(keyPath)
	if errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = io.ReadFull(rand.Reader, key); err != nil {
			return nil, err
		}
		f, createErr := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(createErr, os.ErrExist) {
			key, err = os.ReadFile(keyPath)
			if err != nil {
				return nil, err
			}
		} else if createErr != nil {
			return nil, createErr
		} else {
			if _, err = f.Write(key); err == nil {
				err = f.Sync()
			}
			closeErr := f.Close()
			if err != nil {
				_ = os.Remove(keyPath)
				return nil, err
			}
			if closeErr != nil {
				return nil, closeErr
			}
		}
	} else if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("node credential key must contain exactly 32 bytes; restore the original key or re-enroll nodes")
	}
	if err := os.Chmod(keyPath, 0600); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Vault{aead: aead}, nil
}

func (v *Vault) Encrypt(plain string) (string, error) {
	if v == nil || v.aead == nil {
		return "", errors.New("node credential vault is unavailable")
	}
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := v.aead.Seal(nonce, nonce, []byte(plain), []byte("amin-panel-node-token-v1"))
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (v *Vault) Decrypt(encoded string) (string, error) {
	if v == nil || v.aead == nil {
		return "", errors.New("node credential vault is unavailable")
	}
	sealed, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(sealed) < v.aead.NonceSize()+v.aead.Overhead() {
		return "", errors.New("encrypted node credential is truncated")
	}
	nonce, ciphertext := sealed[:v.aead.NonceSize()], sealed[v.aead.NonceSize():]
	plain, err := v.aead.Open(nil, nonce, ciphertext, []byte("amin-panel-node-token-v1"))
	if err != nil {
		return "", errors.New("could not decrypt node credential; restore node-token.key")
	}
	return string(plain), nil
}
