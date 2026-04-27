package network

import (
	"bytes"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// staticThreshold wraps a constant value so test call sites match
// readFrame's `func() int32` signature without each test declaring its
// own closure.
func staticThreshold(value int32) func() int32 {
	return func() int32 { return value }
}

func TestFrameUncompressedRoundTrip(t *testing.T) {
	payload := []byte{0x42, 0xAA, 0xBB, 0xCC, 0xDD}
	var buffer bytes.Buffer
	if err := writeFrame(&buffer, payload, compressionDisabled); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}
	got, err := readFrame(&buffer, staticThreshold(compressionDisabled))
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if !bytes.Equal(payload, got) {
		t.Fatalf("uncompressed roundtrip mismatch:\n want %x\n  got %x", payload, got)
	}
}

func TestFrameCompressedBelowThreshold(t *testing.T) {
	threshold := int32(256)
	payload := bytes.Repeat([]byte{0xAB}, 64)

	var buffer bytes.Buffer
	if err := writeFrame(&buffer, payload, threshold); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}

	wireBytes := buffer.Bytes()
	wire := codec.NewReader(wireBytes)
	packetLength, err := wire.VarInt()
	if err != nil {
		t.Fatalf("read packet_length: %v", err)
	}
	dataLength, err := wire.VarInt()
	if err != nil {
		t.Fatalf("read data_length: %v", err)
	}
	if dataLength != 0 {
		t.Fatalf("data_length should be 0 below threshold, got %d", dataLength)
	}
	bodyOnWire := wire.Bytes()
	if !bytes.Equal(bodyOnWire, payload) {
		t.Fatalf("below-threshold body should be raw payload")
	}
	if int(packetLength) != 1+len(payload) {
		t.Fatalf("packet_length: got %d, want %d", packetLength, 1+len(payload))
	}

	got, err := readFrame(bytes.NewReader(wireBytes), staticThreshold(threshold))
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if !bytes.Equal(payload, got) {
		t.Fatalf("below-threshold readFrame mismatch")
	}
}

func TestFrameCompressedAboveThreshold(t *testing.T) {
	threshold := int32(64)
	payload := bytes.Repeat([]byte{0xCD}, 1024)

	var buffer bytes.Buffer
	if err := writeFrame(&buffer, payload, threshold); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}

	wireBytes := buffer.Bytes()
	wire := codec.NewReader(wireBytes)
	if _, err := wire.VarInt(); err != nil {
		t.Fatalf("read packet_length: %v", err)
	}
	dataLength, err := wire.VarInt()
	if err != nil {
		t.Fatalf("read data_length: %v", err)
	}
	if dataLength != int32(len(payload)) {
		t.Fatalf("data_length above threshold should equal original size, got %d", dataLength)
	}
	compressedBody := wire.Bytes()
	if len(compressedBody) >= len(payload) {
		t.Fatalf("compressed body not smaller than payload: %d vs %d", len(compressedBody), len(payload))
	}

	got, err := readFrame(bytes.NewReader(wireBytes), staticThreshold(threshold))
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if !bytes.Equal(payload, got) {
		t.Fatalf("above-threshold readFrame mismatch")
	}
}

func TestFrameCompressedThresholdEdges(t *testing.T) {
	threshold := int32(64)

	tests := []struct {
		name              string
		payloadSize       int
		expectCompression bool
	}{
		{name: "one below threshold", payloadSize: int(threshold) - 1, expectCompression: false},
		{name: "exactly at threshold", payloadSize: int(threshold), expectCompression: true},
		{name: "one above threshold", payloadSize: int(threshold) + 1, expectCompression: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			payload := bytes.Repeat([]byte{0xEE}, testCase.payloadSize)
			var buffer bytes.Buffer
			if err := writeFrame(&buffer, payload, threshold); err != nil {
				t.Fatalf("writeFrame: %v", err)
			}
			wire := codec.NewReader(buffer.Bytes())
			if _, err := wire.VarInt(); err != nil {
				t.Fatal(err)
			}
			dataLength, err := wire.VarInt()
			if err != nil {
				t.Fatal(err)
			}
			compressed := dataLength != 0
			if compressed != testCase.expectCompression {
				t.Fatalf("compression mismatch: payload=%d threshold=%d expect=%v got=%v",
					testCase.payloadSize, threshold, testCase.expectCompression, compressed)
			}
			got, err := readFrame(bytes.NewReader(buffer.Bytes()), staticThreshold(threshold))
			if err != nil {
				t.Fatalf("readFrame: %v", err)
			}
			if !bytes.Equal(payload, got) {
				t.Fatalf("roundtrip mismatch")
			}
		})
	}
}

