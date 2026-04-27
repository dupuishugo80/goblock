package clientbound

import (
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// PositionRelativeFlag is the bit position of each relative-component
// flag inside the SyncPlayerPosition flags byte. A set bit means the
// corresponding component is interpreted as a relative offset from
// the player's current value; an unset bit means absolute.
type PositionRelativeFlag uint8

const (
	PositionRelativeX     PositionRelativeFlag = 1 << 0
	PositionRelativeY     PositionRelativeFlag = 1 << 1
	PositionRelativeZ     PositionRelativeFlag = 1 << 2
	PositionRelativeYaw   PositionRelativeFlag = 1 << 3
	PositionRelativePitch PositionRelativeFlag = 1 << 4
)

// SyncPlayerPosition forces the client to a known position and
// rotation. The client must reply with ConfirmTeleportation carrying
// the same TeleportID before the server treats the player as having
// landed.
//
// Hand-written: codegen skips this packet because the flags field is
// a bitflags composite the codegen does not yet support. TODO:
// replace by codegen output once bitflags are supported.
type SyncPlayerPosition struct {
	X, Y, Z    float64
	Yaw, Pitch float32
	Flags      uint8
	TeleportID int32
}

func (*SyncPlayerPosition) PacketID() int32 { return 0x40 }

func (packet *SyncPlayerPosition) Encode(writer *codec.Writer) {
	writer.Float64(packet.X)
	writer.Float64(packet.Y)
	writer.Float64(packet.Z)
	writer.Float32(packet.Yaw)
	writer.Float32(packet.Pitch)
	writer.Uint8(packet.Flags)
	writer.VarInt(packet.TeleportID)
}

func (packet *SyncPlayerPosition) Decode(reader *codec.Reader) error {
	var err error
	if packet.X, err = reader.Float64(); err != nil {
		return err
	}
	if packet.Y, err = reader.Float64(); err != nil {
		return err
	}
	if packet.Z, err = reader.Float64(); err != nil {
		return err
	}
	if packet.Yaw, err = reader.Float32(); err != nil {
		return err
	}
	if packet.Pitch, err = reader.Float32(); err != nil {
		return err
	}
	if packet.Flags, err = reader.Uint8(); err != nil {
		return err
	}
	if packet.TeleportID, err = reader.VarInt(); err != nil {
		return err
	}
	return nil
}
