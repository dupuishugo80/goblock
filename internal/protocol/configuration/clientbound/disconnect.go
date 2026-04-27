package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// Disconnect terminates the configuration phase with an NBT-encoded
// chat component (1.20.3+ uses NBT text components rather than JSON).
//
// Hand-written: codegen skips this packet because of the anonymousNbt
// reason field. TODO: replace by codegen output once the codegen
// supports anonymousNbt-typed fields.
type Disconnect struct {
	Reason nbt.Tag
}

func (*Disconnect) PacketID() int32 { return 0x02 }

func (packet *Disconnect) Encode(writer *codec.Writer) {
	encoded, err := nbt.Encode(packet.Reason)
	if err != nil {
		// Encoding NBT in-memory cannot fail for well-formed tags; a
		// failure here means the caller passed an unsupported tag,
		// which is a programming error.
		panic(fmt.Sprintf("configuration Disconnect: encode reason NBT: %v", err))
	}
	writer.AppendBytes(encoded)
}

func (packet *Disconnect) Decode(reader *codec.Reader) error {
	tag, consumed, err := nbt.Decode(reader.Bytes())
	if err != nil {
		return fmt.Errorf("configuration Disconnect: decode reason NBT: %w", err)
	}
	packet.Reason = tag
	if err := reader.Skip(consumed); err != nil {
		return fmt.Errorf("configuration Disconnect: advance NBT: %w", err)
	}
	return nil
}
