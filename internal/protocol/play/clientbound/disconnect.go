package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// Disconnect terminates the play phase with an NBT-encoded chat
// component (1.20.3+ wraps text components as NBT rather than legacy
// JSON strings).
//
// Hand-written: codegen skips this packet because of the anonymousNbt
// reason field. TODO: replace by codegen output once anonymousNbt is
// supported.
type Disconnect struct {
	Reason nbt.Tag
}

func (*Disconnect) PacketID() int32 { return 0x1D }

func (packet *Disconnect) Encode(writer *codec.Writer) {
	encoded, err := nbt.Encode(packet.Reason)
	if err != nil {
		panic(fmt.Sprintf("play Disconnect: encode reason NBT: %v", err))
	}
	writer.AppendBytes(encoded)
}

func (packet *Disconnect) Decode(reader *codec.Reader) error {
	tag, consumed, err := nbt.Decode(reader.Bytes())
	if err != nil {
		return fmt.Errorf("play Disconnect: decode reason NBT: %w", err)
	}
	packet.Reason = tag
	if err := reader.Skip(consumed); err != nil {
		return fmt.Errorf("play Disconnect: advance NBT: %w", err)
	}
	return nil
}
