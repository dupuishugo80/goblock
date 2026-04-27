// Package login implements the Notchian login state: encryption
// handshake, Mojang session-server authentication, optional
// compression negotiation and the final LoginSuccess →
// LoginAcknowledged → Configuration transition.
package login

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"

	"github.com/dupuishugo80/goblock/internal/auth"
	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/login/clientbound"
	"github.com/dupuishugo80/goblock/internal/protocol/login/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

const (
	verifyTokenSize = 4
	// notchianServerID is the server hash seed string. Mojang has used
	// the empty string here since 1.7; it remains in the protocol only
	// because the SHA-1 server hash includes it.
	notchianServerID = ""
)

// CompressionDisabled is the sentinel passed to New to opt out of the
// SetCompression / EnableCompression sequence entirely.
const CompressionDisabled = int32(-1)

// PostLogin is invoked after the client has acknowledged LoginSuccess
// and the connection has been transitioned to StateConfiguration. The
// configuration package wires its initial sequence here.
type PostLogin func(connection *network.Connection)

// Service drives the login handshake. State per ongoing login is kept
// in a map keyed by the connection pointer, with a per-connection
// cleanup goroutine bound to the connection's context.
type Service struct {
	keyPair              *network.KeyPair
	authClient           auth.AuthClient
	compressionThreshold int32
	postLogin            PostLogin

	mu      sync.Mutex
	pending map[*network.Connection]*pendingLogin
}

type pendingLogin struct {
	username    string
	playerUUID  codec.UUID
	verifyToken []byte
}

// New builds a Service. Pass CompressionDisabled as
// compressionThreshold to skip the SetCompression / EnableCompression
// step (LoginSuccess will then ship uncompressed). postLogin is
// invoked after the client acknowledges LoginSuccess; pass nil to
// leave the connection idle in StateConfiguration (used by tests
// that exercise login in isolation).
func New(keyPair *network.KeyPair, authClient auth.AuthClient, compressionThreshold int32, postLogin PostLogin) *Service {
	return &Service{
		keyPair:              keyPair,
		authClient:           authClient,
		compressionThreshold: compressionThreshold,
		postLogin:            postLogin,
		pending:              map[*network.Connection]*pendingLogin{},
	}
}

// Register installs the login-state handlers on the given server.
func (service *Service) Register(goblockServer *server.Server) {
	goblockServer.RegisterHandler(network.StateLogin, (&serverbound.LoginStart{}).PacketID(), service.handleLoginStart)
	goblockServer.RegisterHandler(network.StateLogin, (&serverbound.EncryptionBegin{}).PacketID(), service.handleEncryptionResponse)
	goblockServer.RegisterHandler(network.StateLogin, (&serverbound.LoginAcknowledged{}).PacketID(), service.handleLoginAcknowledged)
}

func (service *Service) handleLoginStart(connection *network.Connection, body []byte) error {
	var packet serverbound.LoginStart
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("login: decode LoginStart: %w", err)
	}

	verifyToken := make([]byte, verifyTokenSize)
	if _, err := rand.Read(verifyToken); err != nil {
		return fmt.Errorf("login: generate verify token: %w", err)
	}

	service.setPending(connection, &pendingLogin{
		username:    packet.Username,
		playerUUID:  packet.PlayerUUID,
		verifyToken: verifyToken,
	})
	go service.watchForCleanup(connection)

	request := clientbound.EncryptionBegin{
		ServerId:           notchianServerID,
		PublicKey:          service.keyPair.PublicKeyDER(),
		VerifyToken:        verifyToken,
		ShouldAuthenticate: true,
	}
	sendPacket(connection, &request)
	return nil
}

