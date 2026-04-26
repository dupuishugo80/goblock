# GoBlock

A from-scratch Minecraft Java edition server in Go, targeting **vanilla parity on Minecraft 1.21** (protocol 767).

## Goals

- Lower memory footprint than the vanilla Java server.
- Better concurrency: more players per instance via region-threading (Folia-style).
- Full survival + creative gameplay.
- Developer-friendly plugin API.

## Status

**Phase 0 — Foundation.** Toolchain, vendoring of Mojang 1.21 artifacts, code-generation pipeline. Not playable yet.

See [`docs/roadmap.md`](docs/roadmap.md) for the full milestone backbone.

## Requirements

- Go **1.25+**
- Java **21+** (only required to vendor Mojang 1.21 artifacts via `--reports`)
- `make` (or run the equivalent `go run` commands manually — see the `Makefile`)

## Quick start

```bash
make vendor      # downloads Mojang 1.21 server.jar + mappings, runs --reports
make generate    # regenerates Go code from vendored data
make build       # builds the goblock binary
make test
```

## Reference policy

GoBlock allows reading **decompiled Mojang code via [Mojang Mappings](https://www.minecraft.net/en-us/article/minecraft-snapshot-19w36a)** as reference (licensed by Mojang since 2020). No verbatim copying. Decompile output stays in `tmp/` and is never committed.

Primary specs:
- Generated reports from the official server jar (`data/generated/reports/`)
- [PrismarineJS minecraft-data](https://github.com/PrismarineJS/minecraft-data) for packet wire formats
- [minecraft.wiki](https://minecraft.wiki) / wiki.vg as a cross-check

## License

TBD.
