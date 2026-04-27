package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/nbt"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// RegistryEntry is a single (key → optional NBT value) pair inside a
// RegistryData packet. A nil Value means the entry exists but ships
// without data — vanilla treats that as "client must already know this
// entry from a known datapack".
type RegistryEntry struct {
	Key   string
	Value nbt.Tag
}

// RegistryData ships one Mojang registry to the client during the
// configuration phase (1.20.5+ moved the registry codec out of the
// Login packet into a sequence of these). The server emits one packet
// per registry id (e.g. "minecraft:dimension_type").
//
// Hand-written: codegen skips this packet because the entries field is
// an array of nested container with an option-of-anonymousNbt inner
// field. TODO: replace by codegen output once the codegen supports
// arrays of nested containers and option-of-anonymousNbt.
type RegistryData struct {
	RegistryID string
	Entries    []RegistryEntry
}

func (*RegistryData) PacketID() int32 { return 0x07 }

func (packet *RegistryData) Encode(writer *codec.Writer) {
	writer.String(packet.RegistryID)
	writer.VarInt(int32(len(packet.Entries)))
	for _, entry := range packet.Entries {
		writer.String(entry.Key)
		if entry.Value == nil {
			writer.Bool(false)
			continue
		}
		writer.Bool(true)
		encoded, err := nbt.Encode(entry.Value)
		if err != nil {
			panic(fmt.Sprintf("configuration RegistryData: encode entry %q: %v", entry.Key, err))
		}
		writer.AppendBytes(encoded)
	}
}

func (packet *RegistryData) Decode(reader *codec.Reader) error {
	var err error
	if packet.RegistryID, err = reader.String(32767); err != nil {
		return err
	}
	count, err := reader.VarInt()
	if err != nil {
		return err
	}
	if count < 0 {
		return fmt.Errorf("configuration RegistryData: entry count negative: %d", count)
	}
	packet.Entries = make([]RegistryEntry, count)
	for index := range packet.Entries {
		entry := &packet.Entries[index]
		if entry.Key, err = reader.String(32767); err != nil {
			return err
		}
		present, err := reader.Bool()
		if err != nil {
			return err
		}
		if !present {
			continue
		}
		tag, consumed, err := nbt.Decode(reader.Bytes())
		if err != nil {
			return fmt.Errorf("configuration RegistryData: decode entry %q: %w", entry.Key, err)
		}
		if err := reader.Skip(consumed); err != nil {
			return fmt.Errorf("configuration RegistryData: advance entry %q: %w", entry.Key, err)
		}
		entry.Value = tag
	}
	return nil
}
