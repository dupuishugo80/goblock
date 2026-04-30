package play

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/block"
	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	playserver "github.com/dupuishugo80/goblock/internal/protocol/play/serverbound"
)

func (service *Service) handleUseItemOn(connection *network.Connection, body []byte) error {
	var packet playserver.UseItemOn
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode UseItemOn: %w", err)
	}

	if service.blockAccess == nil {
		ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
		sendPacket(connection, &ack)
		return nil
	}

	player, ok := service.getPlayer(connection)
	if !ok {
		return nil
	}

	heldItem := player.hotbar[player.heldSlot]
	if heldItem.count <= 0 || heldItem.blockState == 0 {
		ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
		sendPacket(connection, &ack)
		return nil
	}

	targetX := int(packet.Location.X)
	targetY := int(packet.Location.Y)
	targetZ := int(packet.Location.Z)
	placeX, placeY, placeZ := applyFaceOffset(targetX, targetY, targetZ, packet.Face)

	existingState, err := service.blockAccess.GetBlock(placeX, placeY, placeZ)
	if err != nil {
		connection.Logger().Warn("place block: get failed", "x", placeX, "y", placeY, "z", placeZ, "err", err)
		ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
		sendPacket(connection, &ack)
		return nil
	}
	if !block.IsAir(existingState) {
		ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
		sendPacket(connection, &ack)
		return nil
	}

	placeStateID := heldItem.blockState
	if err := service.blockAccess.SetBlock(placeX, placeY, placeZ, placeStateID, block.IsAir); err != nil {
		connection.Logger().Warn("place block: set failed", "x", placeX, "y", placeY, "z", placeZ, "err", err)
		ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
		sendPacket(connection, &ack)
		return nil
	}

	slot := &player.hotbar[player.heldSlot]
	slot.count--

	player.slotStateID++
	slotUpdate := playclient.SetContainerSlot{
		WindowID: 0,
		StateID:  player.slotStateID,
		SlotID:   hotbarSlotOffset + int16(player.heldSlot),
		ItemID:   slot.itemID,
		Count:    slot.count,
	}
	sendPacket(connection, &slotUpdate)

	ack := playclient.AcknowledgePlayerDigging{SequenceId: packet.Sequence}
	sendPacket(connection, &ack)

	blockChange := playclient.BlockChange{
		Location: codec.Position{X: int32(placeX), Y: int32(placeY), Z: int32(placeZ)},
		BlockID:  placeStateID,
	}
	sendPacket(connection, &blockChange)
	service.broadcastPacket(&blockChange, connection)

	connection.Logger().Debug("block placed", "x", placeX, "y", placeY, "z", placeZ, "state", placeStateID)
	return nil
}

func applyFaceOffset(blockX, blockY, blockZ int, face int32) (int, int, int) {
	switch face {
	case playserver.FaceBottom:
		return blockX, blockY - 1, blockZ
	case playserver.FaceTop:
		return blockX, blockY + 1, blockZ
	case playserver.FaceNorth:
		return blockX, blockY, blockZ - 1
	case playserver.FaceSouth:
		return blockX, blockY, blockZ + 1
	case playserver.FaceWest:
		return blockX - 1, blockY, blockZ
	case playserver.FaceEast:
		return blockX + 1, blockY, blockZ
	default:
		return blockX, blockY + 1, blockZ
	}
}
