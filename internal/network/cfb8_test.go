package network

import (
	"bytes"
	"crypto/aes"
	"encoding/hex"
	"testing"
)

func TestCFB8RoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{0xAB}, 16)
	iv := bytes.Repeat([]byte{0xCD}, 16)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	plaintext := []byte("the quick brown fox jumps over the lazy dog")

	ciphertext := make([]byte, len(plaintext))
	NewCFB8Encrypter(block, iv).XORKeyStream(ciphertext, plaintext)
	if bytes.Equal(plaintext, ciphertext) {
		t.Fatalf("ciphertext equals plaintext: cipher is a no-op")
	}

	decrypted := make([]byte, len(plaintext))
	NewCFB8Decrypter(block, iv).XORKeyStream(decrypted, ciphertext)
	if !bytes.Equal(plaintext, decrypted) {
		t.Fatalf("roundtrip mismatch:\n want %q\n  got %q", plaintext, decrypted)
	}
}

// TestCFB8NISTVector checks the encrypter against NIST SP 800-38A
// Appendix F.3.13 (CFB8-AES128.Encrypt) — an external KAT that fails
// loudly if the feedback path or shift direction is wrong.
func TestCFB8NISTVector(t *testing.T) {
	key, err := hex.DecodeString("2b7e151628aed2a6abf7158809cf4f3c")
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	iv, err := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	if err != nil {
		t.Fatalf("decode iv: %v", err)
	}
	plaintext, err := hex.DecodeString("6bc1bee22e409f96e93d7e117393172aae2d")
	if err != nil {
		t.Fatalf("decode plaintext: %v", err)
	}
	expected, err := hex.DecodeString("3b79424c9c0dd436bace9e0ed4586a4f32b9")
	if err != nil {
		t.Fatalf("decode expected: %v", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	actual := make([]byte, len(plaintext))
	NewCFB8Encrypter(block, iv).XORKeyStream(actual, plaintext)

	if !bytes.Equal(expected, actual) {
		t.Fatalf("NIST CFB8-AES128 mismatch:\n want %x\n  got %x", expected, actual)
	}
}

func TestCFB8Continuity(t *testing.T) {
	key := bytes.Repeat([]byte{0x55}, 16)
	iv := bytes.Repeat([]byte{0xAA}, 16)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	plaintext := []byte("0123456789abcdef0123456789abcdef!")

	onePass := make([]byte, len(plaintext))
	NewCFB8Encrypter(block, iv).XORKeyStream(onePass, plaintext)

	twoPass := make([]byte, len(plaintext))
	encrypter := NewCFB8Encrypter(block, iv)
	split := 7
	encrypter.XORKeyStream(twoPass[:split], plaintext[:split])
	encrypter.XORKeyStream(twoPass[split:], plaintext[split:])

	if !bytes.Equal(onePass, twoPass) {
		t.Fatalf("split call mismatch:\n  one-shot %x\n  split    %x", onePass, twoPass)
	}
}

func TestCFB8InPlace(t *testing.T) {
	key := bytes.Repeat([]byte{0x01}, 16)
	iv := bytes.Repeat([]byte{0x02}, 16)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	plaintext := []byte("hello, in-place encryption!")
	buffer := append([]byte(nil), plaintext...)

	NewCFB8Encrypter(block, iv).XORKeyStream(buffer, buffer)
	if bytes.Equal(plaintext, buffer) {
		t.Fatalf("in-place encrypt produced identical bytes")
	}
	NewCFB8Decrypter(block, iv).XORKeyStream(buffer, buffer)
	if !bytes.Equal(plaintext, buffer) {
		t.Fatalf("in-place roundtrip mismatch:\n want %q\n  got %q", plaintext, buffer)
	}
}

// TestCFB8MojangSetup mirrors the Minecraft Java protocol: AES-128
// with the shared secret used as both key and IV.
func TestCFB8MojangSetup(t *testing.T) {
	sharedSecret := bytes.Repeat([]byte{0x77}, 16)
	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	encrypter := NewCFB8Encrypter(block, sharedSecret)
	decrypter := NewCFB8Decrypter(block, sharedSecret)

	payload := []byte("LoginSuccess uuid=00000000-0000-0000-0000-000000000001 username=Steve")

	encrypted := make([]byte, len(payload))
	encrypter.XORKeyStream(encrypted, payload)
	decrypted := make([]byte, len(payload))
	decrypter.XORKeyStream(decrypted, encrypted)

	if !bytes.Equal(payload, decrypted) {
		t.Fatalf("mojang-style roundtrip mismatch")
	}
}

func TestCFB8WrongIVPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatalf("expected panic on mismatched IV length")
		}
	}()
	key := bytes.Repeat([]byte{0x00}, 16)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	NewCFB8Encrypter(block, []byte{1, 2, 3})
}
