// Command goblock is the GoBlock server entry point.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/dupuishugo80/goblock/internal/auth"
	"github.com/dupuishugo80/goblock/internal/network"
	"github.com/dupuishugo80/goblock/internal/protocol/configuration"
	"github.com/dupuishugo80/goblock/internal/protocol/handshake"
	"github.com/dupuishugo80/goblock/internal/protocol/login"
	"github.com/dupuishugo80/goblock/internal/protocol/play"
	playclient "github.com/dupuishugo80/goblock/internal/protocol/play/clientbound"
	"github.com/dupuishugo80/goblock/internal/protocol/status"
	"github.com/dupuishugo80/goblock/internal/server"
	"github.com/dupuishugo80/goblock/internal/world"
)

const (
	goblockVersion       = "0.0.0-dev"
	minecraftVersion     = "1.21"
	protocolVersion      = 767
	shutdownTimeout      = 5 * time.Second
	compressionThreshold = int32(256)
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	parentCtx, cancelSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelSignals()

	slog.Info("GoBlock starting",
		"version", goblockVersion,
		"minecraft_version", minecraftVersion,
		"protocol_version", protocolVersion,
		"go", runtime.Version(),
		"os", runtime.GOOS,
		"arch", runtime.GOARCH,
	)

	config := server.DefaultConfig()
	goblockServer, err := server.New(parentCtx, config)
	if err != nil {
		slog.Error("server init failed", "err", err)
		os.Exit(1)
	}

	keyPair, err := network.GenerateKeyPair()
	if err != nil {
		slog.Error("key pair generation failed", "err", err)
		os.Exit(1)
	}
	authClient := auth.NewMojangAuthClient()

	chunkProvider, blockAccess, spawnConfig, worldCleanup := loadWorld()
	defer worldCleanup()

	playService := play.New(chunkProvider, blockAccess, server.DefaultKeepAliveInterval, server.DefaultKeepAliveTimeout)
	playService.SetSpawnConfig(spawnConfig)
	configurationService := configuration.New(config.Brand, playService.Begin)
	loginService := login.New(keyPair, authClient, compressionThreshold, configurationService.Begin)

	handshake.Register(goblockServer)
	status.Register(goblockServer)
	loginService.Register(goblockServer)
	configurationService.Register(goblockServer)
	playService.Register(goblockServer)

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- goblockServer.Serve()
	}()

	slog.Info("listener ready", "address", goblockServer.LocalAddr())

	select {
	case <-parentCtx.Done():
		slog.Info("shutdown signal received")
	case err := <-serveErr:
		if err != nil && !errors.Is(err, net.ErrClosed) {
			slog.Error("serve failed", "err", err)
		}
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if err := goblockServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "err", err)
		os.Exit(1)
	}
	slog.Info("goodbye")
}

func loadWorld() (play.ChunkProvider, play.BlockAccess, play.SpawnConfig, func()) {
	worldDir := os.Getenv("GOBLOCK_WORLD")
	if worldDir == "" {
		worldDir = "world"
	}

	overworld, err := world.Open(worldDir)
	if err != nil {
		slog.Warn("no world loaded, using void spawn", "dir", worldDir, "err", err)
		return server.EmptyAirChunk, nil, play.DefaultSpawnConfig(), func() {}
	}

	chunkProvider := func(chunkX, chunkZ int32) playclient.MapChunk {
		loadedChunk, loadErr := overworld.GetChunk(chunkX, chunkZ)
		if loadErr != nil {
			slog.Warn("chunk load failed, sending air", "x", chunkX, "z", chunkZ, "err", loadErr)
			return server.EmptyAirChunk(chunkX, chunkZ)
		}
		if loadedChunk == nil {
			return server.EmptyAirChunk(chunkX, chunkZ)
		}
		return world.ChunkToPacket(loadedChunk)
	}

	spawnBlockX := overworld.Level.SpawnX
	spawnBlockZ := overworld.Level.SpawnZ
	surfaceY := overworld.SurfaceY(spawnBlockX, spawnBlockZ)

	slog.Info("spawn position computed",
		"level_dat_y", overworld.Level.SpawnY,
		"surface_y", surfaceY,
	)

	spawnConfig := play.SpawnConfig{
		X:                  float64(spawnBlockX) + 0.5,
		Y:                  float64(surfaceY),
		Z:                  float64(spawnBlockZ) + 0.5,
		ChunkRadius:        7,
		ViewDistance:       8,
		SimulationDistance: 8,
		Gamemode:           playclient.Gamemode(overworld.Level.GameType),
		IsFlat:             false,
		IsHardcore:         overworld.Level.Hardcore,
	}

	return chunkProvider, overworld, spawnConfig, overworld.Close
}
