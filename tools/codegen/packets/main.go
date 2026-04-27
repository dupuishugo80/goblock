// Code generator for Minecraft protocol packets, driven by the
// PrismarineJS minecraft-data type DSL.
//
// Phase-1 scope: container + scalar primitives + string + buffer +
// option/array of scalar + restBuffer. Packets that need switch /
// mapper / bitfield / NBT / nested anonymous containers are skipped
// with a clear log line — the codegen will be extended as later
// phases require those constructs.
//
// Output layout: internal/protocol/<state>/<direction>/packets_gen.go,
// where <direction> is "clientbound" or "serverbound" and is also the
// Go package name. Run from the repository root:
// `go run ./tools/codegen/packets`.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

const (
	protocolFile = "data/protocol/1.21/protocol.json"
	outputBase   = "internal/protocol"
	codecImport  = "github.com/dupuishugo80/goblock/internal/protocol/codec"
)

var stateDirectories = map[string]string{
	"handshaking":   "handshake",
	"status":        "status",
	"login":         "login",
	"configuration": "configuration",
	"play":          "play",
}

var directionSubpackages = map[string]string{
	"toServer": "serverbound",
	"toClient": "clientbound",
}

func main() {
	input := flag.String("in", protocolFile, "Input PrismarineJS protocol.json")
	output := flag.String("out", outputBase, "Output base directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(*input, *output); err != nil {
		slog.Error("packet codegen failed", "err", err)
		os.Exit(1)
	}
}

func run(input, output string) error {
	raw, err := os.ReadFile(input)
	if err != nil {
		return fmt.Errorf("read %s: %w", input, err)
	}
	var doc protocolDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", input, err)
	}

	resolver := &typeResolver{registry: doc.Types}

	for prismarineState, goDirectory := range stateDirectories {
		stateDoc, ok := doc.States[prismarineState]
		if !ok {
			slog.Warn("state not present in protocol.json", "state", prismarineState)
			continue
		}
		for direction, group := range stateDoc {
			subPackage, ok := directionSubpackages[direction]
			if !ok {
				slog.Warn("unknown direction", "direction", direction)
				continue
			}
			generatedPackets, packetIDs := generatePackets(resolver, group.Types, prismarineState, direction)
			outDir := filepath.Join(output, goDirectory, subPackage)
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			outPath := filepath.Join(outDir, "packets_gen.go")
			if err := writeFile(outPath, subPackage, generatedPackets, packetIDs); err != nil {
				return err
			}
			slog.Info("wrote", "path", outPath, "packets", countGenerated(generatedPackets))
		}
	}
	return nil
}

func countGenerated(packets []generatedPacket) int {
	count := 0
	for _, packet := range packets {
		if !packet.Skipped {
			count++
		}
	}
	return count
}

type protocolDoc struct {
	Types  map[string]json.RawMessage           `json:"-"`
	States map[string]map[string]stateDirection `json:"-"`
}

type stateDirection struct {
	Types map[string]json.RawMessage `json:"types"`
}

func (p *protocolDoc) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.States = map[string]map[string]stateDirection{}
	for key, value := range raw {
		if key == "types" {
			if err := json.Unmarshal(value, &p.Types); err != nil {
				return err
			}
			continue
		}
		var direction map[string]stateDirection
		if err := json.Unmarshal(value, &direction); err != nil {
			return fmt.Errorf("state %q: %w", key, err)
		}
		p.States[key] = direction
	}
	return nil
}

type typeRef struct {
	Kind      string
	Primitive string
	Container []fieldDef
	Inner     *typeRef
	CountType string
	Reason    string
}

type fieldDef struct {
	Name string
	Type *typeRef
}

type typeResolver struct {
	registry map[string]json.RawMessage
}

