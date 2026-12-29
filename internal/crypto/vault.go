package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "uterm"
	keyringUser    = "master-key"
	keyFileName    = "master.key"
)

// Vault 负责主密钥保管与凭据加解密。
type Vault struct {
	gcm cipher.AEAD
}

// Open 加载或创建主密钥，优先系统钥匙串，失败时回退到本地 0600 文件。
func Open(dataDir string) (*Vault, error) {
	// 1. 尝试从系统钥匙串读取主密钥
	// 2. 钥匙串不可用时读取或创建本地密钥文件
	// 3. 用 AES-GCM 初始化加解密器
	key, err := loadOrCreateKey(dataDir)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Vault{gcm: gcm}, nil
}

// Encrypt 加密明文，空字符串原样返回空密文。
func (v *Vault) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, v.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	out := v.gcm.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt 解密密文，空字符串原样返回。
func (v *Vault) Decrypt(cipherText string) (string, error) {
	if cipherText == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(cipherText)
	if err != nil {
		return "", err
	}
	nonceSize := v.gcm.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("密文长度无效")
	}
	plain, err := v.gcm.Open(nil, raw[:nonceSize], raw[nonceSize:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func loadOrCreateKey(dataDir string) ([]byte, error) {
	if secret, err := keyring.Get(keyringService, keyringUser); err == nil && secret != "" {
		key, decErr := base64.StdEncoding.DecodeString(secret)
		if decErr == nil && len(key) == 32 {
			return key, nil
		}
	}

	path := filepath.Join(dataDir, keyFileName)
	if raw, err := os.ReadFile(path); err == nil {
		key, decErr := base64.StdEncoding.DecodeString(string(raw))
		if decErr == nil && len(key) == 32 {
			_ = keyring.Set(keyringService, keyringUser, string(raw))
			return key, nil
		}
	}

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(key)
	if err := keyring.Set(keyringService, keyringUser, encoded); err != nil {
		if writeErr := os.WriteFile(path, []byte(encoded), 0o600); writeErr != nil {
			return nil, writeErr
		}
	} else {
		_ = os.WriteFile(path, []byte(encoded), 0o600)
	}
	return key, nil
}
