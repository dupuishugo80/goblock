package login_test

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/dupuishugo80/goblock/internal/auth"
	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/handshake"
	"github.com/dupuishugo80/goblock/internal/protocol/login"
	loginclient "github.com/dupuishugo80/goblock/internal/protocol/login/clientbound"
	loginserver "github.com/dupuishugo80/goblock/internal/protocol/login/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

type stubAuth struct {
	profile *auth.MojangProfile
	err     error

	mu          sync.Mutex
	lastUser    string
	lastHash    string
	invocations int
}

func (stub *stubAuth) HasJoined(_ context.Context, username, serverHash string) (*auth.MojangProfile, error) {
	stub.mu.Lock()
	stub.lastUser = username
	stub.lastHash = serverHash
	stub.invocations++
	stub.mu.Unlock()
	if stub.err != nil {
		return nil, stub.err
	}
	return stub.profile, nil
}

// TestLoginFullFlow drives the entire login handshake against a real
// network.Listener, verifying every payload on the wire and the final
// state transition into Configuration.
func TestLoginFullFlow(t *testing.T) {
	keyPair, err := network.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}

	expectedProfile := &auth.MojangProfile{
		UUID: codec.UUID{
			0xDE, 0xAD, 0xBE, 0xEF, 0xCA, 0xFE, 0xBA, 0xBE,
			0x12, 0x34, 0x56, 0x78, 0x9A, 0xBC, 0xDE, 0xF0,
		},
		Name: "Notch",
		Properties: []auth.ProfileProperty{
			{Name: "textures", Value: "base64-payload", Signature: "sig-blob"},
		},
	}
	stub := &stubAuth{profile: expectedProfile}
	threshold := int32(64)

	goblockServer, cleanup := startTestServer(t, keyPair, stub, threshold)
	defer cleanup()

	netConn, err := net.Dial("tcp", goblockServer.LocalAddr())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = netConn.Close() }()
	if err := netConn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	if err := writeFrame(netConn, encodeHandshake(767, "127.0.0.1", 25565, 2)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	loginStart := loginserver.LoginStart{Username: "Notch", PlayerUUID: expectedProfile.UUID}
	if err := writePacket(netConn, &loginStart); err != nil {
		t.Fatalf("write LoginStart: %v", err)
	}

	encReqFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read EncryptionRequest: %v", err)
	}
	var encReq loginclient.EncryptionBegin
	if err := decodePacket(encReqFrame, 0x01, &encReq); err != nil {
		t.Fatalf("decode EncryptionRequest: %v", err)
	}
	if encReq.ServerId != "" {
		t.Errorf("server id: got %q, want empty", encReq.ServerId)
	}
	if !bytes.Equal(encReq.PublicKey, keyPair.PublicKeyDER()) {
		t.Errorf("public key on wire differs from server's key pair")
	}
	if !encReq.ShouldAuthenticate {
		t.Error("ShouldAuthenticate should be true")
	}
	if len(encReq.VerifyToken) == 0 {
		t.Error("VerifyToken empty")
	}

	parsedKey, err := x509.ParsePKIXPublicKey(encReq.PublicKey)
	if err != nil {
		t.Fatalf("ParsePKIXPublicKey: %v", err)
	}
	rsaKey, ok := parsedKey.(*rsa.PublicKey)
	if !ok {
		t.Fatalf("public key is %T, want *rsa.PublicKey", parsedKey)
	}

	sharedSecret := bytes.Repeat([]byte{0x42}, 16)
	encryptedSecret, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, sharedSecret)
	if err != nil {
		t.Fatalf("encrypt shared secret: %v", err)
	}
	encryptedToken, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, encReq.VerifyToken)
	if err != nil {
		t.Fatalf("encrypt verify token: %v", err)
	}

	encResp := loginserver.EncryptionBegin{
		SharedSecret: encryptedSecret,
		VerifyToken:  encryptedToken,
	}
	if err := writePacket(netConn, &encResp); err != nil {
		t.Fatalf("write EncryptionResponse: %v", err)
	}

	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	encryptedReader := cipher.StreamReader{S: network.NewCFB8Decrypter(block, sharedSecret), R: netConn}
	encryptedWriter := cipher.StreamWriter{S: network.NewCFB8Encrypter(block, sharedSecret), W: netConn}

	setComprFrame, err := readFrame(encryptedReader)
	if err != nil {
		t.Fatalf("read SetCompression: %v", err)
	}
	var setCompr loginclient.Compress
	if err := decodePacket(setComprFrame, 0x03, &setCompr); err != nil {
		t.Fatalf("decode SetCompression: %v", err)
	}
	if setCompr.Threshold != threshold {
		t.Errorf("threshold: got %d, want %d", setCompr.Threshold, threshold)
	}

	successFrame, err := readCompressedFrame(encryptedReader)
	if err != nil {
		t.Fatalf("read LoginSuccess: %v", err)
	}
	var success loginclient.Success
	if err := decodePacket(successFrame, 0x02, &success); err != nil {
		t.Fatalf("decode LoginSuccess: %v", err)
	}
	if success.Username != expectedProfile.Name {
		t.Errorf("username: got %q, want %q", success.Username, expectedProfile.Name)
	}
	if !bytes.Equal(success.UUID[:], expectedProfile.UUID[:]) {
		t.Errorf("uuid: got %x, want %x", success.UUID, expectedProfile.UUID)
	}
	if len(success.Properties) != 1 {
		t.Fatalf("properties count: got %d, want 1", len(success.Properties))
	}
	successProperty := success.Properties[0]
	if successProperty.Name != "textures" || successProperty.Value != "base64-payload" {
		t.Errorf("property mismatch: %+v", successProperty)
	}
	if successProperty.Signature == nil || *successProperty.Signature != "sig-blob" {
		t.Error("signature missing or wrong")
	}

	if err := writeCompressedPacket(encryptedWriter, &loginserver.LoginAcknowledged{}, threshold); err != nil {
		t.Fatalf("write LoginAcknowledged: %v", err)
	}

	stub.mu.Lock()
	if stub.lastUser != "Notch" {
		t.Errorf("auth.lastUser: got %q, want Notch", stub.lastUser)
	}
	expectedHash := auth.NotchHash("", sharedSecret, keyPair.PublicKeyDER())
	if stub.lastHash != expectedHash {
		t.Errorf("auth.lastHash: got %q, want %q", stub.lastHash, expectedHash)
	}
	if stub.invocations != 1 {
		t.Errorf("auth invocations: got %d, want 1", stub.invocations)
	}
	stub.mu.Unlock()
}

