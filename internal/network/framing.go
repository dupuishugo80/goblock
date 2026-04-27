// Package network owns the TCP listener, per-connection state machine
// and length-prefixed framing used by the Minecraft Java protocol.
// Encryption and compression are layered on top in later sub-phases.
package network

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

const (
	maxFrameSize        = 2 * 1024 * 1024
	maxDecompressedSize = 8 * 1024 * 1024
	maxVarIntBytes      = 5
	varIntContinueBit   = 0x80
	varIntDataMask      = 0x7F
	compressionDisabled = int32(-1)
)

var (
	ErrFrameTooLarge          = errors.New("network: frame exceeds maximum size")
	ErrFrameNegative          = errors.New("network: negative frame length")
	ErrVarIntOverflow         = errors.New("network: VarInt exceeds 5 bytes")
	ErrDecompressedTooLarge   = errors.New("network: decompressed frame exceeds maximum size")
	ErrDecompressedSizeWrong  = errors.New("network: decompressed size does not match data_length")
	ErrUncompressedAtOrAbove  = errors.New("network: uncompressed payload at or above threshold (peer must compress)")
	ErrCompressedDataLengthLT = errors.New("network: data_length is negative")
)

// readFrame reads a single Mojang frame. The threshold is loaded via
// the supplied function after the body has been consumed from the
// reader so callers backed by a live atomic value (e.g. Connection's
// compressionThreshold) observe the post-flip threshold even when
// readFrame had been blocked on the wire across a SetCompression
// transition. A returned threshold < 0 keeps the payload uncompressed;
// otherwise the body is parsed as VarInt(data_length) + payload, where
// data_length == 0 means the payload is uncompressed (was below the
// peer's threshold) and data_length > 0 means the payload is
// zlib-compressed and decompresses to exactly data_length bytes.
func readFrame(reader io.Reader, compressionThreshold func() int32) ([]byte, error) {
	length, err := readStreamVarInt(reader)
	if err != nil {
		return nil, err
	}
	if length < 0 {
		return nil, ErrFrameNegative
	}
	if int(length) > maxFrameSize {
		return nil, fmt.Errorf("%w: %d", ErrFrameTooLarge, length)
	}
	frameBody := make([]byte, length)
	if _, err := io.ReadFull(reader, frameBody); err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}
	threshold := compressionThreshold()
	if threshold < 0 {
		return frameBody, nil
	}
	return readCompressedBody(frameBody, threshold)
}

func readCompressedBody(body []byte, threshold int32) ([]byte, error) {
	innerReader := codec.NewReader(body)
	dataLength, err := innerReader.VarInt()
	if err != nil {
		return nil, fmt.Errorf("read data_length: %w", err)
	}
	if dataLength < 0 {
		return nil, ErrCompressedDataLengthLT
	}
	payload := innerReader.Bytes()
	if dataLength == 0 {
		// Below the peer's threshold: shipped raw, no zlib wrap.
		// A conformant peer never sends raw payloads at or above its
		// own threshold (it would compress them), so guard against it.
		if int32(len(payload)) >= threshold {
			return nil, fmt.Errorf("%w: %d bytes", ErrUncompressedAtOrAbove, len(payload))
		}
		return payload, nil
	}
	if int(dataLength) > maxDecompressedSize {
		return nil, fmt.Errorf("%w: data_length=%d", ErrDecompressedTooLarge, dataLength)
	}
	return zlibDecompress(payload, int(dataLength))
}

func zlibDecompress(compressed []byte, expectedSize int) (decompressed []byte, retErr error) {
	zlibReader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("zlib reader: %w", err)
	}
	defer func() {
		if closeErr := zlibReader.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("zlib close: %w", closeErr)
		}
	}()
	limited := io.LimitReader(zlibReader, int64(expectedSize)+1)
	decompressed, err = io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("zlib read: %w", err)
	}
	if len(decompressed) != expectedSize {
		return nil, fmt.Errorf("%w: got %d, want %d", ErrDecompressedSizeWrong, len(decompressed), expectedSize)
	}
	return decompressed, nil
}

