package network

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
)

const (
	rsaKeyBits         = 1024
	sharedSecretLength = 16
)

// ErrInvalidSharedSecretLength signals that a decrypted shared secret
// does not have the expected AES-128 key size.
var ErrInvalidSharedSecretLength = errors.New("network: shared secret must be 16 bytes")

// KeyPair holds the server's RSA key used during the login encryption
// handshake. The DER-encoded public key is cached because it is sent
// verbatim to every client in the EncryptionRequest packet.
type KeyPair struct {
	private   *rsa.PrivateKey
	publicDER []byte
}

// GenerateKeyPair builds a fresh RSA-1024 key pair (the size pinned by
// the Notchian protocol) and pre-encodes its public key in PKIX DER.
func GenerateKeyPair() (*KeyPair, error) {
	private, err := rsa.GenerateKey(rand.Reader, rsaKeyBits)
	if err != nil {
		return nil, fmt.Errorf("rsa generate: %w", err)
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("encode public key: %w", err)
	}
	return &KeyPair{private: private, publicDER: publicDER}, nil
}

// PublicKeyDER returns the X.509 SubjectPublicKeyInfo encoding of the
// public key, ready to embed in EncryptionRequest. The slice is shared
// state — callers must not mutate it.
func (keyPair *KeyPair) PublicKeyDER() []byte {
	return keyPair.publicDER
}

// DecryptSharedSecret RSA-decrypts the EncryptionResponse shared secret
// payload using PKCS#1 v1.5 padding (the scheme Notchian clients use).
// The returned slice is exactly sharedSecretLength bytes.
func (keyPair *KeyPair) DecryptSharedSecret(encrypted []byte) ([]byte, error) {
	plain, err := rsa.DecryptPKCS1v15(rand.Reader, keyPair.private, encrypted)
	if err != nil {
		return nil, fmt.Errorf("rsa decrypt shared secret: %w", err)
	}
	if len(plain) != sharedSecretLength {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidSharedSecretLength, len(plain))
	}
	return plain, nil
}

// DecryptVerifyToken RSA-decrypts the verify-token half of
// EncryptionResponse. Length is whatever the server originally sent in
// EncryptionRequest, so callers compare against their stored token.
func (keyPair *KeyPair) DecryptVerifyToken(encrypted []byte) ([]byte, error) {
	plain, err := rsa.DecryptPKCS1v15(rand.Reader, keyPair.private, encrypted)
	if err != nil {
		return nil, fmt.Errorf("rsa decrypt verify token: %w", err)
	}
	return plain, nil
}

// NewCipherStreams derives the encrypt and decrypt CFB8 streams from a
// shared secret. Per the Notchian protocol the same 16-byte secret
// serves as both AES key and IV.
func NewCipherStreams(sharedSecret []byte) (encrypt, decrypt cipher.Stream, err error) {
	if len(sharedSecret) != sharedSecretLength {
		return nil, nil, fmt.Errorf("%w: got %d bytes", ErrInvalidSharedSecretLength, len(sharedSecret))
	}
	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		return nil, nil, fmt.Errorf("aes cipher: %w", err)
	}
	return NewCFB8Encrypter(block, sharedSecret), NewCFB8Decrypter(block, sharedSecret), nil
}
