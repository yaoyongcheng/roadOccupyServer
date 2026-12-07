package svc

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// CredentialCipher 外部系统凭据的对称加密（AES-128-GCM），密文格式与 Java 侧完全一致：
// v1:Base64(12 字节 IV || 密文 || 16 字节 GCM Tag)。
// 密钥派生也一致（base64: 前缀取 16 字节原始密钥，否则 SHA-256 截前 16 字节），
// 因此 Java 已落库的密文可以直接被本服务解开，反之亦然。
type CredentialCipher struct {
	key []byte
}

const (
	cipherPrefix = "v1:"
	ivBytes      = 12
	keyBytes     = 16
)

func NewCredentialCipher(rawKey string) (*CredentialCipher, error) {
	if strings.TrimSpace(rawKey) == "" {
		return nil, errors.New("app.integration.enc-key 未配置，外部凭据无法加解密")
	}
	value := strings.TrimSpace(rawKey)
	if strings.HasPrefix(value, "base64:") {
		decoded, err := base64.StdEncoding.DecodeString(value[len("base64:"):])
		if err != nil {
			return nil, err
		}
		if len(decoded) != keyBytes {
			return nil, errors.New("app.integration.enc-key 的 base64 值必须是 16 字节")
		}
		return &CredentialCipher{key: decoded}, nil
	}
	digest := sha256.Sum256([]byte(value))
	return &CredentialCipher{key: digest[:keyBytes]}, nil
}

func (c *CredentialCipher) Encrypt(plain string) (string, error) {
	if plain == "" {
		return "", errors.New("待加密内容不能为空")
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, ivBytes)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, []byte(plain), nil)
	out := make([]byte, 0, ivBytes+len(sealed))
	out = append(out, iv...)
	out = append(out, sealed...)
	return cipherPrefix + base64.StdEncoding.EncodeToString(out), nil
}

func (c *CredentialCipher) Decrypt(payload string) (string, error) {
	if !strings.HasPrefix(payload, cipherPrefix) {
		return "", errors.New("凭据密文格式不受支持")
	}
	raw, err := base64.StdEncoding.DecodeString(payload[len(cipherPrefix):])
	if err != nil {
		return "", err
	}
	if len(raw) <= ivBytes {
		return "", errors.New("凭据密文长度异常")
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, raw[:ivBytes], raw[ivBytes:], nil)
	if err != nil {
		return "", errors.New("凭据解密失败，请检查加密密钥是否变更")
	}
	return string(plain), nil
}

// Mask 保留首尾各 2 位，中间用 * 代替。
func Mask(plain string) string {
	if plain == "" {
		return ""
	}
	runes := []rune(plain)
	if len(runes) <= 4 {
		return "****"
	}
	return string(runes[:2]) + "****" + string(runes[len(runes)-2:])
}