func TestFrameCompressedEmptyPayload(t *testing.T) {
	var buffer bytes.Buffer
	if err := writeFrame(&buffer, nil, 256); err != nil {
		t.Fatalf("writeFrame: %v", err)
	}
	got, err := readFrame(bytes.NewReader(buffer.Bytes()), staticThreshold(256))
	if err != nil {
		t.Fatalf("readFrame: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty payload, got %d bytes", len(got))
	}
}

func TestFrameCompressedRejectsZipBomb(t *testing.T) {
	hugeDataLength := int32(maxDecompressedSize + 1)

	var inner bytes.Buffer
	var dataLengthBuf [maxVarIntBytes]byte
	dataLengthBytes := putStreamVarInt(dataLengthBuf[:], hugeDataLength)
	inner.Write(dataLengthBuf[:dataLengthBytes])
	smallCompressed, err := zlibCompress([]byte{0x00})
	if err != nil {
		t.Fatalf("zlibCompress: %v", err)
	}
	inner.Write(smallCompressed)

	var wire bytes.Buffer
	var packetLengthBuf [maxVarIntBytes]byte
	packetLengthBytes := putStreamVarInt(packetLengthBuf[:], int32(inner.Len()))
	wire.Write(packetLengthBuf[:packetLengthBytes])
	wire.Write(inner.Bytes())

	if _, err := readFrame(bytes.NewReader(wire.Bytes()), staticThreshold(256)); !errors.Is(err, ErrDecompressedTooLarge) {
		t.Fatalf("expected ErrDecompressedTooLarge, got %v", err)
	}
}

func TestFrameCompressedRejectsSizeMismatch(t *testing.T) {
	actualPayload := []byte{0xAA, 0xBB, 0xCC}
	compressed, err := zlibCompress(actualPayload)
	if err != nil {
		t.Fatalf("zlibCompress: %v", err)
	}
	lyingDataLength := int32(len(actualPayload) + 99)

	var inner bytes.Buffer
	var dataLengthBuf [maxVarIntBytes]byte
	dataLengthBytes := putStreamVarInt(dataLengthBuf[:], lyingDataLength)
	inner.Write(dataLengthBuf[:dataLengthBytes])
	inner.Write(compressed)

	var wire bytes.Buffer
	var packetLengthBuf [maxVarIntBytes]byte
	packetLengthBytes := putStreamVarInt(packetLengthBuf[:], int32(inner.Len()))
	wire.Write(packetLengthBuf[:packetLengthBytes])
	wire.Write(inner.Bytes())

	if _, err := readFrame(bytes.NewReader(wire.Bytes()), staticThreshold(256)); !errors.Is(err, ErrDecompressedSizeWrong) {
		t.Fatalf("expected ErrDecompressedSizeWrong, got %v", err)
	}
}

func TestFrameCompressedRejectsRawAtOrAboveThreshold(t *testing.T) {
	threshold := int32(8)
	rawPayload := bytes.Repeat([]byte{0xFF}, 16)

	var inner bytes.Buffer
	var dataLengthBuf [maxVarIntBytes]byte
	dataLengthBytes := putStreamVarInt(dataLengthBuf[:], 0)
	inner.Write(dataLengthBuf[:dataLengthBytes])
	inner.Write(rawPayload)

	var wire bytes.Buffer
	var packetLengthBuf [maxVarIntBytes]byte
	packetLengthBytes := putStreamVarInt(packetLengthBuf[:], int32(inner.Len()))
	wire.Write(packetLengthBuf[:packetLengthBytes])
	wire.Write(inner.Bytes())

	if _, err := readFrame(bytes.NewReader(wire.Bytes()), staticThreshold(threshold)); !errors.Is(err, ErrUncompressedAtOrAbove) {
		t.Fatalf("expected ErrUncompressedAtOrAbove, got %v", err)
	}
}