func (r *typeResolver) resolve(raw json.RawMessage) *typeRef {
	var name string
	if err := json.Unmarshal(raw, &name); err == nil {
		return r.resolveByName(name)
	}
	var array []json.RawMessage
	if err := json.Unmarshal(raw, &array); err != nil || len(array) != 2 {
		return &typeRef{Kind: "unsupported", Reason: "malformed type expression"}
	}
	var kind string
	if err := json.Unmarshal(array[0], &kind); err != nil {
		return &typeRef{Kind: "unsupported", Reason: "type kind not a string"}
	}
	return r.resolveComposite(kind, array[1])
}

func (r *typeResolver) resolveByName(name string) *typeRef {
	if isNativePrimitive(name) {
		return &typeRef{Kind: "primitive", Primitive: name}
	}
	if name == "restBuffer" {
		return &typeRef{Kind: "rest"}
	}
	aliasRaw, ok := r.registry[name]
	if !ok {
		return &typeRef{Kind: "unsupported", Reason: "unknown type " + name}
	}
	var native string
	if err := json.Unmarshal(aliasRaw, &native); err == nil && native == "native" {
		return &typeRef{Kind: "unsupported", Reason: "native type " + name + " not supported by codegen yet"}
	}
	return r.resolve(aliasRaw)
}

func (r *typeResolver) resolveComposite(kind string, params json.RawMessage) *typeRef {
	switch kind {
	case "container":
		var fields []containerField
		if err := json.Unmarshal(params, &fields); err != nil {
			return &typeRef{Kind: "unsupported", Reason: "container fields invalid"}
		}
		out := &typeRef{Kind: "container"}
		for _, field := range fields {
			out.Container = append(out.Container, fieldDef{
				Name: field.Name,
				Type: r.resolve(field.Type),
			})
		}
		return out
	case "option":
		return &typeRef{Kind: "option", Inner: r.resolve(params)}
	case "buffer":
		var settings struct {
			CountType string `json:"countType"`
			Count     any    `json:"count"`
		}
		if err := json.Unmarshal(params, &settings); err != nil {
			return &typeRef{Kind: "unsupported", Reason: "buffer params invalid"}
		}
		if settings.Count != nil {
			return &typeRef{Kind: "unsupported", Reason: "fixed-count buffer not supported"}
		}
		return &typeRef{Kind: "buffer", CountType: settings.CountType}
	case "pstring":
		var settings struct {
			CountType string `json:"countType"`
		}
		if err := json.Unmarshal(params, &settings); err != nil {
			return &typeRef{Kind: "unsupported", Reason: "pstring params invalid"}
		}
		if settings.CountType != "varint" {
			return &typeRef{Kind: "unsupported", Reason: "pstring countType " + settings.CountType + " not supported"}
		}
		return &typeRef{Kind: "primitive", Primitive: "string"}
	case "array":
		var settings struct {
			CountType string          `json:"countType"`
			Count     any             `json:"count"`
			Type      json.RawMessage `json:"type"`
		}
		if err := json.Unmarshal(params, &settings); err != nil {
			return &typeRef{Kind: "unsupported", Reason: "array params invalid"}
		}
		if settings.Count != nil {
			return &typeRef{Kind: "unsupported", Reason: "fixed-count array not supported"}
		}
		if settings.CountType != "varint" {
			return &typeRef{Kind: "unsupported", Reason: "array countType " + settings.CountType + " not supported"}
		}
		return &typeRef{Kind: "array", CountType: "varint", Inner: r.resolve(settings.Type)}
	case "restBuffer":
		return &typeRef{Kind: "rest"}
	}
	return &typeRef{Kind: "unsupported", Reason: "composite kind " + kind + " not supported"}
}

type containerField struct {
	Name string          `json:"name"`
	Type json.RawMessage `json:"type"`
}

func isNativePrimitive(name string) bool {
	switch name {
	case "varint", "varlong",
		"u8", "i8", "u16", "i16", "u32", "i32", "u64", "i64",
		"bool", "f32", "f64", "UUID":
		return true
	}
	return false
}

type generatedPacket struct {
	GoName     string
	Wire       string
	Container  *typeRef
	Skipped    bool
	SkipReason string
}