// TestLoginVerifyTokenMismatch ships a deliberately broken verify
// token with EncryptionResponse and asserts the connection is dropped
// rather than transitioning to encrypted mode.
func TestLoginVerifyTokenMismatch(t *testing.T) {
	keyPair, err := network.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	stub := &stubAuth{profile: &auth.MojangProfile{Name: "x"}}
	goblockServer, cleanup := startTestServer(t, keyPair, stub, login.CompressionDisabled)
	defer cleanup()

	netConn, err := net.Dial("tcp", goblockServer.LocalAddr())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = netConn.Close() }()
	if err := netConn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	if err := writeFrame(netConn, encodeHandshake(767, "127.0.0.1", 25565, 2)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	if err := writePacket(netConn, &loginserver.LoginStart{Username: "Notch"}); err != nil {
		t.Fatalf("write LoginStart: %v", err)
	}

	encReqFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read EncryptionRequest: %v", err)
	}
	var encReq loginclient.EncryptionBegin
	if err := decodePacket(encReqFrame, 0x01, &encReq); err != nil {
		t.Fatalf("decode EncryptionRequest: %v", err)
	}

	parsedKey, err := x509.ParsePKIXPublicKey(encReq.PublicKey)
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}
	rsaKey := parsedKey.(*rsa.PublicKey)

	sharedSecret := bytes.Repeat([]byte{0x42}, 16)
	encryptedSecret, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, sharedSecret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	corruptedToken := make([]byte, len(encReq.VerifyToken))
	for index := range corruptedToken {
		corruptedToken[index] = encReq.VerifyToken[index] ^ 0xFF
	}
	encryptedCorrupt, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, corruptedToken)
	if err != nil {
		t.Fatalf("encrypt corrupt token: %v", err)
	}
	if err := writePacket(netConn, &loginserver.EncryptionBegin{SharedSecret: encryptedSecret, VerifyToken: encryptedCorrupt}); err != nil {
		t.Fatalf("write encryption response: %v", err)
	}

	if _, err := readFrame(netConn); err == nil {
		t.Fatal("expected EOF / read error after server rejected token; got frame")
	}

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.invocations != 0 {
		t.Errorf("auth should not be invoked on token mismatch, got %d invocations", stub.invocations)
	}
}

