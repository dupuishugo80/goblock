package serverbound

import "github.com/dupuishugo80/goblock/internal/protocol/codec"

const (
	ActionStartedDigging  = int32(0)
	ActionCancelledDigging = int32(1)
	ActionFinishedDigging  = int32(2)
	ActionDropItemStack    = int32(3)
	ActionDropItem         = int32(4)
	ActionShootArrow       = int32(5)
	ActionSwapHands        = int32(6)
)

// PlayerAction is sent when the player starts/stops digging or performs
// other item-related actions. Hand-written because the codegen skips
// the Position bitfield.
type PlayerAction struct {
	Status   int32
	Location codec.Position
	Face     uint8
	Sequence int32
}

func (*PlayerAction) PacketID() int32 { return 0x24 }

func (packet *PlayerAction) Encode(writer *codec.Writer) {
	writer.VarInt(packet.Status)
	writer.Position(packet.Location)
	writer.Uint8(packet.Face)
	writer.VarInt(packet.Sequence)
}

func (packet *PlayerAction) Decode(reader *codec.Reader) error {
	var err error
	if packet.Status, err = reader.VarInt(); err != nil {
		return err
	}
	location, err := reader.Position()
	if err != nil {
		return err
	}
	packet.Location = location
	if packet.Face, err = reader.Uint8(); err != nil {
		return err
	}
	if packet.Sequence, err = reader.VarInt(); err != nil {
		return err
	}
	return nil
}
