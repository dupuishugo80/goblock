package serverbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// KnownPack mirrors the clientbound shape (namespace + id + version).
// Duplicated rather than re-imported to keep the serverbound package
// self-contained and free of cross-direction imports.
type KnownPack struct {
	Namespace string
	ID        string
	Version   string
}

// SelectKnownPacks is the client's reply to the clientbound
// SelectKnownPacks: the subset of packs the client agrees to
// recognise, by which the server may skip the corresponding
// RegistryData entries.
//
// Hand-written: codegen skips this packet because the packs field is
// an array of nested container. TODO: replace by codegen output once
// arrays of nested container are supported.
type SelectKnownPacks struct {
	Packs []KnownPack
}

func (*SelectKnownPacks) PacketID() int32 { return 0x07 }

func (packet *SelectKnownPacks) Encode(writer *codec.Writer) {
	writer.VarInt(int32(len(packet.Packs)))
	for _, pack := range packet.Packs {
		writer.String(pack.Namespace)
		writer.String(pack.ID)
		writer.String(pack.Version)
	}
}

func (packet *SelectKnownPacks) Decode(reader *codec.Reader) error {
	count, err := reader.VarInt()
	if err != nil {
		return err
	}
	if count < 0 {
		return fmt.Errorf("configuration SelectKnownPacks: pack count negative: %d", count)
	}
	packet.Packs = make([]KnownPack, count)
	for index := range packet.Packs {
		pack := &packet.Packs[index]
		if pack.Namespace, err = reader.String(32767); err != nil {
			return err
		}
		if pack.ID, err = reader.String(32767); err != nil {
			return err
		}
		if pack.Version, err = reader.String(32767); err != nil {
			return err
		}
	}
	return nil
}
