package play

import (
	"fmt"

	"github.com/dupuishugo80/goblock/internal/block"
	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/codec"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	playserver "github.com/dupuishugo80/goblock/internal/protocol/play/serverbound"
	"github.com/dupuishugo80/goblock/internal/registry/generated"
)

func (service *Service) handlePlayerAction(connection *network.Connection, body []byte) error {
	var packet playserver.PlayerAction
	if err := packet.Decode(codec.NewReader(body)); err != nil {
		return fmt.Errorf("play: decode PlayerAction: %w", err)
	}

	switch packet.Status {
	case playserver.ActionStartedDigging:
		return service.handleStartedDigging(connection, packet)
	case playserver.ActionFinishedDigging:
		return service.handleFinishedDigging(connection, packet)
	case playserver.ActionCancelledDigging:
		return nil
	default:
		return nil
	}
}

func (service *Service) handleStartedDigging(connection *network.Connection, packet playserver.PlayerAction) error {
	player, ok := service.getPlayer(connection)
	if !ok {
		return nil
	}
	if player.gamemode != playclient.GamemodeCreative {
		return nil
	}
	return service.breakBlock(connection, packet.Location, packet.Sequence)
}

func (service *Service) handleFinishedDigging(connection *network.Connection, packet playserver.PlayerAction) error {
	player, ok := service.getPlayer(connection)
	if !ok {
		return nil
	}
	if player.gamemode == playclient.GamemodeCreative {
		return nil
	}
	return service.breakBlock(connection, packet.Location, packet.Sequence)
}

func (service *Service) breakBlock(connection *network.Connection, location codec.Position, sequence int32) error {
	if service.blockAccess == nil {
		return nil
	}

	blockX := int(location.X)
	blockY := int(location.Y)
	blockZ := int(location.Z)

	oldStateID, err := service.blockAccess.GetBlock(blockX, blockY, blockZ)
	if err != nil {
		connection.Logger().Warn("break block: get failed", "x", blockX, "y", blockY, "z", blockZ, "err", err)
		return nil
	}

	if block.IsAir(oldStateID) {
		ack := playclient.AcknowledgePlayerDigging{SequenceId: sequence}
		sendPacket(connection, &ack)
		return nil
	}

	airStateID, _ := block.DefaultState("minecraft:air")
	if err := service.blockAccess.SetBlock(blockX, blockY, blockZ, airStateID, block.IsAir); err != nil {
		connection.Logger().Warn("break block: set failed", "x", blockX, "y", blockY, "z", blockZ, "err", err)
		return nil
	}

	ack := playclient.AcknowledgePlayerDigging{SequenceId: sequence}
	sendPacket(connection, &ack)

	blockChange := playclient.BlockChange{
		Location: location,
		BlockID:  airStateID,
	}
	sendPacket(connection, &blockChange)
	service.broadcastPacket(&blockChange, connection)

	service.giveItemFromBlock(connection, oldStateID)

	connection.Logger().Debug("block broken", "x", blockX, "y", blockY, "z", blockZ, "old_state", oldStateID)
	return nil
}

func (service *Service) giveItemFromBlock(connection *network.Connection, blockStateID int32) {
	blockName, ok := block.BlockNameFromState(blockStateID)
	if !ok {
		return
	}
	itemID, found := generated.ItemFromName(blockName)
	if !found {
		return
	}

	player, ok := service.getPlayer(connection)
	if !ok {
		return
	}

	targetSlot := service.findOrAllocateSlot(player, int32(itemID))
	if targetSlot < 0 {
		return
	}

	slot := &player.hotbar[targetSlot]
	slot.itemID = int32(itemID)
	slot.blockState = blockStateID
	slot.count++

	player.slotStateID++
	slotPacket := playclient.SetContainerSlot{
		WindowID: 0,
		StateID:  player.slotStateID,
		SlotID:   hotbarSlotOffset + int16(targetSlot),
		ItemID:   int32(itemID),
		Count:    slot.count,
	}
	sendPacket(connection, &slotPacket)
}

func (service *Service) findOrAllocateSlot(player *playerState, itemID int32) int {
	for i := range player.hotbar {
		if player.hotbar[i].itemID == itemID && player.hotbar[i].count > 0 && player.hotbar[i].count < 64 {
			return i
		}
	}
	for i := range player.hotbar {
		if player.hotbar[i].count <= 0 {
			return i
		}
	}
	return int(player.heldSlot)
}