func generatePackets(resolver *typeResolver, types map[string]json.RawMessage, state, direction string) ([]generatedPacket, map[string]int) {
	dispatcherRaw, ok := types["packet"]
	packetIDs := map[string]int{}
	if ok {
		packetIDs = parseDispatcherIDs(dispatcherRaw)
	}

	var packetNames []string
	for name := range types {
		if name == "packet" {
			continue
		}
		packetNames = append(packetNames, name)
	}
	sort.Strings(packetNames)

	out := make([]generatedPacket, 0, len(packetNames))
	for _, name := range packetNames {
		ref := resolver.resolve(types[name])
		entry := generatedPacket{
			GoName: goPacketName(name),
			Wire:   name,
		}
		if ref.Kind != "container" {
			entry.Skipped = true
			entry.SkipReason = "top-level type is " + ref.Kind
		} else if reason := unsupportedTopContainer(ref); reason != "" {
			entry.Skipped = true
			entry.SkipReason = reason
		} else {
			entry.Container = ref
		}
		if entry.Skipped {
			slog.Info("skipping packet", "state", state, "direction", direction, "packet", name, "reason", entry.SkipReason)
		}
		out = append(out, entry)
	}
	return out, packetIDs
}

// unsupportedTopContainer walks the top-level container fields and
// returns a non-empty reason when any field uses an unsupported
// construct. Nested containers are not yet emittable.
func unsupportedTopContainer(ref *typeRef) string {
	for _, field := range ref.Container {
		if reason := fieldUnsupported(field.Type); reason != "" {
			return fmt.Sprintf("field %q: %s", field.Name, reason)
		}
	}
	return ""
}

func fieldUnsupported(ref *typeRef) string {
	switch ref.Kind {
	case "primitive":
		return ""
	case "buffer":
		if ref.CountType != "varint" {
			return "buffer countType " + ref.CountType + " not supported"
		}
		return ""
	case "rest":
		return ""
	case "option":
		if reason := fieldUnsupported(ref.Inner); reason != "" {
			return "option of " + reason
		}
		if ref.Inner.Kind == "container" {
			return "option of nested container (not yet emitted)"
		}
		return ""
	case "array":
		if reason := fieldUnsupported(ref.Inner); reason != "" {
			return "array of " + reason
		}
		if ref.Inner.Kind == "container" {
			return "array of nested container (not yet emitted)"
		}
		return ""
	case "container":
		return "nested container (not yet emitted)"
	}
	if ref.Reason != "" {
		return ref.Reason
	}
	return ref.Kind + " not supported"
}

func parseDispatcherIDs(raw json.RawMessage) map[string]int {
	result := map[string]int{}
	var array []json.RawMessage
	if err := json.Unmarshal(raw, &array); err != nil || len(array) != 2 {
		return result
	}
	var kind string
	if err := json.Unmarshal(array[0], &kind); err != nil || kind != "container" {
		return result
	}
	var fields []containerField
	if err := json.Unmarshal(array[1], &fields); err != nil {
		return result
	}
	for _, field := range fields {
		if field.Name != "name" {
			continue
		}
		var typeArray []json.RawMessage
		if err := json.Unmarshal(field.Type, &typeArray); err != nil || len(typeArray) != 2 {
			continue
		}
		var typeKind string
		if err := json.Unmarshal(typeArray[0], &typeKind); err != nil || typeKind != "mapper" {
			continue
		}
		var mapping struct {
			Mappings map[string]string `json:"mappings"`
		}
		if err := json.Unmarshal(typeArray[1], &mapping); err != nil {
			continue
		}
		for hexID, packetName := range mapping.Mappings {
			id := parseHexID(hexID)
			fullName := "packet_" + packetName
			result[fullName] = id
		}
	}
	return result
}

func parseHexID(text string) int {
	text = strings.TrimPrefix(text, "0x")
	value := 0
	for _, character := range text {
		value <<= 4
		switch {
		case character >= '0' && character <= '9':
			value |= int(character - '0')
		case character >= 'a' && character <= 'f':
			value |= int(character-'a') + 10
		case character >= 'A' && character <= 'F':
			value |= int(character-'A') + 10
		default:
			return -1
		}
	}
	return value
}