func (service *Service) handleEncryptionResponse(connection *network.Connection, body []byte) error {
	var packet serverbound.EncryptionBegin
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("login: decode EncryptionResponse: %w", err)
	}

	pending, ok := service.getPending(connection)
	if !ok {
		return errors.New("login: encryption response without prior login start")
	}

	decryptedToken, err := service.keyPair.DecryptVerifyToken(packet.VerifyToken)
	if err != nil {
		return fmt.Errorf("login: decrypt verify token: %w", err)
	}
	if !bytes.Equal(decryptedToken, pending.verifyToken) {
		return errors.New("login: verify token mismatch")
	}

	sharedSecret, err := service.keyPair.DecryptSharedSecret(packet.SharedSecret)
	if err != nil {
		return fmt.Errorf("login: decrypt shared secret: %w", err)
	}

	if err := connection.EnableEncryption(sharedSecret); err != nil {
		return fmt.Errorf("login: enable encryption: %w", err)
	}

	serverHash := auth.NotchHash(notchianServerID, sharedSecret, service.keyPair.PublicKeyDER())
	go service.completeLogin(connection, pending.username, serverHash)
	return nil
}

func (service *Service) completeLogin(connection *network.Connection, username, serverHash string) {
	profile, err := service.authClient.HasJoined(connection.Context(), username, serverHash)
	if err != nil {
		connection.Logger().Warn("mojang auth failed", "username", username, "err", err)
		service.disconnect(connection, "Failed to authenticate with Mojang.")
		return
	}

	if service.compressionThreshold >= 0 {
		compressionPacket := clientbound.Compress{Threshold: service.compressionThreshold}
		sendPacket(connection, &compressionPacket)
		if err := connection.EnableCompression(service.compressionThreshold); err != nil {
			connection.Logger().Warn("enable compression failed", "err", err)
			connection.Close()
			return
		}
	}

	successPacket := clientbound.Success{
		UUID:                profile.UUID,
		Username:            profile.Name,
		Properties:          buildProperties(profile.Properties),
		StrictErrorHandling: false,
	}
	sendPacket(connection, &successPacket)
	connection.Logger().Info("login success", "username", profile.Name, "uuid", fmt.Sprintf("%x", profile.UUID))
}

func (service *Service) handleLoginAcknowledged(connection *network.Connection, body []byte) error {
	var packet serverbound.LoginAcknowledged
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("login: decode LoginAcknowledged: %w", err)
	}
	service.deletePending(connection)
	connection.SetState(network.StateConfiguration)
	if service.postLogin != nil {
		service.postLogin(connection)
	}
	return nil
}

func (service *Service) disconnect(connection *network.Connection, reason string) {
	disconnectPacket := clientbound.Disconnect{Reason: reason}
	sendPacket(connection, &disconnectPacket)
	connection.FlushAndClose()
}

func (service *Service) setPending(connection *network.Connection, pending *pendingLogin) {
	service.mu.Lock()
	service.pending[connection] = pending
	service.mu.Unlock()
}

func (service *Service) getPending(connection *network.Connection) (*pendingLogin, bool) {
	service.mu.Lock()
	defer service.mu.Unlock()
	pending, ok := service.pending[connection]
	return pending, ok
}

func (service *Service) deletePending(connection *network.Connection) {
	service.mu.Lock()
	delete(service.pending, connection)
	service.mu.Unlock()
}

// watchForCleanup blocks until the connection's context is cancelled
// (i.e. the connection has been closed for any reason) and then
// removes the pending entry. Bounded by the connection lifetime per
// CLAUDE.md goroutine rules.
func (service *Service) watchForCleanup(connection *network.Connection) {
	<-connection.Context().Done()
	service.deletePending(connection)
}

type packetEncoder interface {
	PacketID() int32
	Encode(*codec.Writer)
}

func sendPacket(connection *network.Connection, packet packetEncoder) {
	writer := codec.NewWriter()
	packet.Encode(writer)
	connection.SendPacket(packet.PacketID(), writer.Bytes())
}

func buildProperties(profileProperties []auth.ProfileProperty) []clientbound.Property {
	if len(profileProperties) == 0 {
		return nil
	}
	properties := make([]clientbound.Property, 0, len(profileProperties))
	for _, profileProperty := range profileProperties {
		property := clientbound.Property{
			Name:  profileProperty.Name,
			Value: profileProperty.Value,
		}
		if profileProperty.Signature != "" {
			signature := profileProperty.Signature
			property.Signature = &signature
		}
		properties = append(properties, property)
	}
	return properties
}
