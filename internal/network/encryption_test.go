package network

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

func TestKeyPairGeneration(t *testing.T) {
	keyPair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	if keyPair.private == nil {
		t.Fatal("private key is nil")
	}
	if got := keyPair.private.N.BitLen(); got != rsaKeyBits {
		t.Fatalf("modulus bit length: got %d, want %d", got, rsaKeyBits)
	}
	if len(keyPair.PublicKeyDER()) == 0 {
		t.Fatal("public key DER is empty")
	}
}

func TestPublicKeyDERReparses(t *testing.T) {
	keyPair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	parsed, err := x509.ParsePKIXPublicKey(keyPair.PublicKeyDER())
	if err != nil {
		t.Fatalf("ParsePKIXPublicKey: %v", err)
	}
	rsaParsed, ok := parsed.(*rsa.PublicKey)
	if !ok {
		t.Fatalf("parsed key is %T, want *rsa.PublicKey", parsed)
	}
	if rsaParsed.N.Cmp(keyPair.private.N) != 0 {
		t.Fatal("modulus mismatch after DER round-trip")
	}
	if rsaParsed.E != keyPair.private.E {
		t.Fatalf("exponent mismatch: got %d, want %d", rsaParsed.E, keyPair.private.E)
	}
}

func TestKeyPairDecryptSharedSecret(t *testing.T) {
	keyPair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	secret := bytes.Repeat([]byte{0x99}, sharedSecretLength)
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, &keyPair.private.PublicKey, secret)
	if err != nil {
		t.Fatalf("EncryptPKCS1v15: %v", err)
	}
	decrypted, err := keyPair.DecryptSharedSecret(encrypted)
	if err != nil {
		t.Fatalf("DecryptSharedSecret: %v", err)
	}
	if !bytes.Equal(secret, decrypted) {
		t.Fatalf("shared secret mismatch:\n want %x\n  got %x", secret, decrypted)
	}
}

func TestKeyPairDecryptSharedSecretRejectsWrongLength(t *testing.T) {
	keyPair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	wrongLength := bytes.Repeat([]byte{0x01}, 12)
	encrypted, err := rsa.EncryptPKCS1v15(rand.Reader, &keyPair.private.PublicKey, wrongLength)
	if err != nil {
		t.Fatalf("EncryptPKCS1v15: %v", err)
	}
	if _, err := keyPair.DecryptSharedSecret(encrypted); !errors.Is(err, ErrInvalidSharedSecretLength) {
		t.Fatalf("expected ErrInvalidSharedSecretLength, got %v", err)
	}
}

func TestNewCipherStreamsRejectsBadSecretLength(t *testing.T) {
	if _, _, err := NewCipherStreams(make([]byte, 8)); !errors.Is(err, ErrInvalidSharedSecretLength) {
		t.Fatalf("expected ErrInvalidSharedSecretLength, got %v", err)
	}
}

func TestConnectionEnableEncryptionDoubleCallFails(t *testing.T) {
	conn := newConnection(context.Background(), nopConn{})
	secret := bytes.Repeat([]byte{0x42}, sharedSecretLength)
	if err := conn.EnableEncryption(secret); err != nil {
		t.Fatalf("first EnableEncryption: %v", err)
	}
	if err := conn.EnableEncryption(secret); !errors.Is(err, ErrEncryptionAlreadyEnabled) {
		t.Fatalf("expected ErrEncryptionAlreadyEnabled, got %v", err)
	}
}

func TestConnectionEnableEncryptionRejectsBadSecret(t *testing.T) {
	conn := newConnection(context.Background(), nopConn{})
	err := conn.EnableEncryption(make([]byte, 8))
	if !errors.Is(err, ErrInvalidSharedSecretLength) {
		t.Fatalf("expected ErrInvalidSharedSecretLength, got %v", err)
	}
	if conn.encryptionEnabled.Load() {
		t.Fatal("encryptionEnabled flag should be reset after a failed enable")
	}
}

