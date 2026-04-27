// Package protocol holds Minecraft Java edition wire-format types.
//
// Packets live in per-state, per-direction subpackages
// (e.g. status/serverbound, login/clientbound) and are produced by
// tools/codegen/packets from the vendored PrismarineJS minecraft-data
// schema. Re-run with `go generate ./internal/protocol/...` after
// re-vendoring data/protocol/1.21/protocol.json.
package protocol

//go:generate go run github.com/dupuishugo80/goblock/tools/codegen/packets -in ../../data/protocol/1.21/protocol.json -out .
