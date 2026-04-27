package configuration_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration/clientbound"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration/serverbound"
	"github.com/dupuishugo80/goblock/internal/protocol/handshake"
	"github.com/dupuishugo80/goblock/internal/server"
)

// fakeLoginPacketID is the synthetic login-state packet id our test
// client uses to trigger the transition to configuration without
// running the real encryption + auth dance.
const fakeLoginPacketID = int32(0x00)

func TestConfigurationFullFlow(t *testing.T) {
	postConfigured := make(chan *network.Connection, 1)
	configService := configuration.New("GoBlock-test", func(connection *network.Connection) {
		postConfigured <- connection
	})

	goblockServer, cleanup := startConfigTestServer(t, configService)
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
	if err := writeRawFrame(netConn, fakeLoginPacketID, nil); err != nil {
		t.Fatalf("write fake login trigger: %v", err)
	}

	brandFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read brand: %v", err)
	}
	var brand clientbound.CustomPayload
	if err := decodePacket(brandFrame, (&clientbound.CustomPayload{}).PacketID(), &brand); err != nil {
		t.Fatalf("decode brand: %v", err)
	}
	if brand.Channel != "minecraft:brand" {
		t.Errorf("brand channel: got %q", brand.Channel)
	}
	brandReader := codec.NewReader(brand.Data)
	brandValue, err := brandReader.String(32)
	if err != nil {
		t.Fatalf("decode brand string: %v", err)
	}
	if brandValue != "GoBlock-test" {
		t.Errorf("brand: got %q want %q", brandValue, "GoBlock-test")
	}

	featureFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read FeatureFlags: %v", err)
	}
	var features clientbound.FeatureFlags
	if err := decodePacket(featureFrame, (&clientbound.FeatureFlags{}).PacketID(), &features); err != nil {
		t.Fatalf("decode FeatureFlags: %v", err)
	}
	if len(features.Features) == 0 || features.Features[0] != "minecraft:vanilla" {
		t.Errorf("features: got %v", features.Features)
	}

	knownFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read SelectKnownPacks: %v", err)
	}
	var knownReq clientbound.SelectKnownPacks
	if err := decodePacket(knownFrame, (&clientbound.SelectKnownPacks{}).PacketID(), &knownReq); err != nil {
		t.Fatalf("decode SelectKnownPacks: %v", err)
	}
	if len(knownReq.Packs) != 1 || knownReq.Packs[0].ID != "core" {
		t.Errorf("known packs req: got %+v", knownReq.Packs)
	}

	knownAck := serverbound.SelectKnownPacks{Packs: []serverbound.KnownPack{
		{Namespace: "minecraft", ID: "core", Version: "1.21"},
	}}
	if err := writePacket(netConn, &knownAck); err != nil {
		t.Fatalf("write known packs ack: %v", err)
	}

	keysOnlyRegistryIDs := map[string]bool{}
	for range 11 {
		frame, err := readFrame(netConn)
		if err != nil {
			t.Fatalf("read keys-only RegistryData: %v", err)
		}
		var registry clientbound.RegistryData
		if err := decodePacket(frame, (&clientbound.RegistryData{}).PacketID(), &registry); err != nil {
			t.Fatalf("decode keys-only RegistryData: %v", err)
		}
		keysOnlyRegistryIDs[registry.RegistryID] = true
		for _, entry := range registry.Entries {
			if entry.Value != nil {
				t.Errorf("registry %s entry %s: expected nil Value in keys-only mode", registry.RegistryID, entry.Key)
			}
		}
	}
	if !keysOnlyRegistryIDs["minecraft:dimension_type"] {
		t.Error("keys-only registries missing minecraft:dimension_type")
	}

	tagsFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read Tags: %v", err)
	}
	var tags clientbound.Tags
	if err := decodePacket(tagsFrame, (&clientbound.Tags{}).PacketID(), &tags); err != nil {
		t.Fatalf("decode Tags: %v", err)
	}

	finishFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read FinishConfiguration: %v", err)
	}
	var finish clientbound.FinishConfiguration
	if err := decodePacket(finishFrame, (&clientbound.FinishConfiguration{}).PacketID(), &finish); err != nil {
		t.Fatalf("decode FinishConfiguration: %v", err)
	}

	if err := writePacket(netConn, &serverbound.FinishConfiguration{}); err != nil {
		t.Fatalf("write FinishConfiguration ack: %v", err)
	}

	select {
	case completedConn := <-postConfigured:
		if completedConn.State() != network.StatePlay {
			t.Errorf("connection state after configure: got %s want play", completedConn.State())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("postConfigure callback never fired")
	}
}