// TestConnectionEnableEncryptionPipeRoundTrip wires a Connection up to
// the server side of a net.Pipe, enables encryption, then drives a
// bidirectional encrypted frame exchange using a hand-rolled CFB8
// stream on the client end.
func TestConnectionEnableEncryptionPipeRoundTrip(t *testing.T) {
	sharedSecret := bytes.Repeat([]byte{0x42}, sharedSecretLength)
	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	clientEncrypter := NewCFB8Encrypter(block, sharedSecret)
	clientDecrypter := NewCFB8Decrypter(block, sharedSecret)

	serverConn, clientConn := net.Pipe()
	server := newConnection(t.Context(), serverConn)
	if err := server.EnableEncryption(sharedSecret); err != nil {
		t.Fatalf("server EnableEncryption: %v", err)
	}

	received := make(chan capturedPacket, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	go server.run(captureDispatcher{received: received}, &wg)
	defer func() {
		_ = clientConn.Close()
		server.Close()
		wg.Wait()
	}()

	inboundBody := []byte{0xAA, 0xBB, 0xCC}
	inboundID := int32(0x42)
	inboundFrame := buildTestFrame(inboundID, inboundBody)
	encryptedInbound := make([]byte, len(inboundFrame))
	clientEncrypter.XORKeyStream(encryptedInbound, inboundFrame)
	if _, err := clientConn.Write(encryptedInbound); err != nil {
		t.Fatalf("client write: %v", err)
	}

	select {
	case got := <-received:
		if got.packetID != inboundID {
			t.Fatalf("inbound packet id: got %d, want %d", got.packetID, inboundID)
		}
		if !bytes.Equal(got.body, inboundBody) {
			t.Fatalf("inbound body:\n want %x\n  got %x", inboundBody, got.body)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for server dispatch")
	}

	outboundBody := []byte{0x11, 0x22, 0x33, 0x44}
	outboundID := int32(0x07)
	expectedFrame := buildTestFrame(outboundID, outboundBody)
	server.SendPacket(outboundID, outboundBody)

	encryptedOutbound := make([]byte, len(expectedFrame))
	if _, err := io.ReadFull(clientConn, encryptedOutbound); err != nil {
		t.Fatalf("client read: %v", err)
	}
	decryptedOutbound := make([]byte, len(encryptedOutbound))
	clientDecrypter.XORKeyStream(decryptedOutbound, encryptedOutbound)
	if !bytes.Equal(decryptedOutbound, expectedFrame) {
		t.Fatalf("outbound frame mismatch:\n want %x\n  got %x", expectedFrame, decryptedOutbound)
	}
}

type capturedPacket struct {
	packetID int32
	body     []byte
}

type captureDispatcher struct {
	received chan<- capturedPacket
}

func (dispatcher captureDispatcher) Dispatch(_ *Connection, packetID int32, body []byte) error {
	bodyCopy := append([]byte(nil), body...)
	dispatcher.received <- capturedPacket{packetID: packetID, body: bodyCopy}
	return nil
}

func buildTestFrame(packetID int32, body []byte) []byte {
	inner := codec.NewWriterSize(len(body) + 8)
	inner.VarInt(packetID)
	inner.AppendBytes(body)
	payload := inner.Bytes()

	var lengthBuf [maxVarIntBytes]byte
	written := putStreamVarInt(lengthBuf[:], int32(len(payload)))
	frame := make([]byte, written+len(payload))
	copy(frame, lengthBuf[:written])
	copy(frame[written:], payload)
	return frame
}

type nopConn struct{}

func (nopConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (nopConn) Write(p []byte) (int, error)      { return len(p), nil }
func (nopConn) Close() error                     { return nil }
func (nopConn) LocalAddr() net.Addr              { return nopAddr{} }
func (nopConn) RemoteAddr() net.Addr             { return nopAddr{} }
func (nopConn) SetDeadline(time.Time) error      { return nil }
func (nopConn) SetReadDeadline(time.Time) error  { return nil }
func (nopConn) SetWriteDeadline(time.Time) error { return nil }

type nopAddr struct{}

func (nopAddr) Network() string { return "nop" }
func (nopAddr) String() string  { return "nop" }