func zlibCompress(payload []byte) ([]byte, error) {
	var buffer bytes.Buffer
	zlibWriter := zlib.NewWriter(&buffer)
	if _, err := zlibWriter.Write(payload); err != nil {
		return nil, errors.Join(fmt.Errorf("zlib write: %w", err), zlibWriter.Close())
	}
	if err := zlibWriter.Close(); err != nil {
		return nil, fmt.Errorf("zlib close: %w", err)
	}
	return buffer.Bytes(), nil
}

// writeFrame writes a single Mojang frame. When threshold is < 0 the
// uncompressed format (VarInt length + payload) is used. Otherwise the
// compressed format is used: payloads at or above the threshold are
// zlib-compressed and prefixed with VarInt(uncompressed length); below
// the threshold a sentinel data_length of zero precedes the raw
// payload.
func writeFrame(writer io.Writer, payload []byte, threshold int32) error {
	if threshold < 0 {
		return writeUncompressedFrame(writer, payload)
	}
	return writeCompressedFrame(writer, payload, threshold)
}

func writeUncompressedFrame(writer io.Writer, payload []byte) error {
	var lengthBuf [maxVarIntBytes]byte
	written := putStreamVarInt(lengthBuf[:], int32(len(payload)))
	if _, err := writer.Write(lengthBuf[:written]); err != nil {
		return fmt.Errorf("write length: %w", err)
	}
	if _, err := writer.Write(payload); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	return nil
}

func writeCompressedFrame(writer io.Writer, payload []byte, threshold int32) error {
	var dataLength int32
	bodyToWrite := payload
	if int32(len(payload)) >= threshold {
		compressed, err := zlibCompress(payload)
		if err != nil {
			return err
		}
		dataLength = int32(len(payload))
		bodyToWrite = compressed
	}

	var dataLengthBuf [maxVarIntBytes]byte
	dataLengthWritten := putStreamVarInt(dataLengthBuf[:], dataLength)

	packetLength := int32(dataLengthWritten + len(bodyToWrite))
	var packetLengthBuf [maxVarIntBytes]byte
	packetLengthWritten := putStreamVarInt(packetLengthBuf[:], packetLength)

	if _, err := writer.Write(packetLengthBuf[:packetLengthWritten]); err != nil {
		return fmt.Errorf("write packet length: %w", err)
	}
	if _, err := writer.Write(dataLengthBuf[:dataLengthWritten]); err != nil {
		return fmt.Errorf("write data_length: %w", err)
	}
	if _, err := writer.Write(bodyToWrite); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	return nil
}

// readStreamVarInt decodes a VarInt one byte at a time from a stream.
// codec.Reader.VarInt operates on a known-length buffer; this is its
// stream-friendly counterpart used to recover the frame length.
func readStreamVarInt(reader io.Reader) (int32, error) {
	var single [1]byte
	var accumulator uint32
	var shift uint
	for byteIndex := range maxVarIntBytes {
		if _, err := io.ReadFull(reader, single[:]); err != nil {
			return 0, err
		}
		current := single[0]
		accumulator |= uint32(current&varIntDataMask) << shift
		if current&varIntContinueBit == 0 {
			return int32(accumulator), nil
		}
		shift += 7
		_ = byteIndex
	}
	return 0, ErrVarIntOverflow
}

// putStreamVarInt encodes value into buf and returns the number of
// bytes written (1..5).
func putStreamVarInt(buf []byte, value int32) int {
	unsignedValue := uint32(value)
	written := 0
	for {
		if unsignedValue&^uint32(varIntDataMask) == 0 {
			buf[written] = byte(unsignedValue)
			return written + 1
		}
		buf[written] = byte((unsignedValue & varIntDataMask) | varIntContinueBit)
		unsignedValue >>= 7
		written++
	}
}
