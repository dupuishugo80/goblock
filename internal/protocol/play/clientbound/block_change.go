package clientbound

import "github.com/dupuishugo80/goblock/internal/protocol/codec"

// BlockChange notifies the client that a single block has changed.
// Hand-written because the codegen skips the Position bitfield.
type BlockChange struct {
	Location codec.Position
	BlockID  int32
}

func (*BlockChange) PacketID() int32 { return 0x09 }

func (packet *BlockChange) Encode(writer *codec.Writer) {
	writer.Position(packet.Location)
	writer.VarInt(packet.BlockID)
}

func (packet *BlockChange) Decode(reader *codec.Reader) error {
	location, err := reader.Position()
	if err != nil {
		return err
	}
	packet.Location = location
	if packet.BlockID, err = reader.VarInt(); err != nil {
		return err
	}
	return nil
}
