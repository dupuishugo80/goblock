package clientbound

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/protocol/codec"
)

// KnownPack identifies a single resource/data pack the server expects
// the client to already have loaded (typically the vanilla "core" pack
// pinned to the negotiated protocol version).
type KnownPack struct {
	Namespace string
	ID        string
	Version   string
}

// SelectKnownPacks asks the client which of the listed packs it
// already knows. The client replies with a configuration-state
// serverbound KnownPacks packet retaining only the packs it agrees on.
// 1.20.5+ uses this to skip shipping registry data the client could
// derive from a known datapack.
//
// Hand-written: codegen skips this packet because the packs field is
// an array of nested container. TODO: replace by codegen output once
// arrays of nested container are supported.
type SelectKnownPacks struct {
	Packs []KnownPack
}

func (*SelectKnownPacks) PacketID() int32 { return 0x0E }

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