func goPacketName(prismarineName string) string {
	trimmed := strings.TrimPrefix(prismarineName, "packet_")
	return pascalCase(trimmed)
}

func pascalCase(input string) string {
	var builder strings.Builder
	upperNext := true
	for _, character := range input {
		switch {
		case character == '_' || character == '-' || character == ' ':
			upperNext = true
		case unicode.IsLetter(character) || unicode.IsDigit(character):
			if upperNext {
				builder.WriteRune(unicode.ToUpper(character))
				upperNext = false
			} else {
				builder.WriteRune(character)
			}
		}
	}
	return builder.String()
}

func writeFile(path, packageName string, packets []generatedPacket, ids map[string]int) error {
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "// Code generated by tools/codegen/packets. DO NOT EDIT.\n\n")
	fmt.Fprintf(&buf, "package %s\n\n", packageName)

	hasGenerated := false
	for _, packet := range packets {
		if !packet.Skipped {
			hasGenerated = true
			break
		}
	}
	if hasGenerated {
		fmt.Fprintf(&buf, "import %q\n\n", codecImport)
		fmt.Fprintf(&buf, "var _ = codec.NewReader\n\n")
	}

	for _, packet := range packets {
		if packet.Skipped {
			fmt.Fprintf(&buf, "// %s skipped: %s.\n\n", packet.GoName, packet.SkipReason)
			continue
		}
		emitPacketStruct(&buf, packet)
		emitPacketID(&buf, packet, ids)
		emitPacketEncode(&buf, packet)
		emitPacketDecode(&buf, packet)
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("gofmt %s: %w\n--- raw ---\n%s", path, err, buf.String())
	}
	return os.WriteFile(path, formatted, 0o644)
}

func emitPacketStruct(buf *bytes.Buffer, packet generatedPacket) {
	fmt.Fprintf(buf, "type %s struct {\n", packet.GoName)
	for _, field := range packet.Container.Container {
		fmt.Fprintf(buf, "\t%s %s\n", pascalCase(field.Name), goType(field.Type))
	}
	fmt.Fprintf(buf, "}\n\n")
}

func emitPacketID(buf *bytes.Buffer, packet generatedPacket, ids map[string]int) {
	id, ok := ids[packet.Wire]
	if !ok {
		return
	}
	fmt.Fprintf(buf, "func (*%s) PacketID() int32 { return 0x%02X }\n\n", packet.GoName, id)
}

func emitPacketEncode(buf *bytes.Buffer, packet generatedPacket) {
	fmt.Fprintf(buf, "func (packet *%s) Encode(writer *codec.Writer) {\n", packet.GoName)
	for _, field := range packet.Container.Container {
		emitFieldEncode(buf, "packet."+pascalCase(field.Name), field.Type, "\t")
	}
	fmt.Fprintf(buf, "}\n\n")
}

func emitPacketDecode(buf *bytes.Buffer, packet generatedPacket) {
	fmt.Fprintf(buf, "func (packet *%s) Decode(reader *codec.Reader) error {\n", packet.GoName)
	fmt.Fprintf(buf, "\tvar err error\n")
	fmt.Fprintf(buf, "\t_ = err\n")
	for _, field := range packet.Container.Container {
		emitFieldDecode(buf, "packet."+pascalCase(field.Name), field.Type, "\t")
	}
	fmt.Fprintf(buf, "\treturn nil\n}\n\n")
}

func goType(ref *typeRef) string {
	switch ref.Kind {
	case "primitive":
		return primitiveGoType(ref.Primitive)
	case "buffer":
		return "[]byte"
	case "rest":
		return "[]byte"
	case "option":
		return "*" + goType(ref.Inner)
	case "array":
		return "[]" + goType(ref.Inner)
	}
	return "any"
}

