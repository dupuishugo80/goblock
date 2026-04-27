package auth_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/dupuishugo80/goblock/internal/auth"
)

// TestNotchHashVectors validates the signed-magnitude hex encoding
// against Notch's three canonical examples: a positive case ("Notch"),
// a negative case ("jeb_") and a positive case with a stripped leading
// zero ("simon").
func TestNotchHashVectors(t *testing.T) {
	tests := []struct {
		name     string
		serverID string
		expected string
	}{
		{name: "positive", serverID: "Notch", expected: "4ed1f46bbe04bc756bcb17c0c7ce3e4632f06a48"},
		{name: "negative", serverID: "jeb_", expected: "-7c9d5b0044c130109a5d7b5fb5c317c02b4e28c1"},
		{name: "leading zero stripped", serverID: "simon", expected: "88e16a1019277b15d58faf0541e11910eb756f6"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := auth.NotchHash(testCase.serverID, nil, nil)
			if got != testCase.expected {
				t.Fatalf("NotchHash(%q): got %q, want %q", testCase.serverID, got, testCase.expected)
			}
		})
	}
}

// TestNotchHashConcatenationOrder ensures the three input segments are
// fed to SHA-1 in the documented order (serverID then sharedSecret
// then publicKey).
func TestNotchHashConcatenationOrder(t *testing.T) {
	combined := auth.NotchHash("abc", nil, nil)
	split := auth.NotchHash("a", []byte("b"), []byte("c"))
	if combined != split {
		t.Fatalf("concatenation order: combined=%s split=%s", combined, split)
	}
}

func TestHasJoinedSuccess(t *testing.T) {
	const profileJSON = `{
		"id": "069a79f444e94726a5befca90e38aaf5",
		"name": "Notch",
		"properties": [
			{"name": "textures", "value": "ewogICJ0ZXh0dXJlcyI6IHt9Cn0=", "signature": "abcd"}
		]
	}`

	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method: got %s, want GET", r.Method)
		}
		if r.URL.Path != "/session/minecraft/hasJoined" {
			t.Errorf("path: got %s", r.URL.Path)
		}
		capturedQuery = r.URL.Query()
		if _, err := fmt.Fprint(w, profileJSON); err != nil {
			t.Errorf("write response body: %v", err)
		}
	}))
	defer server.Close()

	client := auth.NewMojangAuthClientWithBaseURL(server.URL)
	profile, err := client.HasJoined(t.Context(), "Notch", "-7c9d5b0044c130109a5d7b5fb5c317c02b4e28c1")
	if err != nil {
		t.Fatalf("HasJoined: %v", err)
	}

	if got := capturedQuery.Get("username"); got != "Notch" {
		t.Errorf("query username: got %q", got)
	}
	if got := capturedQuery.Get("serverId"); got != "-7c9d5b0044c130109a5d7b5fb5c317c02b4e28c1" {
		t.Errorf("query serverId: got %q", got)
	}

	if profile.Name != "Notch" {
		t.Errorf("profile name: got %q", profile.Name)
	}
	expectedUUID := [16]byte{
		0x06, 0x9a, 0x79, 0xf4, 0x44, 0xe9, 0x47, 0x26,
		0xa5, 0xbe, 0xfc, 0xa9, 0x0e, 0x38, 0xaa, 0xf5,
	}
	if !bytes.Equal(profile.UUID[:], expectedUUID[:]) {
		t.Errorf("profile uuid: got %x, want %x", profile.UUID, expectedUUID)
	}
	if len(profile.Properties) != 1 {
		t.Fatalf("properties count: got %d, want 1", len(profile.Properties))
	}
	property := profile.Properties[0]
	if property.Name != "textures" || property.Value != "ewogICJ0ZXh0dXJlcyI6IHt9Cn0=" || property.Signature != "abcd" {
		t.Errorf("property unexpected: %+v", property)
	}
}

func TestHasJoinedReturnsErrAuthFailedOn204(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	client := auth.NewMojangAuthClientWithBaseURL(server.URL)
	_, err := client.HasJoined(t.Context(), "Notch", "ignored")
	if !errors.Is(err, auth.ErrAuthFailed) {
		t.Fatalf("expected ErrAuthFailed, got %v", err)
	}
}

func TestHasJoinedRejectsUnexpectedStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	client := auth.NewMojangAuthClientWithBaseURL(server.URL)
	_, err := client.HasJoined(t.Context(), "Notch", "ignored")
	if err == nil {
		t.Fatal("expected error on 500")
	}
	if errors.Is(err, auth.ErrAuthFailed) {
		t.Fatal("500 should not surface as ErrAuthFailed")
	}
}

func TestHasJoinedRejectsInvalidUUID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprint(w, `{"id": "not-a-uuid", "name": "Notch", "properties": []}`); err != nil {
			t.Errorf("write response body: %v", err)
		}
	}))
	defer server.Close()

	client := auth.NewMojangAuthClientWithBaseURL(server.URL)
	_, err := client.HasJoined(t.Context(), "Notch", "ignored")
	if err == nil {
		t.Fatal("expected error on malformed uuid")
	}
}

func TestHasJoinedPropertyWithoutSignature(t *testing.T) {
	const profileJSON = `{
		"id": "069a79f444e94726a5befca90e38aaf5",
		"name": "Notch",
		"properties": [{"name": "textures", "value": "ewogICJ0ZXh0dXJlcyI6IHt9Cn0="}]
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := fmt.Fprint(w, profileJSON); err != nil {
			t.Errorf("write response body: %v", err)
		}
	}))
	defer server.Close()

	client := auth.NewMojangAuthClientWithBaseURL(server.URL)
	profile, err := client.HasJoined(t.Context(), "Notch", "ignored")
	if err != nil {
		t.Fatalf("HasJoined: %v", err)
	}
	if profile.Properties[0].Signature != "" {
		t.Errorf("expected empty signature, got %q", profile.Properties[0].Signature)
	}
}
