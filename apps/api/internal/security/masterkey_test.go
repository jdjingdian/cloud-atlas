package security

import "testing"

func TestParseMasterKey(t *testing.T) {
	valid := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

	key, err := ParseMasterKey(valid)
	if err != nil {
		t.Fatalf("ParseMasterKey returned error: %v", err)
	}
	if len(key) != MasterKeySize {
		t.Fatalf("expected key length %d, got %d", MasterKeySize, len(key))
	}
}

func TestParseMasterKeyInvalidLength(t *testing.T) {
	_, err := ParseMasterKey("0011")
	if err == nil {
		t.Fatal("expected invalid length error")
	}
}
