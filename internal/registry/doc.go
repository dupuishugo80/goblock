// Package registry holds Mojang's typed registries (block, item, biome,
// entity_type, …) as Go constants.
//
// The `generated` subpackage is produced by tools/codegen/registry from
// data/generated/reports/registries.json and must never be edited by
// hand. Re-run with `go generate ./internal/registry/...` after
// re-vendoring the Mojang server jar.
package registry

//go:generate go run github.com/dupuishugo80/goblock/tools/codegen/registry -in ../../data/generated/reports/registries.json -out generated
