package nbt

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
)

var ErrUnsupportedKind = errors.New("nbt: unsupported Go kind")

// Marshal converts a Go value to a network-format NBT byte slice.
//
// Mapping rules:
//   - bool                 → TagByte (0/1)
//   - int8 / Byte          → TagByte
//   - int16 / Short        → TagShort
//   - int32 / int / Int    → TagInt
//   - int64 / Long         → TagLong
//   - float32 / Float      → TagFloat
//   - float64 / Double     → TagDouble
//   - string / String      → TagString
//   - []byte / ByteArray   → TagByteArray
//   - []int32 / IntArray   → TagIntArray
//   - []int64 / LongArray  → TagLongArray
//   - other slice types    → TagList (homogeneous element type)
//   - struct               → TagCompound (fields → entries)
//   - map[string]any       → TagCompound
//   - *T                   → encode T (nil at root → error)
//   - already a Tag value  → passed through unchanged
//
// Struct field tag format: `nbt:"name,omitempty"`. A name of "-" skips
// the field. Unexported fields are always skipped.
func Marshal(value any) ([]byte, error) {
	tag, err := buildTag(reflect.ValueOf(value))
	if err != nil {
		return nil, err
	}
	return Encode(tag)
}

// MarshalNamed mirrors Marshal but produces an Anvil-format root.
func MarshalNamed(name string, value any) ([]byte, error) {
	tag, err := buildTag(reflect.ValueOf(value))
	if err != nil {
		return nil, err
	}
	return EncodeNamed(name, tag)
}

func buildTag(reflectValue reflect.Value) (Tag, error) {
	if !reflectValue.IsValid() {
		return nil, errors.New("nbt: invalid value")
	}
	for reflectValue.Kind() == reflect.Pointer {
		if reflectValue.IsNil() {
			return nil, errors.New("nbt: nil pointer at root")
		}
		reflectValue = reflectValue.Elem()
	}
	return tagFromValue(reflectValue)
}

func tagFromValue(reflectValue reflect.Value) (Tag, error) {
	if reflectValue.CanInterface() {
		switch concrete := reflectValue.Interface().(type) {
		case Byte, Short, Int, Long, Float, Double,
			ByteArray, String, IntArray, LongArray, List, Compound:
			return concrete, nil
		}
	}

	switch reflectValue.Kind() {
	case reflect.Bool:
		if reflectValue.Bool() {
			return Byte(1), nil
		}
		return Byte(0), nil
	case reflect.Int8:
		return Byte(reflectValue.Int()), nil
	case reflect.Int16:
		return Short(reflectValue.Int()), nil
	case reflect.Int32, reflect.Int:
		return Int(reflectValue.Int()), nil
	case reflect.Int64:
		return Long(reflectValue.Int()), nil
	case reflect.Float32:
		return Float(reflectValue.Float()), nil
	case reflect.Float64:
		return Double(reflectValue.Float()), nil
	case reflect.String:
		return String(reflectValue.String()), nil
	case reflect.Slice, reflect.Array:
		return tagFromSlice(reflectValue)
	case reflect.Struct:
		return tagFromStruct(reflectValue)
	case reflect.Map:
		return tagFromMap(reflectValue)
	case reflect.Pointer:
		if reflectValue.IsNil() {
			return nil, errors.New("nbt: nil pointer")
		}
		return tagFromValue(reflectValue.Elem())
	case reflect.Interface:
		return tagFromValue(reflectValue.Elem())
	}
	return nil, fmt.Errorf("%w: %s", ErrUnsupportedKind, reflectValue.Kind())
}

func tagFromSlice(reflectValue reflect.Value) (Tag, error) {
	elementType := reflectValue.Type().Elem()
	switch elementType.Kind() {
	case reflect.Uint8:
		result := make(ByteArray, reflectValue.Len())
		for i := range reflectValue.Len() {
			result[i] = byte(reflectValue.Index(i).Uint())
		}
		return result, nil
	case reflect.Int32:
		result := make(IntArray, reflectValue.Len())
		for i := range reflectValue.Len() {
			result[i] = int32(reflectValue.Index(i).Int())
		}
		return result, nil
	case reflect.Int64:
		result := make(LongArray, reflectValue.Len())
		for i := range reflectValue.Len() {
			result[i] = reflectValue.Index(i).Int()
		}
		return result, nil
	}

	items := make([]Tag, 0, reflectValue.Len())
	var elementTagID TagID
	for i := range reflectValue.Len() {
		elementTag, err := tagFromValue(reflectValue.Index(i))
		if err != nil {
			return List{}, err
		}
		if i == 0 {
			elementTagID = tagIDFor(elementTag)
		} else if got := tagIDFor(elementTag); got != elementTagID {
			return List{}, fmt.Errorf("nbt: list elements must share a single tag type (got %s and %s)", elementTagID, got)
		}
		items = append(items, elementTag)
	}
	if len(items) == 0 {
		return List{ElementType: TagEnd, Items: nil}, nil
	}
	return List{ElementType: elementTagID, Items: items}, nil
}

func tagFromStruct(reflectValue reflect.Value) (Tag, error) {
	structType := reflectValue.Type()
	result := Compound{}
	for fieldIndex := range structType.NumField() {
		field := structType.Field(fieldIndex)
		if !field.IsExported() {
			continue
		}
		name, omitEmpty := parseStructTag(field)
		if name == "-" {
			continue
		}
		fieldValue := reflectValue.Field(fieldIndex)
		if omitEmpty && fieldValue.IsZero() {
			continue
		}
		tag, err := tagFromValue(fieldValue)
		if err != nil {
			return nil, fmt.Errorf("nbt: field %s: %w", field.Name, err)
		}
		result[name] = tag
	}
	return result, nil
}

func tagFromMap(reflectValue reflect.Value) (Tag, error) {
	if reflectValue.Type().Key().Kind() != reflect.String {
		return nil, errors.New("nbt: map key must be string")
	}
	result := Compound{}
	iter := reflectValue.MapRange()
	for iter.Next() {
		key := iter.Key().String()
		tag, err := tagFromValue(iter.Value())
		if err != nil {
			return nil, fmt.Errorf("nbt: map key %q: %w", key, err)
		}
		result[key] = tag
	}
	return result, nil
}

func parseStructTag(field reflect.StructField) (string, bool) {
	raw := field.Tag.Get("nbt")
	if raw == "" {
		return field.Name, false
	}
	parts := strings.Split(raw, ",")
	name := parts[0]
	if name == "" {
		name = field.Name
	}
	omitEmpty := false
	for _, modifier := range parts[1:] {
		if modifier == "omitempty" {
			omitEmpty = true
		}
	}
	return name, omitEmpty
}