func primitiveGoType(name string) string {
	switch name {
	case "varint":
		return "int32"
	case "varlong":
		return "int64"
	case "u8":
		return "uint8"
	case "i8":
		return "int8"
	case "u16":
		return "uint16"
	case "i16":
		return "int16"
	case "u32":
		return "uint32"
	case "i32":
		return "int32"
	case "u64":
		return "uint64"
	case "i64":
		return "int64"
	case "bool":
		return "bool"
	case "f32":
		return "float32"
	case "f64":
		return "float64"
	case "UUID":
		return "codec.UUID"
	case "string":
		return "string"
	}
	return "any"
}

func emitFieldEncode(buf *bytes.Buffer, accessor string, ref *typeRef, indent string) {
	switch ref.Kind {
	case "primitive":
		emitPrimitiveEncode(buf, accessor, ref.Primitive, indent)
	case "buffer":
		fmt.Fprintf(buf, "%swriter.ByteArray(%s)\n", indent, accessor)
	case "rest":
		fmt.Fprintf(buf, "%swriter.AppendBytes(%s)\n", indent, accessor)
	case "option":
		fmt.Fprintf(buf, "%sif %s != nil {\n", indent, accessor)
		fmt.Fprintf(buf, "%s\twriter.Bool(true)\n", indent)
		emitFieldEncode(buf, "(*"+accessor+")", ref.Inner, indent+"\t")
		fmt.Fprintf(buf, "%s} else {\n", indent)
		fmt.Fprintf(buf, "%s\twriter.Bool(false)\n", indent)
		fmt.Fprintf(buf, "%s}\n", indent)
	case "array":
		fmt.Fprintf(buf, "%swriter.VarInt(int32(len(%s)))\n", indent, accessor)
		fmt.Fprintf(buf, "%sfor _, item := range %s {\n", indent, accessor)
		emitFieldEncode(buf, "item", ref.Inner, indent+"\t")
		fmt.Fprintf(buf, "%s}\n", indent)
	}
}

func emitPrimitiveEncode(buf *bytes.Buffer, accessor, primitive, indent string) {
	switch primitive {
	case "varint":
		fmt.Fprintf(buf, "%swriter.VarInt(%s)\n", indent, accessor)
	case "varlong":
		fmt.Fprintf(buf, "%swriter.VarLong(%s)\n", indent, accessor)
	case "u8":
		fmt.Fprintf(buf, "%swriter.Uint8(%s)\n", indent, accessor)
	case "i8":
		fmt.Fprintf(buf, "%swriter.Int8(%s)\n", indent, accessor)
	case "u16":
		fmt.Fprintf(buf, "%swriter.Uint16(%s)\n", indent, accessor)
	case "i16":
		fmt.Fprintf(buf, "%swriter.Int16(%s)\n", indent, accessor)
	case "u32":
		fmt.Fprintf(buf, "%swriter.Uint32(%s)\n", indent, accessor)
	case "i32":
		fmt.Fprintf(buf, "%swriter.Int32(%s)\n", indent, accessor)
	case "u64":
		fmt.Fprintf(buf, "%swriter.Uint64(%s)\n", indent, accessor)
	case "i64":
		fmt.Fprintf(buf, "%swriter.Int64(%s)\n", indent, accessor)
	case "bool":
		fmt.Fprintf(buf, "%swriter.Bool(%s)\n", indent, accessor)
	case "f32":
		fmt.Fprintf(buf, "%swriter.Float32(%s)\n", indent, accessor)
	case "f64":
		fmt.Fprintf(buf, "%swriter.Float64(%s)\n", indent, accessor)
	case "UUID":
		fmt.Fprintf(buf, "%swriter.UUID(%s)\n", indent, accessor)
	case "string":
		fmt.Fprintf(buf, "%swriter.String(%s)\n", indent, accessor)
	}
}

