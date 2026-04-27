package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// TagEntry is a single named tag inside a TagRegistry. The entries are
// numeric ids (varint) into the appropriate Mojang registry.
type TagEntry struct {
	Name    string
	Entries []int32
}

// TagRegistry groups all tags belonging to a given registry identifier
// (e.g. "minecraft:block", "minecraft:item", "minecraft:fluid").
type TagRegistry struct {
	RegistryID string
	Tags       []TagEntry
}

// Tags ships the tag registry table to the client during the
// configuration phase. A conformant 1.21 client tolerates an empty
// list — sending an empty Tags packet is equivalent to "no tags
// declared" and is acceptable for a server that has not yet wired up
// block/item tags.
//
// Hand-written: codegen skips this packet because the outer tags field
// is an array of nested container. TODO: replace by codegen output
// once arrays of nested container are supported.
type Tags struct {
	Registries []TagRegistry
}

func (*Tags) PacketID() int32 { return 0x0D }

func (packet *Tags) Encode(writer *codec.Writer) {
	writer.VarInt(int32(len(packet.Registries)))
	for _, registry := range packet.Registries {
		writer.String(registry.RegistryID)
		writer.VarInt(int32(len(registry.Tags)))
		for _, entry := range registry.Tags {
			writer.String(entry.Name)
			writer.VarInt(int32(len(entry.Entries)))
			for _, id := range entry.Entries {
				writer.VarInt(id)
			}
		}
	}
}

func (packet *Tags) Decode(reader *codec.Reader) error {
	registryCount, err := reader.VarInt()
	if err != nil {
		return err
	}
	if registryCount < 0 {
		return fmt.Errorf("configuration Tags: registry count negative: %d", registryCount)
	}
	packet.Registries = make([]TagRegistry, registryCount)
	for registryIndex := range packet.Registries {
		registry := &packet.Registries[registryIndex]
		if registry.RegistryID, err = reader.String(32767); err != nil {
			return err
		}
		entryCount, err := reader.VarInt()
		if err != nil {
			return err
		}
		if entryCount < 0 {
			return fmt.Errorf("configuration Tags: entry count negative: %d", entryCount)
		}
		registry.Tags = make([]TagEntry, entryCount)
		for entryIndex := range registry.Tags {
			entry := &registry.Tags[entryIndex]
			if entry.Name, err = reader.String(32767); err != nil {
				return err
			}
			idCount, err := reader.VarInt()
			if err != nil {
				return err
			}
			if idCount < 0 {
				return fmt.Errorf("configuration Tags: id count negative: %d", idCount)
			}
			entry.Entries = make([]int32, idCount)
			for idIndex := range entry.Entries {
				if entry.Entries[idIndex], err = reader.VarInt(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
