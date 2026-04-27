// Package auth integrates GoBlock with Mojang's session server for
// online-mode player authentication, plus the Notchian server-hash
// helper used by the login handshake.
package auth

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"time"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

const (
	defaultMojangBaseURL  = "https://sessionserver.mojang.com"
	defaultRequestTimeout = 10 * time.Second
)

// ErrAuthFailed indicates the Mojang session server denied the join
// (HTTP 204 No Content): the player did not pre-authenticate the join
// or supplied a server hash that does not match.
var ErrAuthFailed = errors.New("auth: mojang session server denied join")

// MojangProfile is the player profile returned by hasJoined.
type MojangProfile struct {
	UUID       codec.UUID
	Name       string
	Properties []ProfileProperty
}

// ProfileProperty mirrors the textures (and similar) properties Mojang
// attaches to a profile. Signature is empty when Mojang did not sign
// the property.
type ProfileProperty struct {
	Name      string
	Value     string
	Signature string
}

// AuthClient is the interface the login handler depends on. It is kept
// narrow so tests can substitute a deterministic mock.
type AuthClient interface {
	HasJoined(parentCtx context.Context, username, serverHash string) (*MojangProfile, error)
}

// MojangAuthClient queries Mojang's session server.
type MojangAuthClient struct {
	httpClient *http.Client
	baseURL    string
}

// NewMojangAuthClient returns a client targeting Mojang's production
// session server with the default request timeout.
func NewMojangAuthClient() *MojangAuthClient {
	return &MojangAuthClient{
		httpClient: &http.Client{Timeout: defaultRequestTimeout},
		baseURL:    defaultMojangBaseURL,
	}
}

// NewMojangAuthClientWithBaseURL points the client at an alternative
// base URL — primarily used by tests against a httptest server.
func NewMojangAuthClientWithBaseURL(baseURL string) *MojangAuthClient {
	return &MojangAuthClient{
		httpClient: &http.Client{Timeout: defaultRequestTimeout},
		baseURL:    baseURL,
	}
}

// HasJoined performs the GET /session/minecraft/hasJoined query and
// parses the resulting profile. ErrAuthFailed is returned when Mojang
// answers 204.
func (client *MojangAuthClient) HasJoined(parentCtx context.Context, username, serverHash string) (_ *MojangProfile, retErr error) {
	requestURL := fmt.Sprintf(
		"%s/session/minecraft/hasJoined?username=%s&serverId=%s",
		client.baseURL,
		url.QueryEscape(username),
		url.QueryEscape(serverHash),
	)
	request, err := http.NewRequestWithContext(parentCtx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build hasJoined request: %w", err)
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("hasJoined request: %w", err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("close hasJoined response: %w", closeErr)
		}
	}()

	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent:
		return nil, ErrAuthFailed
	default:
		return nil, fmt.Errorf("hasJoined: unexpected status %d", response.StatusCode)
	}

	var raw struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Properties []struct {
			Name      string `json:"name"`
			Value     string `json:"value"`
			Signature string `json:"signature,omitempty"`
		} `json:"properties"`
	}
	if err := json.NewDecoder(response.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode hasJoined response: %w", err)
	}

	profileUUID, err := parseDashlessUUID(raw.ID)
	if err != nil {
		return nil, fmt.Errorf("parse profile uuid: %w", err)
	}

	properties := make([]ProfileProperty, 0, len(raw.Properties))
	for _, property := range raw.Properties {
		properties = append(properties, ProfileProperty{
			Name:      property.Name,
			Value:     property.Value,
			Signature: property.Signature,
		})
	}
	return &MojangProfile{
		UUID:       profileUUID,
		Name:       raw.Name,
		Properties: properties,
	}, nil
}

func parseDashlessUUID(dashless string) (codec.UUID, error) {
	if len(dashless) != 32 {
		return codec.UUID{}, fmt.Errorf("expected 32 hex chars, got %d", len(dashless))
	}
	raw, err := hex.DecodeString(dashless)
	if err != nil {
		return codec.UUID{}, err
	}
	var result codec.UUID
	copy(result[:], raw)
	return result, nil
}

// NotchHash implements the Notchian server-hash format consumed by
// hasJoined: SHA-1 over (serverID || sharedSecret || publicKeyDER),
// interpreted as a signed two's-complement big-endian integer and
// printed in lowercase hex with a leading minus sign for negative
// values and no leading zeros (Java's BigInteger.toString(16)).
func NotchHash(serverID string, sharedSecret, publicKeyDER []byte) string {
	combined := make([]byte, 0, len(serverID)+len(sharedSecret)+len(publicKeyDER))
	combined = append(combined, serverID...)
	combined = append(combined, sharedSecret...)
	combined = append(combined, publicKeyDER...)
	digest := sha1.Sum(combined)

	value := new(big.Int).SetBytes(digest[:])
	if digest[0] >= 0x80 {
		// High bit set → reinterpret as signed by subtracting 2^160.
		modulus := new(big.Int).Lsh(big.NewInt(1), uint(8*len(digest)))
		value.Sub(value, modulus)
	}
	return value.Text(16)
}