func emitFieldDecode(buf *bytes.Buffer, accessor string, ref *typeRef, indent string) {
	switch ref.Kind {
	case "primitive":
		emitPrimitiveDecode(buf, accessor, ref.Primitive, indent)
	case "buffer":
		fmt.Fprintf(buf, "%sif %s, err = reader.ByteArray(1<<24); err != nil { return err }\n", indent, accessor)
	case "rest":
		fmt.Fprintf(buf, "%s%s = append([]byte(nil), reader.Bytes()...)\n", indent, accessor)
	case "option":
		fmt.Fprintf(buf, "%s{\n", indent)
		fmt.Fprintf(buf, "%s\tpresent, presentErr := reader.Bool()\n", indent)
		fmt.Fprintf(buf, "%s\tif presentErr != nil { return presentErr }\n", indent)
		fmt.Fprintf(buf, "%s\tif present {\n", indent)
		fmt.Fprintf(buf, "%s\t\tvar inner %s\n", indent, goType(ref.Inner))
		emitFieldDecode(buf, "inner", ref.Inner, indent+"\t\t")
		fmt.Fprintf(buf, "%s\t\t%s = &inner\n", indent, accessor)
		fmt.Fprintf(buf, "%s\t}\n", indent)
		fmt.Fprintf(buf, "%s}\n", indent)
	case "array":
		fmt.Fprintf(buf, "%s{\n", indent)
		fmt.Fprintf(buf, "%s\tcount, countErr := reader.VarInt()\n", indent)
		fmt.Fprintf(buf, "%s\tif countErr != nil { return countErr }\n", indent)
		fmt.Fprintf(buf, "%s\t%s = make([]%s, count)\n", indent, accessor, goType(ref.Inner))
		fmt.Fprintf(buf, "%s\tfor i := range int(count) {\n", indent)
		emitFieldDecode(buf, accessor+"[i]", ref.Inner, indent+"\t\t")
		fmt.Fprintf(buf, "%s\t}\n", indent)
		fmt.Fprintf(buf, "%s}\n", indent)
	}
}

func emitPrimitiveDecode(buf *bytes.Buffer, accessor, primitive, indent string) {
	switch primitive {
	case "varint":
		fmt.Fprintf(buf, "%sif %s, err = reader.VarInt(); err != nil { return err }\n", indent, accessor)
	case "varlong":
		fmt.Fprintf(buf, "%sif %s, err = reader.VarLong(); err != nil { return err }\n", indent, accessor)
	case "u8":
		fmt.Fprintf(buf, "%sif %s, err = reader.Uint8(); err != nil { return err }\n", indent, accessor)
	case "i8":
		fmt.Fprintf(buf, "%sif %s, err = reader.Int8(); err != nil { return err }\n", indent, accessor)
	case "u16":
		fmt.Fprintf(buf, "%sif %s, err = reader.Uint16(); err != nil { return err }\n", indent, accessor)
	case "i16":
		fmt.Fprintf(buf, "%sif %s, err = reader.Int16(); err != nil { return err }\n", indent, accessor)
	case "u32":
		fmt.Fprintf(buf, "%sif %s, err = reader.Uint32(); err != nil { return err }\n", indent, accessor)
	case "i32":
		fmt.Fprintf(buf, "%sif %s, err = reader.Int32(); err != nil { return err }\n", indent, accessor)
	case "u64":
		fmt.Fprintf(buf, "%sif %s, err = reader.Uint64(); err != nil { return err }\n", indent, accessor)
	case "i64":
		fmt.Fprintf(buf, "%sif %s, err = reader.Int64(); err != nil { return err }\n", indent, accessor)
	case "bool":
		fmt.Fprintf(buf, "%sif %s, err = reader.Bool(); err != nil { return err }\n", indent, accessor)
	case "f32":
		fmt.Fprintf(buf, "%sif %s, err = reader.Float32(); err != nil { return err }\n", indent, accessor)
	case "f64":
		fmt.Fprintf(buf, "%sif %s, err = reader.Float64(); err != nil { return err }\n", indent, accessor)
	case "UUID":
		fmt.Fprintf(buf, "%sif %s, err = reader.UUID(); err != nil { return err }\n", indent, accessor)
	case "string":
		fmt.Fprintf(buf, "%sif %s, err = reader.String(32767); err != nil { return err }\n", indent, accessor)
	}
}
