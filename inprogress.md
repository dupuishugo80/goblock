# GoBlock — In-progress (snapshot 2026-04-27)

État de la session courante. Ce fichier est un brouillon de travail — pas la doc canonique. La source de vérité reste `CLAUDE.md` (règles + architecture) et `docs/roadmap.md` (jalons).

---

## Où on en est

**Phase 1 (Network) livrée end-to-end.** Un client Minecraft Java **1.21 vanilla** complète le flow complet : Handshake → Login (encryption + Mojang auth + compression) → Configuration (registries + known packs + tags) → Play (Login packet + chunks + teleport). Le joueur **spawn dans le monde** et peut regarder autour.

---

## Détail de ce qui a été livré dans Phase 1

### 1.1 — Codec bas niveau (`internal/protocol/codec/`)

- `error.go` / `reader.go` / `writer.go` / `extras.go`
- API `*Reader{buf, offset}` + `*Writer{buf}`, méthodes typées (`VarInt`, `String`, `UUID`, `Position` packé 26+26+12, `Angle`, `ByteArray`, primitives BE)
- 44 tests, vecteurs minecraft.wiki pour VarInt/VarLong, edge cases short buffer, alias zero-copy pour ByteArray

### 1.2 — NBT (`internal/nbt/`)

- `tag.go` : `TagID` + 12 types typés (`Byte`, `Short`, …, `LongArray`) + `List{ElementType, Items}` + `Compound = map[string]Tag`
- `decode.go` : `Decode` (network 1.20.2+, racine sans nom) + `DecodeNamed` (Anvil)
- `encode.go` : équivalents, **clés Compound triées alphabétiquement** pour reproductibilité
- `marshal.go` / `unmarshal.go` : reflection Go struct ↔ NBT, tags `nbt:"name,omitempty"`, mapping idiomatique (bool→Byte, int8→Byte, int16→Short, [int32]→IntArray, etc.)
- 30 tests
- **Modified UTF-8** non géré (vanilla payloads sont ASCII en pratique) — note explicite dans `decode.go`, à compléter si un payload réel échoue

### 1.3 — Vendoring + codegen packets

- `tools/vendor-prismarine/main.go` : résout `dataPaths.json` côté upstream (les fichiers sont partagés entre versions, pour 1.21 le `protocol.json` vit en fait sous `pc/1.21.1`). Télécharge avec SHA256 logué.
- `tools/codegen/packets/main.go` : parse le DSL PrismarineJS, génère `internal/protocol/<state>/<direction>/packets_gen.go` (paquets `serverbound` / `clientbound` distincts pour éviter les collisions de noms entre directions)
- DSL supporté : `container` top-level, primitives (`varint`/`varlong`/`u8`/`i8`/`u16`/`i16`/`u32`/`i32`/`u64`/`i64`/`bool`/`f32`/`f64`/`UUID`/`string`), `buffer` (varint), `restBuffer`, `option`/`array` de **scalaire**
- DSL **non supporté** (skippé avec log clair, à étendre quand requis) :
  - `switch` / `mapper` / `bitfield` / `bitflags`
  - `anonymousNbt` / `anonOptionalNbt`
  - `registryEntryHolder` / `registryEntryHolderSet` / `entityMetadataLoop` / `topBitSetTerminatedArray`
  - **container imbriqué** (forcé skip — il faudrait synthétiser des structs anonymes ou nommées intermédiaires)
  - `option` / `array` of nested container
- `internal/protocol/doc.go` porte la directive `//go:generate`

### 1.4 — Network + status ping end-to-end

- `internal/network/framing.go` : `readFrame` / `writeFrame` (uncompressed + compressed), `readStreamVarInt` / `putStreamVarInt`
- `internal/network/connection.go` : `Connection` avec read+write goroutines bornées par `connCtx`, état `atomic.Int32`, write channel buffered, lifecycle via `closeOnce`
- `internal/network/listener.go` : `Listener` avec accept loop, `Shutdown(timeoutCtx)` graceful
- `internal/server/server.go` : `Server` avec registry de handlers `map[State]map[int32]PacketHandler`, `Dispatch` thread-safe via `sync.RWMutex`, paquets inconnus ignorés (log WARN, pas disconnect)
- `internal/server/motd.go` : structure JSON Mojang
- `internal/protocol/handshake/handler.go` + `internal/protocol/status/handler.go`
- `internal/network/status_integration_test.go` : spin up serveur sur `127.0.0.1:0`, TCP brut

### 1.5 — Login (encryption + auth + compression)

