package db

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/scrypt"
)

const (
	scryptN      = 16384
	scryptR      = 8
	scryptP      = 1
	scryptKeyLen = 32
)

// ResolveEncryptionKey derives or loads a 32-byte AES-256 master key.
// If envKey is empty and dataDir is set, it reads or creates dataDir/.encryption_key with 0600 permissions.
func ResolveEncryptionKey(envKey, dataDir string) ([]byte, string, error) {
	trimmed := strings.TrimSpace(envKey)
	if trimmed != "" {
		key, err := parseMasterKey(trimmed)
		if err != nil {
			return nil, "", err
		}
		return key, "env", nil
	}

	if dataDir == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return nil, "", fmt.Errorf("generate ephemeral encryption key: %w", err)
		}
		return buf, "ephemeral", nil
	}

	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, "", fmt.Errorf("create dataDir %s: %w", dataDir, err)
	}
	keyPath := filepath.Join(dataDir, ".encryption_key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		key, parseErr := parseMasterKey(strings.TrimSpace(string(raw)))
		if parseErr != nil {
			return nil, "", fmt.Errorf("invalid key in %s: %w", keyPath, parseErr)
		}
		return key, "file", nil
	}

	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, "", fmt.Errorf("generate encryption key: %w", err)
	}
	hexStr := hex.EncodeToString(buf)
	if err := os.WriteFile(keyPath, []byte(hexStr+"\n"), 0o600); err != nil {
		return nil, "", fmt.Errorf("write encryption key %s: %w", keyPath, err)
	}
	return buf, "generated", nil
}

func parseMasterKey(raw string) ([]byte, error) {
	if len(raw) == 64 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 32 {
			return decoded, nil
		}
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil && len(decoded) == 32 {
		return decoded, nil
	}
	if len(raw) >= 16 {
		sum := sha256.Sum256([]byte(raw))
		return sum[:], nil
	}
	return nil, errors.New("APP_ENCRYPTION_KEY must be 32-byte hex (64 chars), 32-byte base64, or a passphrase >= 16 chars")
}

// EncryptSecret encrypts plaintext with AES-256-GCM and optional AAD (e.g. userId).
func EncryptSecret(key []byte, plaintext, aad string) (string, error) {
	if len(key) != 32 {
		return "", errors.New("encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("aes gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("gcm nonce: %w", err)
	}
	var aadBytes []byte
	if aad != "" {
		aadBytes = []byte(aad)
	}
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), aadBytes)
	return fmt.Sprintf("v1:%s:%s", base64.RawURLEncoding.EncodeToString(nonce), base64.RawURLEncoding.EncodeToString(sealed)), nil
}

// DecryptSecret decrypts an AES-256-GCM payload produced by EncryptSecret.
func DecryptSecret(key []byte, encoded, aad string) (string, error) {
	if len(key) != 32 {
		return "", errors.New("encryption key must be 32 bytes")
	}
	parts := strings.Split(encoded, ":")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", errors.New("invalid encrypted secret format")
	}
	nonce, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("decode nonce: %w", err)
	}
	ciphertext, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", fmt.Errorf("decode ciphertext: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("aes gcm: %w", err)
	}
	var aadBytes []byte
	if aad != "" {
		aadBytes = []byte(aad)
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, aadBytes)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}
	return string(plain), nil
}

// EncryptJSON marshals v to JSON and encrypts it with AES-256-GCM.
func EncryptJSON(key []byte, v any, aad string) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("marshal secret json: %w", err)
	}
	return EncryptSecret(key, string(raw), aad)
}

// DecryptJSON decrypts and unmarshals an AES-256-GCM JSON payload.
func DecryptJSON(key []byte, encoded, aad string, out any) error {
	plain, err := DecryptSecret(key, encoded, aad)
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(plain), out)
}

// HashPassword hashes a plaintext password with random 16-byte salt using scrypt.
func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	dk, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, scryptKeyLen)
	if err != nil {
		return "", fmt.Errorf("scrypt hash: %w", err)
	}
	return fmt.Sprintf("scrypt:%s:%s", hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

// VerifyPassword checks plaintext password against a stored scrypt hash in constant time.
func VerifyPassword(password, stored string) bool {
	parts := strings.Split(stored, ":")
	if len(parts) != 3 || parts[0] != "scrypt" {
		return false
	}
	salt, err := hex.DecodeString(parts[1])
	if err != nil {
		return false
	}
	expected, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	dk, err := scrypt.Key([]byte(password), salt, scryptN, scryptR, scryptP, len(expected))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(dk, expected) == 1
}

// GenerateID creates a prefixed random identifier (e.g. usr_..., ast_...).
func GenerateID(prefix string) string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	if prefix == "" {
		return hex.EncodeToString(b)
	}
	return prefix + "_" + hex.EncodeToString(b)
}

// GenerateToken produces a high-entropy URL-safe random token.
func GenerateToken(byteLen int) string {
	if byteLen < 16 {
		byteLen = 32
	}
	b := make([]byte, byteLen)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// HashToken computes hex SHA-256 of a raw session/bind token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// MaskSecret masks sensitive strings while keeping minimal prefix/suffix context.
func MaskSecret(val string) string {
	val = strings.TrimSpace(val)
	if val == "" {
		return ""
	}
	if len(val) <= 8 {
		return "••••••••"
	}
	return val[:4] + "****" + val[len(val)-4:]
}

var sensitiveFieldSubstrings = []string{
	"token", "secret", "password", "pass", "key", "auth", "webhookurl", "url",
}

// RedactMap masks sensitive string fields in a configuration map before returning via API.
func RedactMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		lower := strings.ToLower(k)
		isSensitive := false
		for _, sub := range sensitiveFieldSubstrings {
			if strings.Contains(lower, sub) && lower != "baseurl" && lower != "serverurl" {
				isSensitive = true
				break
			}
		}
		if s, ok := v.(string); ok && isSensitive {
			out[k] = MaskSecret(s)
		} else {
			out[k] = v
		}
	}
	return out
}
