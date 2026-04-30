// Package block provides block-state lookups. The generated file
// state_gen.go is produced by tools/codegen/blockstate from
// data/generated/reports/blocks.json.
package block

//go:generate go run github.com/dupuishugo80/goblock/tools/codegen/blockstate -in ../../data/generated/reports/blocks.json -out state_gen.go
