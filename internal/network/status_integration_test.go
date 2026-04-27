package network_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/dupuishugo80/goblock/internal/protocol/handshake"
	"github.com/dupuishugo80/goblock/internal/protocol/status"
	"github.com/dupuishugo80/goblock/internal/server"
)

func TestStatusPing_EndToEnd(t *testing.T) {
	parentCtx, cancelParent := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelParent()

	config := server.DefaultConfig()
	config.Address = "127.0.0.1:0"
	config.DisplayName = "GoBlock integration test"

	goblockServer, err := server.New(parentCtx, config)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	handshake.Register(goblockServer)
	status.Register(goblockServer)

	serveErr := make(chan error, 1)
	go func() { serveErr <- goblockServer.Serve() }()
	defer func() {
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancelShutdown()
		if err := goblockServer.Shutdown(shutdownCtx); err != nil {
			t.Logf("Shutdown: %v", err)
		}
		if err := <-serveErr; err != nil && !errors.Is(err, net.ErrClosed) {
			t.Logf("Serve returned: %v", err)
		}
	}()

	address := goblockServer.LocalAddr()

	netConn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer netConn.Close()
	if err := netConn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	if err := writeFrame(netConn, encodeHandshake(767, address, 1)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	if err := writeFrame(netConn, []byte{0x00}); err != nil {
		t.Fatalf("write status request: %v", err)
	}

	responseFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	if len(responseFrame) < 2 || responseFrame[0] != 0x00 {
		t.Fatalf("unexpected response packet: %#x", responseFrame)
	}
	jsonString, _, err := decodeStringPrefixed(responseFrame[1:])
	if err != nil {
		t.Fatalf("decode response string: %v", err)
	}
	var decodedMOTD server.MOTD
	if err := json.Unmarshal([]byte(jsonString), &decodedMOTD); err != nil {
		t.Fatalf("unmarshal motd: %v\nraw: %s", err, jsonString)
	}
	if decodedMOTD.Description.Text != "GoBlock integration test" {
		t.Errorf("description = %q", decodedMOTD.Description.Text)
	}
	if decodedMOTD.Version.Protocol != 767 {
		t.Errorf("protocol = %d", decodedMOTD.Version.Protocol)
	}

	pingBody := make([]byte, 0, 9)
	pingBody = append(pingBody, 0x01)
	pingBody = binary.BigEndian.AppendUint64(pingBody, 0x123456789ABCDEF0)
	if err := writeFrame(netConn, pingBody); err != nil {
		t.Fatalf("write ping: %v", err)
	}
	pongFrame, err := readFrame(netConn)
	if err != nil {
		t.Fatalf("read pong: %v", err)
	}
	if len(pongFrame) != 9 || pongFrame[0] != 0x01 {
		t.Fatalf("unexpected pong: %#x", pongFrame)
	}
	pongTime := binary.BigEndian.Uint64(pongFrame[1:9])
	if pongTime != 0x123456789ABCDEF0 {
		t.Errorf("pong time = %#x, want %#x", pongTime, uint64(0x123456789ABCDEF0))
	}
}

func encodeHandshake(protocolVersion int, hostPort string, nextState int) []byte {
	host, port := splitHostPort(hostPort)
	out := make([]byte, 0, 64)
	out = append(out, 0x00)
	out = appendVarInt(out, int32(protocolVersion))
	out = appendStringPrefixed(out, host)
	out = binary.BigEndian.AppendUint16(out, port)
	out = appendVarInt(out, int32(nextState))
	return out
}

func splitHostPort(hostPort string) (string, uint16) {
	host, portString, err := net.SplitHostPort(hostPort)
	if err != nil {
		return hostPort, 0
	}
	var port uint16
	for _, character := range portString {
		port = port*10 + uint16(character-'0')
	}
	return host, port
}

func appendVarInt(out []byte, value int32) []byte {
	unsignedValue := uint32(value)
	for {
		if unsignedValue&^uint32(0x7F) == 0 {
			return append(out, byte(unsignedValue))
		}
		out = append(out, byte((unsignedValue&0x7F)|0x80))
		unsignedValue >>= 7
	}
}

func appendStringPrefixed(out []byte, value string) []byte {
	out = appendVarInt(out, int32(len(value)))
	return append(out, value...)
}

func decodeStringPrefixed(buf []byte) (string, int, error) {
	length, consumed, err := readVarInt(buf)
	if err != nil {
		return "", 0, err
	}
	if int(length) > len(buf)-consumed {
		return "", 0, errors.New("short buffer for string")
	}
	return string(buf[consumed : consumed+int(length)]), consumed + int(length), nil
}

func readVarInt(buf []byte) (int32, int, error) {
	var accumulator uint32
	var shift uint
	for byteIndex, character := range buf {
		accumulator |= uint32(character&0x7F) << shift
		if character&0x80 == 0 {
			return int32(accumulator), byteIndex + 1, nil
		}
		shift += 7
		if byteIndex >= 4 {
			return 0, 0, errors.New("varint overflow")
		}
	}
	return 0, 0, errors.New("varint truncated")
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
	var single [1]byte
	var prefix []byte
	for range 5 {
		if _, err := io.ReadFull(reader, single[:]); err != nil {
			return nil, err
		}
		prefix = append(prefix, single[0])
		if single[0]&0x80 == 0 {
			break
		}
	}
	length, _, err := readVarInt(prefix)
	if err != nil {
		return nil, err
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(reader, body); err != nil {
		return nil, err
	}
	return body, nil
}