- `internal/network/encryption.go` : RSA 1024 au boot, **AES-CFB8 maison** (stdlib n'a que CFB128)
- `internal/network/compression.go` : zlib + seuil 256. Frame compressé : `data_length` + body (zlib si ≥ seuil, raw si < seuil avec data_length=0)
- `internal/auth/` : Notch hash SHA1 + GET `sessionserver.mojang.com/session/minecraft/hasJoined`
- `internal/protocol/login/handler.go` : orchestre `LoginStart` → `EncryptionRequest` → `EncryptionResponse` → Mojang auth → `SetCompression` → `LoginSuccess` → transition Configuration
- `EnableCompression` queued via write channel `onAfterWrite` callback pour garantir que SetCompression part en format non-compressé

### 1.6 — Configuration phase

- `internal/protocol/configuration/handler.go` : Brand exchange, FeatureFlags, SelectKnownPacks, RegistryData, Tags, FinishConfiguration
- **SelectKnownPacks** : serveur propose `minecraft:core:1.21`, client confirme
- **RegistryData toujours envoyé** — le mécanisme known-packs permet d'omettre le NBT par entrée (HasData=false), **pas de sauter les packets**. Quand le client ack core:1.21 → `BuildKeysOnly()` (11 registries, 313 entrées, toutes Value=nil). Sinon → `BuildWithData()` (6 registries, NBT complet pour les entrées couvertes)
- `internal/server/registries/entries.go` : 11 registries vanilla 1.21 avec liste complète des clés (dimension_type×4, worldgen/biome×64, damage_type×47, chat_type×7, painting_variant×50, wolf_variant×9, trim_pattern×18, trim_material×10, banner_pattern×43, enchantment×42, jukebox_song×19)
- `internal/server/registries/builder.go` : NBT hardcodé pour les entrées essentielles (overworld dimension, plains biome, etc.)
- `monster_spawn_light_level` : structure plate `{type, min_inclusive, max_inclusive}` (pas de `value` imbriqué — le client DFU attend les champs au même niveau que `type`)

### 1.7 — Play minimal (joueur spawn dans le vide)

- `internal/protocol/play/handler.go` : envoie Login (0x2B) → SetDefaultSpawnPosition → UpdateViewPosition → ChunkBatchStart → 9×MapChunk (3×3 autour de 0,0) → ChunkBatchFinished → SyncPlayerPosition → GameStateChange (reason 13 = start waiting for chunks)
- `internal/protocol/play/clientbound/login.go` : hand-written (SpawnInfo nested container, gamemode mapper)
- `internal/server/keepalive.go` : ticker 15s, timeout 30s, goroutine bornée par `playerCtx`
- `internal/server/chunk.go` : chunk 24 sections d'air, heightmaps NBT, biome palette single-entry
- Handlers serverbound no-op pour : Position, PositionLook, Look, Flying, ChunkBatchReceived, ConfigurationAcknowledged, HeldItemSlot, ClientCommand, CustomPayload, ClientInformation

### Outillage

- Makefile shell-agnostic
- `tools/dev/clean/main.go` remplace `rm -rf bin tmp`
- `tools/dev/debug_login/main.go` : outil diagnostic hex-dump du Login packet (conservé pour debug futur)
- golangci-lint **v2** : **0 issue** sur tout le repo

---

## Validé chez l'utilisateur (27 avril 2026)

- Status Mojang JSON visible dans MC 1.21 vanilla ✅
- Ping fonctionnel ✅
- Login + encryption + Mojang auth ✅
- Configuration complète (registries, tags, finish) ✅
- **Joueur spawn dans le monde** : Login packet décodé, chunks chargés, teleport confirmé ✅
- Le client reste connecté et envoie des paquets play (position, swing, etc.) ✅

---

## La suite — Phase 2 (World Read)

Prochaines étapes possibles :

1. **Charger des chunks réels** depuis un monde Anvil existant au lieu de chunks d'air
2. **Envoyer les PlayerInfo** (tab list) pour que le joueur apparaisse
3. **Implémenter le mouvement** : traitement des paquets Position/Look serverbound, broadcast aux autres joueurs
4. **Chat basique** : réception et broadcast des messages

---

## Décisions architecturales (à ne pas re-débattre)

1. Région-threading **dès la fondation**
2. Codegen **jamais hand-coded** (sauf packets DSL non encore supportés — hand-write avec comment TODO)
3. Layout calqué `net.minecraft.*` mirror
4. Décompilé Mojang autorisé (Mojang Mappings) en lecture, jamais copié verbatim
5. Codec : `*Reader`/`*Writer` à méthodes, backed `[]byte+offset`, zero-copy
6. NBT : maison, Compound trié alphabétiquement à l'encodage
7. Direction packets : sous-packages `serverbound/` et `clientbound/`
8. RegistryData toujours envoyé — known-packs = omit NBT, pas omit packets

---

## Comment reprendre

```bash
git status                  # vérifier où on en est côté commits
make build && ./bin/goblock # smoke-test — un client MC 1.21 doit pouvoir se connecter et spawner
```
