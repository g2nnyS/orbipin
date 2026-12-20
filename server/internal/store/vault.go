package store

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"strings"
)

// Vault binds each ciphertext to its account and credential name. The key is
// provided by the service manager, never stored with the database.
type Vault struct{ aead cipher.AEAD }

func NewVault(key []byte) (*Vault, error) {
	if len(key) != 32 {
		return nil, errors.New("vault requires a 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Vault{aead: aead}, nil
}

const vaultPrefix = "v1."

func (v *Vault) seal(workspace, name, value string) string {
	data := v.aead.Seal(nil, nil, []byte(value), []byte(workspace+"\x00"+name))
	return vaultPrefix + base64.RawStdEncoding.EncodeToString(data)
}

func (v *Vault) open(workspace, name, value string) (string, error) {
	encoded, ok := strings.CutPrefix(value, vaultPrefix)
	if !ok {
		return "", errors.New("unknown credential format")
	}
	data, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid credential format")
	}
	clear, err := v.aead.Open(nil, nil, data, []byte(workspace+"\x00"+name))
	if err != nil {
		return "", errors.New("credential failed authentication")
	}
	return string(clear), nil
}
