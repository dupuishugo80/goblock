# Phase 1 — Manual validation checklist

End-to-end sanity steps to validate the network milestone (handshake → status → login → configuration → play) against a real **Minecraft Java 1.21 vanilla** client. Run these every time a packet on the play path changes; flag failures by file path + observed log line.

The checklist assumes `bin/goblock.exe` has just been built (`make build`) and that the GoBlock server is listening on `0.0.0.0:25565`.

---

## 0. Boot

- [ ] `bin/goblock.exe` starts cleanly. Expected log lines:
  - `INFO GoBlock starting version=… minecraft_version=1.21 protocol_version=767`
  - `INFO listener ready address=0.0.0.0:25565`
- [ ] No `ERROR` or `WARN` on a fresh start.

## 1. Server list (status phase)

- [ ] In MC 1.21 vanilla, `Multiplayer → Direct Connection → localhost`.
- [ ] The pre-connect "ping" returns within 2 s.
- [ ] MOTD reads the `DisplayName` from `internal/server/server.go` `DefaultConfig` ("A GoBlock server").
- [ ] Version label shows **1.21** (green text, not "Old"/"Outdated").
- [ ] Server log: no warnings during status.

## 2. Login + encryption + compression

- [ ] Click **Join Server** with a Mojang-authenticated account.
- [ ] Server log expected sequence:
  - `state transition from=handshake to=login`
  - `INFO login success username=<your handle> uuid=<32 hex>`
  - `state transition from=login to=configuration`
- [ ] No `WARN` about `verify token mismatch`, `decrypt`, `mojang auth failed` — those mean keys/secrets/networking is broken.
- [ ] Use Wireshark / `tcpdump` if needed: after `EncryptionResponse` the wire goes opaque (encrypted). Frames after `SetCompression` carry the compressed-frame data_length VarInt.

## 3. Configuration phase

- [ ] Server log: `configuration complete, entering play remote=<peer addr>`.
- [ ] If using a packet inspector: server emits in order `CustomPayload(minecraft:brand)` → `FeatureFlags` → `SelectKnownPacks` → 6× `RegistryData` → `Tags` (empty) → `FinishConfiguration`.
- [ ] Client does **not** kick itself with an `Unknown registry` / `Missing dimension_type` error.
- [ ] If client kicks: capture the disconnect screen, search the missing entry name in `internal/server/registries/builder.go`, add the corresponding NBT compound, retry.

## 4. Play entry — the loading screen

- [ ] After "Logging in…" the client reaches the **terrain loading** screen (the dirt-block animation) — this means `Login` + `GameStateChange(start_waiting_for_chunks)` were processed.
- [ ] Within a few seconds the loading screen disappears and the player lands at **(0.5, 80, 0.5)** in **creative** gamemode.
- [ ] If the loading screen freezes:
  - Server log shows the chunk batch was queued (`play entry sequence queued chunks=9`).
  - Likely cause: a malformed `MapChunk` packet. Re-run the unit tests in `internal/server/chunk_builder_test.go` and `internal/protocol/play/clientbound/` and check the chunk byte count.

## 5. Spawn world appearance

- [ ] Player floats in the void (no blocks). Sky is bright (full skylight as built by `chunk_builder.go`).
- [ ] F3 debug overlay (default keybind: F3) shows:
  - **Targeted block: --** (no blocks anywhere — expected).
  - **Biome:** `minecraft:plains` (matches the single biome we ship in the registry).
  - **Brand:** `GoBlock` (from `Config.Brand`).

## 6. Keep-alive (15 s / 30 s)

- [ ] Stay idle on the loading screen / in the world. Server log shows periodic outgoing keep-alive (debug-level) every ≈15 s; the client replies, server records the ack with `keep-alive ack id=<n>`.
- [ ] After 30 s with the client artificially blocked (e.g. firewall the response), the server logs `keep-alive timeout, closing connection` and the player is kicked. (Skip this manual test unless the keep-alive code changed.)

## 7. Movement / chat

The void-spawn milestone does **not** wire any handlers for chat or movement — just confirms they don't crash the server.

- [ ] Press WASD: the client sends `Position` / `PositionLook` packets. Server log has no errors (no-op handlers in `internal/protocol/play/handler.go`).
- [ ] `T` to open chat → typing a message → Enter. Server log has no errors. The chat will not be echoed back (chat type registry is registered but no chat broadcast logic exists yet).

## 8. Graceful shutdown

- [ ] Ctrl-C the GoBlock process. Server logs `shutdown signal received`, then `goodbye`. The client receives a generic disconnect ("Connection closed") within `shutdownTimeout = 5s`.
- [ ] No goroutine leaks reported by `go test -race ./...` (race detector requires `gcc` on Windows; run on Linux/macOS if needed).

---

## When something breaks

- Capture the **last 50 server log lines** verbatim.
- Capture the **client disconnect screen** if any (the wording is the canonical lookup key for the offending packet).
- Record the **packet sequence on the wire** — easiest with [PacketLogger](https://github.com/Heath123/PacketLogger) on the client side, or `mitmproxy` for unencrypted boundary captures.
- Diff against `internal/protocol/play/handler_test.go::TestPlayBeginEmitsEntrySequence` — that test enumerates the exact packet order the void-spawn flow emits.
