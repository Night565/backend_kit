package config

import (
	"fmt"
	"reflect"
	"strconv"
	"time"
)

var (
	durationType = reflect.TypeOf(time.Duration(0))
	timeType     = reflect.TypeOf(time.Time{})
)

// applyEnv walks a configuration struct and overrides fields that carry an
// "env" tag. Nested structs are visited recursively; nil pointers are left
// untouched so optional sections stay absent.
func applyEnv(value reflect.Value, prefix string, lookup func(string) (string, bool)) error {
	switch value.Kind() {
	case reflect.Ptr:
		if value.IsNil() {
			return nil
		}
		return applyEnv(value.Elem(), prefix, lookup)

	case reflect.Struct:
		typ := value.Type()
		if typ == timeType {
			return nil
		}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			if field.PkgPath != "" { // unexported
				continue
			}
			fieldValue := value.Field(i)
			if !fieldValue.CanSet() {
				continue
			}

			name := field.Tag.Get("env")
			if name == "" {
				if err := applyEnv(fieldValue, prefix, lookup); err != nil {
					return err
				}
				continue
			}

			envName := prefix + name
			raw, ok := lookup(envName)
			if !ok {
				continue
			}
			if err := setFromString(fieldValue, raw); err != nil {
				return fmt.Errorf("config: env %s: %w", envName, err)
			}
		}
		return nil

	default:
		return nil
	}
}

func setFromString(value reflect.Value, raw string) error {
	if value.Kind() == reflect.Ptr {
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		return setFromString(value.Elem(), raw)
	}

	if value.Type() == durationType {
		duration, err := time.ParseDuration(raw)
		if err != nil {
			return fmt.Errorf("expected duration such as 5s: %w", err)
		}
		value.SetInt(int64(duration))
		return nil
	}

	switch value.Kind() {
	case reflect.String:
		value.SetString(raw)

	case reflect.Bool:
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return fmt.Errorf("expected boolean: %w", err)
		}
		value.SetBool(parsed)

	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		parsed, err := strconv.ParseInt(raw, 10, value.Type().Bits())
		if err != nil {
			return fmt.Errorf("expected integer: %w", err)
		}
		value.SetInt(parsed)

	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		parsed, err := strconv.ParseUint(raw, 10, value.Type().Bits())
		if err != nil {
			return fmt.Errorf("expected unsigned integer: %w", err)
		}
		value.SetUint(parsed)

	case reflect.Float32, reflect.Float64:
		parsed, err := strconv.ParseFloat(raw, value.Type().Bits())
		if err != nil {
			return fmt.Errorf("expected number: %w", err)
		}
		value.SetFloat(parsed)

	default:
		return fmt.Errorf("unsupported field type %s", value.Type())
	}
	return nil
}
