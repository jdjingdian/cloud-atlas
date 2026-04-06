package security

import (
	"encoding/hex"
	"fmt"
	"strings"
)

const MasterKeySize = 32

func ParseMasterKey(hexValue string) ([]byte, error) {
	trimmed := strings.TrimSpace(hexValue)
	if trimmed == "" {
		return nil, fmt.Errorf("master key is empty")
	}

	decoded, err := hex.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("decode master key: %w", err)
	}
	if len(decoded) != MasterKeySize {
		return nil, fmt.Errorf("master key must be %d bytes", MasterKeySize)
	}

	return decoded, nil
}