// TestLoginAuthFailureSendsDisconnect makes the mock auth return an
// error and asserts the server emits a Disconnect packet (encrypted)
// before closing.
func TestLoginAuthFailureSendsDisconnect(t *testing.T) {
	keyPair, err := network.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	stub := &stubAuth{err: auth.ErrAuthFailed}
	goblockServer, cleanup := startTestServer(t, keyPair, stub, login.CompressionDisabled)
	defer cleanup()

	netConn, err := net.Dial("tcp", goblockServer.LocalAddr())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = netConn.Close() }()
	if err := netConn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	if err := writeFrame(netConn, encodeHandshake(767, "127.0.0.1", 25565, 2)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	if err := writePacket(netConn, &loginserver.LoginStart{Username: "Notch"}); err != nil {
		t.Fatalf("write LoginStart: %v", err)
	}

	encReqFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read EncryptionRequest: %v", err)
	}
	var encReq loginclient.EncryptionBegin
	if err := decodePacket(encReqFrame, 0x01, &encReq); err != nil {
		t.Fatalf("decode EncryptionRequest: %v", err)
	}

	parsedKey, err := x509.ParsePKIXPublicKey(encReq.PublicKey)
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}
	rsaKey := parsedKey.(*rsa.PublicKey)

	sharedSecret := bytes.Repeat([]byte{0x77}, 16)
	encryptedSecret, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, sharedSecret)
	if err != nil {
		t.Fatalf("encrypt secret: %v", err)
	}
	encryptedToken, err := rsa.EncryptPKCS1v15(rand.Reader, rsaKey, encReq.VerifyToken)
	if err != nil {
		t.Fatalf("encrypt token: %v", err)
	}
	if err := writePacket(netConn, &loginserver.EncryptionBegin{SharedSecret: encryptedSecret, VerifyToken: encryptedToken}); err != nil {
		t.Fatalf("write encryption response: %v", err)
	}

	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		t.Fatalf("aes cipher: %v", err)
	}
	encryptedReader := cipher.StreamReader{S: network.NewCFB8Decrypter(block, sharedSecret), R: netConn}

	disconnectFrame, err := readFrame(encryptedReader)
	if err != nil {
		t.Fatalf("read Disconnect: %v", err)
	}
	var disconnect loginclient.Disconnect
	if err := decodePacket(disconnectFrame, 0x00, &disconnect); err != nil {
		t.Fatalf("decode Disconnect: %v", err)
	}
	if disconnect.Reason == "" {
		t.Error("disconnect reason should not be empty")
	}
}

func startTestServer(t *testing.T, keyPair *network.KeyPair, authClient auth.AuthClient, threshold int32) (*server.Server, func()) {
	t.Helper()
	parentCtx, cancelParent := context.WithTimeout(context.Background(), 10*time.Second)

	config := server.DefaultConfig()
	config.Address = "127.0.0.1:0"
	config.DisplayName = "GoBlock login test"

	goblockServer, err := server.New(parentCtx, config)
	if err != nil {
		cancelParent()
		t.Fatalf("server.New: %v", err)
	}
	handshake.Register(goblockServer)
	loginService := login.New(keyPair, authClient, threshold, nil)
	loginService.Register(goblockServer)

	serveErr := make(chan error, 1)
	go func() { serveErr <- goblockServer.Serve() }()

	cleanup := func() {
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelShutdown()
		if err := goblockServer.Shutdown(shutdownCtx); err != nil {
			t.Logf("Shutdown: %v", err)
		}
		if err := <-serveErr; err != nil && !errors.Is(err, net.ErrClosed) {
			t.Logf("Serve returned: %v", err)
		}
		cancelParent()
	}
	return goblockServer, cleanup
}

type packetEncoder interface {
	PacketID() int32
	Encode(*codec.Writer)
}

type packetDecoder interface {
	Decode(*codec.Reader) error
}

