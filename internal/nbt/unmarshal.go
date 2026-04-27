package nbt

import (
	"errors"
	"fmt"
	"reflect"
)

// Unmarshal decodes a network-format NBT byte slice into the value
// pointed to by target. target must be a non-nil pointer. The mapping
// rules mirror Marshal; missing struct fields keep their Go zero
// value.
func Unmarshal(source []byte, target any) error {
	tag, _, err := Decode(source)
	if err != nil {
		return err
	}
	return assignRoot(target, tag)
}

// UnmarshalNamed mirrors Unmarshal for Anvil-format input; the root
// name is discarded.
func UnmarshalNamed(source []byte, target any) error {
	tag, _, _, err := DecodeNamed(source)
	if err != nil {
		return err
	}
	return assignRoot(target, tag)
}

var tagInterfaceType = reflect.TypeFor[Tag]()

func assignRoot(target any, tag Tag) error {
	pointer := reflect.ValueOf(target)
	if pointer.Kind() != reflect.Pointer || pointer.IsNil() {
		return errors.New("nbt: target must be a non-nil pointer")
	}
	return assignToValue(pointer.Elem(), tag)
}

func assignToValue(targetValue reflect.Value, tag Tag) error {
	if targetValue.Type() == tagInterfaceType {
		targetValue.Set(reflect.ValueOf(tag))
		return nil
	}
	if targetValue.Kind() == reflect.Pointer {
		if targetValue.IsNil() {
			targetValue.Set(reflect.New(targetValue.Type().Elem()))
		}
		return assignToValue(targetValue.Elem(), tag)
	}
	if targetValue.Kind() == reflect.Interface {
		targetValue.Set(reflect.ValueOf(tag))
		return nil
	}

	switch typedTag := tag.(type) {
	case Byte:
		return assignNumeric(targetValue, int64(typedTag))
	case Short:
		return assignNumeric(targetValue, int64(typedTag))
	case Int:
		return assignNumeric(targetValue, int64(typedTag))
	case Long:
		return assignNumeric(targetValue, int64(typedTag))
	case Float:
		return assignFloat(targetValue, float64(typedTag))
	case Double:
		return assignFloat(targetValue, float64(typedTag))
	case String:
		if targetValue.Kind() != reflect.String {
			return fmt.Errorf("nbt: cannot assign String to %s", targetValue.Kind())
		}
		targetValue.SetString(string(typedTag))
		return nil
	case ByteArray:
		return assignTypedSlice(targetValue, reflect.ValueOf([]byte(typedTag)))
	case IntArray:
		return assignTypedSlice(targetValue, reflect.ValueOf([]int32(typedTag)))
	case LongArray:
		return assignTypedSlice(targetValue, reflect.ValueOf([]int64(typedTag)))
	case List:
		return assignList(targetValue, typedTag)
	case Compound:
		return assignCompound(targetValue, typedTag)
	}
	return fmt.Errorf("%w: %T", ErrUnsupportedTag, tag)
}

func assignNumeric(targetValue reflect.Value, value int64) error {
	switch targetValue.Kind() {
	case reflect.Bool:
		targetValue.SetBool(value != 0)
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		targetValue.SetInt(value)
	default:
		return fmt.Errorf("nbt: cannot assign integer to %s", targetValue.Kind())
	}
	return nil
}

func assignFloat(targetValue reflect.Value, value float64) error {
	switch targetValue.Kind() {
	case reflect.Float32, reflect.Float64:
		targetValue.SetFloat(value)
		return nil
	}
	return fmt.Errorf("nbt: cannot assign float to %s", targetValue.Kind())
}

func assignTypedSlice(targetValue reflect.Value, source reflect.Value) error {
	if targetValue.Kind() != reflect.Slice {
		return fmt.Errorf("nbt: cannot assign %s to %s", source.Type(), targetValue.Type())
	}
	if !source.Type().ConvertibleTo(targetValue.Type()) {
		return fmt.Errorf("nbt: cannot convert %s to %s", source.Type(), targetValue.Type())
	}
	targetValue.Set(source.Convert(targetValue.Type()))
	return nil
}

func assignList(targetValue reflect.Value, source List) error {
	if targetValue.Kind() != reflect.Slice {
		return fmt.Errorf("nbt: cannot assign List to %s", targetValue.Kind())
	}
	result := reflect.MakeSlice(targetValue.Type(), len(source.Items), len(source.Items))
	for i, item := range source.Items {
		if err := assignToValue(result.Index(i), item); err != nil {
			return fmt.Errorf("list[%d]: %w", i, err)
		}
	}
	targetValue.Set(result)
	return nil
}

func assignCompound(targetValue reflect.Value, source Compound) error {
	switch targetValue.Kind() {
	case reflect.Struct:
		return assignCompoundToStruct(targetValue, source)
	case reflect.Map:
		return assignCompoundToMap(targetValue, source)
	}
	return fmt.Errorf("nbt: cannot assign Compound to %s", targetValue.Kind())
}

func assignCompoundToStruct(targetValue reflect.Value, source Compound) error {
	structType := targetValue.Type()
	for fieldIndex := range structType.NumField() {
		field := structType.Field(fieldIndex)
		if !field.IsExported() {
			continue
		}
		name, _ := parseStructTag(field)
		if name == "-" {
			continue
		}
		tag, ok := source[name]
		if !ok {
			continue
		}
		if err := assignToValue(targetValue.Field(fieldIndex), tag); err != nil {
			return fmt.Errorf("field %s: %w", name, err)
		}
	}
	return nil
}

func assignCompoundToMap(targetValue reflect.Value, source Compound) error {
	if targetValue.Type().Key().Kind() != reflect.String {
		return errors.New("nbt: map key must be string")
	}
	if targetValue.IsNil() {
		targetValue.Set(reflect.MakeMap(targetValue.Type()))
	}
	elementType := targetValue.Type().Elem()
	for key, tag := range source {
		elementValue := reflect.New(elementType).Elem()
		if err := assignToValue(elementValue, tag); err != nil {
			return fmt.Errorf("key %q: %w", key, err)
		}
		targetValue.SetMapIndex(reflect.ValueOf(key), elementValue)
	}
	return nil
}
