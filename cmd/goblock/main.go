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
	"github.com/dupuishugo80/goblock/internal/protocol/status"
	"github.com/dupuishugo80/goblock/internal/server"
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

	playService := play.New(server.EmptyAirChunk, server.DefaultKeepAliveInterval, server.DefaultKeepAliveTimeout)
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