func writePacket(writer io.Writer, packet packetEncoder) error {
	body := codec.NewWriter()
	packet.Encode(body)

	frame := codec.NewWriter()
	frame.VarInt(packet.PacketID())
	frame.AppendBytes(body.Bytes())

	return writeFrame(writer, frame.Bytes())
}

func writeCompressedPacket(writer io.Writer, packet packetEncoder, threshold int32) error {
	body := codec.NewWriter()
	packet.Encode(body)

	frame := codec.NewWriter()
	frame.VarInt(packet.PacketID())
	frame.AppendBytes(body.Bytes())
	payload := frame.Bytes()

	inner := codec.NewWriter()
	if int32(len(payload)) >= threshold {
		compressed, err := zlibCompress(payload)
		if err != nil {
			return err
		}
		inner.VarInt(int32(len(payload)))
		inner.AppendBytes(compressed)
	} else {
		inner.VarInt(0)
		inner.AppendBytes(payload)
	}
	return writeFrame(writer, inner.Bytes())
}

func decodePacket(frame []byte, expectedID int32, packet packetDecoder) error {
	reader := codec.NewReader(frame)
	packetID, err := reader.VarInt()
	if err != nil {
		return fmt.Errorf("read packet id: %w", err)
	}
	if packetID != expectedID {
		return fmt.Errorf("packet id: got 0x%X, want 0x%X", packetID, expectedID)
	}
	return packet.Decode(reader)
}

func encodeHandshake(protocolVersion int32, host string, port uint16, nextState int32) []byte {
	out := make([]byte, 0, 32)
	out = append(out, 0x00) // packet id 0x00 (Handshake)
	out = appendVarInt(out, protocolVersion)
	out = appendVarInt(out, int32(len(host)))
	out = append(out, host...)
	out = binary.BigEndian.AppendUint16(out, port)
	out = appendVarInt(out, nextState)
	return out
}

func appendVarInt(out []byte, value int32) []byte {
	unsigned := uint32(value)
	for {
		if unsigned&^uint32(0x7F) == 0 {
			return append(out, byte(unsigned))
		}
		out = append(out, byte((unsigned&0x7F)|0x80))
		unsigned >>= 7
	}
}

func writeFrame(writer io.Writer, payload []byte) error {
	prefix := appendVarInt(nil, int32(len(payload)))
	if _, err := writer.Write(prefix); err != nil {
		return err
	}
	_, err := writer.Write(payload)
	return err
}

func readFrame(reader io.Reader) ([]byte, error) {
	length, err := readVarIntStream(reader)
	if err != nil {
		return nil, err
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}
	return body, nil
}

func readCompressedFrame(reader io.Reader) ([]byte, error) {
	body, err := readFrame(reader)
	if err != nil {
		return nil, err
	}
	innerReader := codec.NewReader(body)
	dataLength, err := innerReader.VarInt()
	if err != nil {
		return nil, err
	}
	if dataLength == 0 {
		return innerReader.Bytes(), nil
	}
	return zlibDecompress(innerReader.Bytes(), int(dataLength))
}

func readVarIntStream(reader io.Reader) (int32, error) {
	var single [1]byte
	var accumulator uint32
	var shift uint
	for byteIndex := range 5 {
		if _, err := io.ReadFull(reader, single[:]); err != nil {
			return 0, err
		}
		accumulator |= uint32(single[0]&0x7F) << shift
		if single[0]&0x80 == 0 {
			return int32(accumulator), nil
		}
		shift += 7
		_ = byteIndex
	}
	return 0, errors.New("varint overflow")
}

func zlibCompress(payload []byte) ([]byte, error) {
	var buffer bytes.Buffer
	zlibWriter := zlib.NewWriter(&buffer)
	if _, err := zlibWriter.Write(payload); err != nil {
		return nil, errors.Join(err, zlibWriter.Close())
	}
	if err := zlibWriter.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func zlibDecompress(compressed []byte, expectedSize int) (decompressed []byte, retErr error) {
	zlibReader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := zlibReader.Close(); closeErr != nil && retErr == nil {
			retErr = closeErr
		}
	}()
	decompressed = make([]byte, expectedSize)
	if _, err := io.ReadFull(zlibReader, decompressed); err != nil {
		return nil, err
	}
	return decompressed, nil
}
