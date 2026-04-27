// Package codec implements the wire-format primitives of the Minecraft
// Java Edition protocol (1.21, protocol 767): VarInt, VarLong,
// length-prefixed UTF-8 strings, packed Position, UUID, Angle and the
// fixed-width big-endian numerics. Higher-level packet definitions are
// generated on top of this package.
package codec

import "errors"

var (
	ErrShortBuffer    = errors.New("codec: short buffer")
	ErrVarIntTooLong  = errors.New("codec: VarInt exceeds 5 bytes")
	ErrVarLongTooLong = errors.New("codec: VarLong exceeds 10 bytes")
	ErrStringTooLong  = errors.New("codec: string exceeds maximum character length")
	ErrInvalidUTF8    = errors.New("codec: invalid UTF-8 in string")
	ErrNegativeLength = errors.New("codec: negative length prefix")
	ErrTooLarge       = errors.New("codec: byte array exceeds maximum size")
)
