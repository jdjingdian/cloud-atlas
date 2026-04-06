package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const (
	saltLength       = 16
	derivationRounds = 5000
)

func HashPassword(password string) (string, error) {
	if strings.TrimSpace(password) == "" {
		return "", errors.New("password is empty")
	}

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("read random salt: %w", err)
	}

	hash := derive(password, salt)
	return fmt.Sprintf("v1$%s$%s", hex.EncodeToString(salt), hex.EncodeToString(hash)), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 3 || parts[0] != "v1" {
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

	computed := derive(password, salt)
	if len(expected) != len(computed) {
		return false
	}

	return subtle.ConstantTimeCompare(expected, computed) == 1
}

func derive(password string, salt []byte) []byte {
	current := sha256.Sum256(append([]byte(password), salt...))
	for i := 1; i < derivationRounds; i++ {
		data := append(append([]byte{}, current[:]...), []byte(password)...)
		data = append(data, salt...)
		current = sha256.Sum256(data)
	}
	return current[:]
}
