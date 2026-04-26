// Command goblock is the GoBlock server entry point.
//
// Phase 0 stub: validates the toolchain by emitting a startup banner
// and exiting. Network and world subsystems land in Phase 1+.
package main

import (
	"log/slog"
	"os"
	"runtime"
)

const (
	goblockVersion   = "0.0.0-dev"
	minecraftVersion = "1.21"
	protocolVersion  = 767
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	slog.Info("GoBlock starting",
		"version", goblockVersion,
		"minecraft_version", minecraftVersion,
		"protocol_version", protocolVersion,
		"go", runtime.Version(),
		"os", runtime.GOOS,
		"arch", runtime.GOARCH,
	)
	slog.Info("Phase 0 stub — no subsystems wired yet. Exiting.")
}
