package play_test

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
	"github.com/dupuishugo80/goblock/internal/protocol/handshake"
	"github.com/dupuishugo80/goblock/internal/protocol/play"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	playserver "github.com/dupuishugo80/goblock/internal/protocol/play/serverbound"
	"github.com/dupuishugo80/goblock/internal/server"
)

func TestPlayBeginEmitsEntrySequence(t *testing.T) {
	playService := play.New(server.EmptyAirChunk, nil, play.KeepAliveDisabled, 0)

	goblockServer, cleanup := startPlayTestServer(t, playService)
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
	if err := writeRawFrame(netConn, 0x00, nil); err != nil {
		t.Fatalf("write fake login: %v", err)
	}

	loginFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read Login: %v", err)
	}
	var loginPacket playclient.Login
	if err := decodePacket(loginFrame, (&playclient.Login{}).PacketID(), &loginPacket); err != nil {
		t.Fatalf("decode Login: %v", err)
	}
	if loginPacket.Spawn.DimensionName != "minecraft:overworld" {
		t.Errorf("login dimension name: got %q", loginPacket.Spawn.DimensionName)
	}
	if loginPacket.Spawn.Gamemode != playclient.GamemodeCreative {
		t.Errorf("login gamemode: got %v", loginPacket.Spawn.Gamemode)
	}

	spawnFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read SetDefaultSpawnPosition: %v", err)
	}
	var spawn playclient.SetDefaultSpawnPosition
	if err := decodePacket(spawnFrame, (&playclient.SetDefaultSpawnPosition{}).PacketID(), &spawn); err != nil {
		t.Fatalf("decode SetDefaultSpawnPosition: %v", err)
	}

	viewPosFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read UpdateViewPosition: %v", err)
	}
	var viewPos playclient.UpdateViewPosition
	if err := decodePacket(viewPosFrame, (&playclient.UpdateViewPosition{}).PacketID(), &viewPos); err != nil {
		t.Fatalf("decode UpdateViewPosition: %v", err)
	}

	batchStartFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read ChunkBatchStart: %v", err)
	}
	var batchStart playclient.ChunkBatchStart
	if err := decodePacket(batchStartFrame, (&playclient.ChunkBatchStart{}).PacketID(), &batchStart); err != nil {
		t.Fatalf("decode ChunkBatchStart: %v", err)
	}

	for index := range 9 {
		frame, err := readFrame(netConn)
		if err != nil {
			t.Fatalf("read MapChunk[%d]: %v", index, err)
		}
		var mapChunk playclient.MapChunk
		if err := decodePacket(frame, (&playclient.MapChunk{}).PacketID(), &mapChunk); err != nil {
			t.Fatalf("decode MapChunk[%d]: %v", index, err)
		}
	}

	batchFinishedFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read ChunkBatchFinished: %v", err)
	}
	var batchFinished playclient.ChunkBatchFinished
	if err := decodePacket(batchFinishedFrame, (&playclient.ChunkBatchFinished{}).PacketID(), &batchFinished); err != nil {
		t.Fatalf("decode ChunkBatchFinished: %v", err)
	}
	if batchFinished.BatchSize != 9 {
		t.Errorf("batch size: got %d want 9", batchFinished.BatchSize)
	}

	teleportFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read SyncPlayerPosition: %v", err)
	}
	var teleport playclient.SyncPlayerPosition
	if err := decodePacket(teleportFrame, (&playclient.SyncPlayerPosition{}).PacketID(), &teleport); err != nil {
		t.Fatalf("decode SyncPlayerPosition: %v", err)
	}

	gameEventFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read GameStateChange: %v", err)
	}
	var gameEvent playclient.GameStateChange
	if err := decodePacket(gameEventFrame, (&playclient.GameStateChange{}).PacketID(), &gameEvent); err != nil {
		t.Fatalf("decode GameStateChange: %v", err)
	}
	if gameEvent.Reason != 13 {
		t.Errorf("game event reason: got %d want 13 (start_waiting_for_chunks)", gameEvent.Reason)
	}

	confirm := playserver.TeleportConfirm{TeleportId: teleport.TeleportID}
	if err := writePacket(netConn, &confirm); err != nil {
		t.Fatalf("write TeleportConfirm: %v", err)
	}

	// give the server a brief window to process the ack
	time.Sleep(50 * time.Millisecond)
}

func startPlayTestServer(t *testing.T, playService *play.Service) (*server.Server, func()) {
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
	playService.Register(goblockServer)
	goblockServer.RegisterHandler(network.StateLogin, 0x00, func(connection *network.Connection, _ []byte) error {
		connection.SetState(network.StatePlay)
		playService.Begin(connection)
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