func TestConfigurationShipsRegistriesWhenCorePackNotAcked(t *testing.T) {
	postConfigured := make(chan *network.Connection, 1)
	configService := configuration.New("GoBlock-test", func(connection *network.Connection) {
		postConfigured <- connection
	})

	goblockServer, cleanup := startConfigTestServer(t, configService)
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
	if err := writeRawFrame(netConn, fakeLoginPacketID, nil); err != nil {
		t.Fatalf("write fake login trigger: %v", err)
	}

	// skip brand, feature flags, known packs request
	for range 3 {
		if _, err := readFrame(netConn); err != nil {
			t.Fatalf("skip server packet: %v", err)
		}
	}

	emptyAck := serverbound.SelectKnownPacks{Packs: nil}
	if err := writePacket(netConn, &emptyAck); err != nil {
		t.Fatalf("write empty known packs ack: %v", err)
	}

	registryIDs := map[string]bool{}
	for range 6 {
		frame, err := readFrame(netConn)
		if err != nil {
			t.Fatalf("read RegistryData: %v", err)
		}
		var registry clientbound.RegistryData
		if err := decodePacket(frame, (&clientbound.RegistryData{}).PacketID(), &registry); err != nil {
			t.Fatalf("decode RegistryData: %v", err)
		}
		registryIDs[registry.RegistryID] = true
		if len(registry.Entries) == 0 {
			t.Errorf("registry %s: no entries", registry.RegistryID)
		}
	}
	for _, expected := range []string{
		"minecraft:dimension_type", "minecraft:worldgen/biome",
		"minecraft:damage_type", "minecraft:chat_type",
		"minecraft:painting_variant", "minecraft:wolf_variant",
	} {
		if !registryIDs[expected] {
			t.Errorf("missing registry: %s", expected)
		}
	}

	// skip Tags + FinishConfiguration, ack finish
	for range 2 {
		if _, err := readFrame(netConn); err != nil {
			t.Fatalf("skip server packet: %v", err)
		}
	}
	if err := writePacket(netConn, &serverbound.FinishConfiguration{}); err != nil {
		t.Fatalf("write FinishConfiguration ack: %v", err)
	}

	select {
	case completedConn := <-postConfigured:
		if completedConn.State() != network.StatePlay {
			t.Errorf("connection state after configure: got %s want play", completedConn.State())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("postConfigure callback never fired")
	}
}

func startConfigTestServer(t *testing.T, configService *configuration.Service) (*server.Server, func()) {
	t.Helper()
	parentCtx, cancelParent := context.WithTimeout(context.Background(), 10*time.Second)

	cfg := server.DefaultConfig()
	cfg.Address = "127.0.0.1:0"
	goblockServer, err := server.New(parentCtx, cfg)
	if err != nil {
		cancelParent()
		t.Fatalf("server.New: %v", err)
	}

	handshake.Register(goblockServer)
	configService.Register(goblockServer)
	goblockServer.RegisterHandler(network.StateLogin, fakeLoginPacketID, func(connection *network.Connection, _ []byte) error {
		connection.SetState(network.StateConfiguration)
		configService.Begin(connection)
		return nil
	})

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
	return writeRawFrame(writer, packet.PacketID(), body.Bytes())
}

func writeRawFrame(writer io.Writer, packetID int32, body []byte) error {
	frame := codec.NewWriter()
	frame.VarInt(packetID)
	frame.AppendBytes(body)
	return writeFrame(writer, frame.Bytes())
}

func decodePacket(frame []byte, expectedID int32, packet packetDecoder) error {
	reader := codec.NewReader(frame)
	packetID, err := reader.VarInt()
	if err != nil {
		return err
	}
	if packetID != expectedID {
		return errors.New("unexpected packet id")
	}
	return packet.Decode(reader)
}

func encodeHandshake(protocolVersion int32, host string, port uint16, nextState int32) []byte {
	out := make([]byte, 0, 32)
	out = append(out, 0x00)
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
