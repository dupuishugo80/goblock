package clientbound

import "github.com/dupuishugo80/goblock/internal/protocol/codec"

// SetContainerSlot updates a single slot in a container window.
// Hand-written because the codegen skips the Slot item format.
// WindowID 0 = player inventory, slots 36–44 = hotbar.
type SetContainerSlot struct {
	WindowID int8
	StateID  int32
	SlotID   int16
	ItemID   int32
	Count    int32
}

func (*SetContainerSlot) PacketID() int32 { return 0x15 }

func (packet *SetContainerSlot) Encode(writer *codec.Writer) {
	writer.Int8(packet.WindowID)
	writer.VarInt(packet.StateID)
	writer.Int16(packet.SlotID)

	if packet.Count <= 0 {
		writer.VarInt(0)
		return
	}

	writer.VarInt(packet.Count)
	writer.VarInt(packet.ItemID)
	writer.VarInt(0) // components to add
	writer.VarInt(0) // components to remove
}

func (packet *SetContainerSlot) Decode(reader *codec.Reader) error {
	var err error
	if packet.WindowID, err = reader.Int8(); err != nil {
		return err
	}
	if packet.StateID, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.SlotID, err = reader.Int16(); err != nil {
		return err
	}
	if packet.Count, err = reader.VarInt(); err != nil {
		return err
	}
	if packet.Count > 0 {
		if packet.ItemID, err = reader.VarInt(); err != nil {
			return err
		}
	}
	return nil
}
