# Roadmap

Target: **Minecraft Java 1.21** (protocol 767, released 2024-06-13). Patches and later versions come after parity is reached on 1.21.

## Architectural choices (locked)

1. **Region-threading from day 0** — Folia-style: world regions ticked independently in parallel.
2. **Code-gen, not hand-coding**, for protocol + registries — extracted from the official server jar via `--reports` and from PrismarineJS minecraft-data.
3. **Package layout mirrors `net.minecraft.*`** to make decompile-to-Go translation mechanical.
4. **Milestone ordering: network → world read → blocks → worldgen → mobs → redstone.** Worldgen at phase 5, not phase 2.

## Milestones

- **0. Foundation** *(in progress)* — repo, CI, vendoring of 1.21 jar + reports + mappings, code-gen pipeline.
- **1. Network** — handshake/status, login + Mojang auth + encryption, configuration, play (player spawns in void).
- **2. World read** — Anvil read, blockstate palette, chunk packets — client sees a real vanilla world.
- **3. Lighting + view distance** — sky/block light propagation, validated movement.
- **4. Block interaction + inventory + crafting** — creative end-to-end.
- **5. Vanilla 1.21 worldgen** — density functions, biomes, structures, trial chambers.
- **6. Entities + AI** — physics, pathfinding, goal selectors, brain system.
- **7. Redstone** — wire, pistons, observers.
- **8. Survival systems** — damage, hunger, enchantments, status effects.
- **9. Dimensions** — Nether + End (ender dragon).
- **10. Plugin API** — event bus + loading model.
- **11. Full region-threading exploitation.**
