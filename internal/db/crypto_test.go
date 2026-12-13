package db

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptSecretAuthenticatesUserAndCiphertext(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	encoded, err := EncryptSecret(key, "provider-token", "user-123")
	if err != nil {
		t.Fatalf("EncryptSecret() error = %v", err)
	}

	got, err := DecryptSecret(key, encoded, "user-123")
	if err != nil || got != "provider-token" {
		t.Fatalf("DecryptSecret() = %q, %v; want provider-token", got, err)
	}
	if _, err := DecryptSecret(key, encoded, "user-456"); err == nil {
		t.Fatal("DecryptSecret() accepted ciphertext authenticated for another user")
	}

	parts := strings.Split(encoded, ":")
	ciphertext, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode ciphertext: %v", err)
	}
	ciphertext[0] ^= 0xff
	parts[2] = base64.RawURLEncoding.EncodeToString(ciphertext)
	if _, err := DecryptSecret(key, strings.Join(parts, ":"), "user-123"); err == nil {
		t.Fatal("DecryptSecret() accepted tampered ciphertext")
	}
}

func TestResolveEncryptionKeyPersistsPrivateKeyFile(t *testing.T) {
	dataDir := t.TempDir()

	first, source, err := ResolveEncryptionKey("", dataDir)
	if err != nil {
		t.Fatalf("ResolveEncryptionKey() first call error = %v", err)
	}
	if source != "generated" || len(first) != 32 {
		t.Fatalf("first call source/key length = %q/%d; want generated/32", source, len(first))
	}

	info, err := os.Stat(filepath.Join(dataDir, ".encryption_key"))
	if err != nil {
		t.Fatalf("stat encryption key: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("encryption key permissions = %04o; want 0600", got)
	}

	second, source, err := ResolveEncryptionKey("", dataDir)
	if err != nil {
		t.Fatalf("ResolveEncryptionKey() second call error = %v", err)
	}
	if source != "file" || !bytes.Equal(first, second) {
		t.Fatalf("second call source/key = %q/%x; want file and the original key", source, second)
	}
}

func TestPasswordHashUsesSaltAndVerifiesPassword(t *testing.T) {
	first, err := HashPassword("a-strong-password")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	second, err := HashPassword("a-strong-password")
	if err != nil {
		t.Fatalf("HashPassword() second call error = %v", err)
	}
	if first == second {
		t.Fatal("HashPassword() produced the same salted hash twice")
	}
	if !VerifyPassword("a-strong-password", first) {
		t.Fatal("VerifyPassword() rejected the correct password")
	}
	if VerifyPassword("wrong-password", first) {
		t.Fatal("VerifyPassword() accepted the wrong password")
	}
	if VerifyPassword("a-strong-password", "invalid") {
		t.Fatal("VerifyPassword() accepted a malformed hash")
	}
}