func TestEnableCompressionRejectsNegative(t *testing.T) {
	conn := newConnection(t.Context(), nopConn{})
	if err := conn.EnableCompression(-1); !errors.Is(err, ErrInvalidCompressionThreshold) {
		t.Fatalf("expected ErrInvalidCompressionThreshold, got %v", err)
	}
	if conn.compressionEnabled.Load() {
		t.Fatal("compressionEnabled should remain false after a rejected threshold")
	}
}

func TestEnableCompressionDoubleCallFails(t *testing.T) {
	conn := newConnection(t.Context(), nopConn{})
	if err := conn.EnableCompression(256); err != nil {
		t.Fatalf("first EnableCompression: %v", err)
	}
	if err := conn.EnableCompression(256); !errors.Is(err, ErrCompressionAlreadyEnabled) {
		t.Fatalf("expected ErrCompressionAlreadyEnabled, got %v", err)
	}
}

// TestConnectionEnableCompressionOrdering sends P1, calls
// EnableCompression, then sends P2, and inspects the wire to verify
// that P1 ships in uncompressed format while P2 ships compressed.
// This exercises the writeOp ordering through the writeChannel — a
// naive immediate flag flip would race and miscompress P1.
func TestConnectionEnableCompressionOrdering(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	server := newConnection(t.Context(), serverConn)

	var wg sync.WaitGroup
	wg.Add(1)
	dispatch := captureDispatcher{received: make(chan capturedPacket, 4)}
	go server.run(dispatch, &wg)
	defer func() {
		_ = clientConn.Close()
		server.Close()
		wg.Wait()
	}()

	threshold := int32(2)

	p1Body := []byte{0xAA, 0xBB, 0xCC}
	p1ID := int32(0x42)
	server.SendPacket(p1ID, p1Body)

	if err := server.EnableCompression(threshold); err != nil {
		t.Fatalf("EnableCompression: %v", err)
	}

	p2Body := []byte{0x11, 0x22, 0x33, 0x44, 0x55}
	p2ID := int32(0x07)
	server.SendPacket(p2ID, p2Body)

	deadline := time.Now().Add(2 * time.Second)
	if err := clientConn.SetReadDeadline(deadline); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}

	p1Frame, err := readFrame(clientConn, staticThreshold(compressionDisabled))
	if err != nil {
		t.Fatalf("read P1 frame uncompressed: %v", err)
	}
	p1Reader := codec.NewReader(p1Frame)
	p1ReadID, err := p1Reader.VarInt()
	if err != nil {
		t.Fatalf("decode P1 packet_id: %v", err)
	}
	if p1ReadID != p1ID {
		t.Fatalf("P1 ID: got 0x%x want 0x%x", p1ReadID, p1ID)
	}
	if !bytes.Equal(p1Reader.Bytes(), p1Body) {
		t.Fatalf("P1 body mismatch")
	}

	p2Frame, err := readFrame(clientConn, staticThreshold(threshold))
	if err != nil {
		t.Fatalf("read P2 frame compressed: %v", err)
	}
	p2Reader := codec.NewReader(p2Frame)
	p2ReadID, err := p2Reader.VarInt()
	if err != nil {
		t.Fatalf("decode P2 packet_id: %v", err)
	}
	if p2ReadID != p2ID {
		t.Fatalf("P2 ID: got 0x%x want 0x%x", p2ReadID, p2ID)
	}
	if !bytes.Equal(p2Reader.Bytes(), p2Body) {
		t.Fatalf("P2 body mismatch")
	}
}
