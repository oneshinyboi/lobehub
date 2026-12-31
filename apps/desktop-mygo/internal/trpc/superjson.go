package trpc

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

// UndefinedType is the Go representation of JavaScript's undefined value in a
// superjson envelope.
type UndefinedType struct{}

// Undefined is the canonical undefined value produced by UnmarshalSuperJSON.
var Undefined = UndefinedType{}

// IsUndefined reports whether v represents JavaScript undefined.
func IsUndefined(v any) bool {
	_, ok := v.(UndefinedType)
	return ok
}

var (
	timeType        = reflect.TypeOf(time.Time{})
	rawMessageType  = reflect.TypeOf(json.RawMessage(nil))
	jsonNumberType  = reflect.TypeOf(json.Number(""))
	undefinedGoType = reflect.TypeOf(UndefinedType{})
)

type superJSONEnvelope struct {
	JSON json.RawMessage `json:"json"`
	Meta *superJSONMeta  `json:"meta,omitempty"`
}

type superJSONMeta struct {
	Values any `json:"values"`
	V      int `json:"v"`
}

type superJSONAnnotations struct {
	root   []string
	nested map[string][]string
}

func (a *superJSONAnnotations) add(path []string, kind string) {
	if len(path) == 0 {
		a.root = append(a.root, kind)
		return
	}
	if a.nested == nil {
		a.nested = make(map[string][]string)
	}
	key := stringifySuperJSONPath(path)
	a.nested[key] = append(a.nested[key], kind)
}

func (a *superJSONAnnotations) empty() bool {
	return len(a.root) == 0 && len(a.nested) == 0
}

// MarshalSuperJSON encodes v as a superjson envelope ({"json": ..., "meta": ...}).
// Go time.Time values become superjson Dates and Undefined becomes superjson
// undefined. A json.RawMessage is embedded as raw JSON.
func MarshalSuperJSON(v any) ([]byte, error) {
	if raw, ok := v.(json.RawMessage); ok {
		if len(raw) == 0 {
			return []byte(`{"json":null}`), nil
		}
		if !json.Valid(raw) {
			return nil, fmt.Errorf("superjson: invalid raw JSON")
		}
		return []byte(`{"json":` + string(raw) + `}`), nil
	}

	encoder := &superJSONEncoder{}
	plain, err := encoder.encode(reflect.ValueOf(v), nil)
	if err != nil {
		return nil, err
	}
	jsonBytes, err := json.Marshal(plain)
	if err != nil {
		return nil, fmt.Errorf("superjson: encode value: %w", err)
	}
	envelope := superJSONEnvelope{JSON: jsonBytes}
	if !encoder.annotations.empty() {
		var values any = encoder.annotations.nested
		if len(encoder.annotations.root) > 0 {
			if len(encoder.annotations.nested) > 0 {
				return nil, fmt.Errorf("superjson: cannot mix root and nested annotations")
			}
			values = encoder.annotations.root
		}
		envelope.Meta = &superJSONMeta{Values: values, V: 1}
	}
	out, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("superjson: encode envelope: %w", err)
	}
	return out, nil
}

// UnmarshalSuperJSON decodes a superjson envelope ({"json": ..., "meta": ...})
// into Go values. Meta-annotated Dates become time.Time and undefined becomes
// Undefined.
func UnmarshalSuperJSON(data []byte) (any, error) {
	var envelope struct {
		JSON json.RawMessage `json:"json"`
		Meta json.RawMessage `json:"meta"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("superjson: invalid envelope: %w", err)
	}
	if envelope.JSON == nil {
		return nil, fmt.Errorf("superjson: envelope is missing the json field")
	}
	var value any
	if err := json.Unmarshal(envelope.JSON, &value); err != nil {
		return nil, fmt.Errorf("superjson: decode json payload: %w", err)
	}
	if len(envelope.Meta) == 0 || string(envelope.Meta) == "null" {
		return value, nil
	}
	var meta struct {
		Values json.RawMessage `json:"values"`
	}
	if err := json.Unmarshal(envelope.Meta, &meta); err != nil {
		return nil, fmt.Errorf("superjson: decode meta: %w", err)
	}
	if len(meta.Values) == 0 || string(meta.Values) == "null" {
		return value, nil
	}
	var valuesNode any
	if err := json.Unmarshal(meta.Values, &valuesNode); err != nil {
		return nil, fmt.Errorf("superjson: decode meta.values: %w", err)
	}
	var annotations []superJSONAnnotation
	if err := collectSuperJSONAnnotations(valuesNode, nil, &annotations); err != nil {
		return nil, err
	}
	var err error
	for _, annotation := range annotations {
		value, err = applySuperJSONAnnotation(value, annotation.path, annotation.kinds)
		if err != nil {
			return nil, err
		}
	}
	return value, nil
}

type superJSONEncoder struct {
	annotations superJSONAnnotations
}

func (e *superJSONEncoder) encode(rv reflect.Value, path []string) (any, error) {
	if !rv.IsValid() {
		return nil, nil
	}
	for rv.Kind() == reflect.Interface || rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, nil
		}
		rv = rv.Elem()
	}
	if rv.Type() == timeType {
		t := rv.Interface().(time.Time)
		e.annotations.add(path, "Date")
		// Same shape as JavaScript Date#toISOString.
		return t.UTC().Format("2006-01-02T15:04:05.000Z"), nil
	}
	if rv.Type() == undefinedGoType {
		e.annotations.add(path, "undefined")
		return nil, nil
	}
	if rv.Type() == rawMessageType {
		raw := rv.Bytes()
		if len(raw) == 0 {
			return nil, nil
		}
		var parsed any
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&parsed); err != nil {
			return nil, fmt.Errorf("superjson: invalid raw JSON: %w", err)
		}
		return e.encode(reflect.ValueOf(parsed), path)
	}
	if rv.Type() == jsonNumberType {
		return rv.Interface(), nil
	}
	if rv.CanInterface() {
		if marshaler, ok := rv.Interface().(json.Marshaler); ok {
			encoded, err := marshaler.MarshalJSON()
			if err != nil {
				return nil, fmt.Errorf("superjson: marshal %s: %w", rv.Type(), err)
			}
			var parsed any
			decoder := json.NewDecoder(bytes.NewReader(encoded))
			decoder.UseNumber()
			if err := decoder.Decode(&parsed); err != nil {
				return nil, fmt.Errorf("superjson: invalid JSON from %s: %w", rv.Type(), err)
			}
			return e.encode(reflect.ValueOf(parsed), path)
		}
		if textMarshaler, ok := rv.Interface().(encoding.TextMarshaler); ok {
			encoded, err := textMarshaler.MarshalText()
			if err != nil {
				return nil, fmt.Errorf("superjson: marshal text %s: %w", rv.Type(), err)
			}
			return string(encoded), nil
		}
	}
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return rv.Uint(), nil
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		switch {
		case math.IsNaN(f):
			e.annotations.add(path, "number")
			return "NaN", nil
		case math.IsInf(f, 1):
			e.annotations.add(path, "number")
			return "Infinity", nil
		case math.IsInf(f, -1):
			e.annotations.add(path, "number")
			return "-Infinity", nil
		default:
			return f, nil
		}
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.Type().Elem().Kind() == reflect.Uint8 {
			// encoding/json encodes []byte as base64 text.
			return rv.Interface(), nil
		}
		out := make([]any, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			item, err := e.encode(rv.Index(i), extendPath(path, strconv.Itoa(i)))
			if err != nil {
				return nil, err
			}
			out[i] = item
		}
		return out, nil
	case reflect.Map:
		if rv.IsNil() {
			return nil, nil
		}
		out := make(map[string]any, rv.Len())
		iterator := rv.MapRange()
		for iterator.Next() {
			key, err := mapKeyString(iterator.Key())
			if err != nil {
				return nil, err
			}
			item, err := e.encode(iterator.Value(), extendPath(path, key))
			if err != nil {
				return nil, err
			}
			out[key] = item
		}
		return out, nil
	case reflect.Struct:
		return e.encodeStruct(rv, path)
	default:
		return nil, fmt.Errorf("superjson: unsupported Go type %s", rv.Type())
	}
}

func (e *superJSONEncoder) encodeStruct(rv reflect.Value, path []string) (any, error) {
	out := make(map[string]any)
	structType := rv.Type()
	for i := 0; i < structType.NumField(); i++ {
		fieldType := structType.Field(i)
		if fieldType.PkgPath != "" && !fieldType.Anonymous {
			continue
		}
		fieldValue := rv.Field(i)
		if !fieldValue.CanInterface() {
			continue
		}
		tag := fieldType.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, options := parseJSONTag(tag)
		if fieldType.Anonymous && name == "" {
			embedded := fieldValue
			for embedded.Kind() == reflect.Pointer {
				if embedded.IsNil() {
					embedded = reflect.Value{}
					break
				}
				embedded = embedded.Elem()
			}
			if embedded.IsValid() && embedded.Kind() == reflect.Struct && embedded.Type() != timeType {
				embeddedValue, err := e.encodeStruct(embedded, path)
				if err != nil {
					return nil, err
				}
				for key, value := range embeddedValue.(map[string]any) {
					out[key] = value
				}
				continue
			}
		}
		if name == "" {
			name = fieldType.Name
		}
		if strings.Contains(options, "omitempty") && isEmptyValue(fieldValue) {
			continue
		}
		value, err := e.encode(fieldValue, extendPath(path, name))
		if err != nil {
			return nil, err
		}
		out[name] = value
	}
	return out, nil
}

func parseJSONTag(tag string) (string, string) {
	name, rest, _ := strings.Cut(tag, ",")
	return name, rest
}

func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	default:
		return false
	}
}

func mapKeyString(key reflect.Value) (string, error) {
	switch key.Kind() {
	case reflect.String:
		return key.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(key.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return strconv.FormatUint(key.Uint(), 10), nil
	}
	if key.CanInterface() {
		if textMarshaler, ok := key.Interface().(encoding.TextMarshaler); ok {
			encoded, err := textMarshaler.MarshalText()
			if err != nil {
				return "", fmt.Errorf("superjson: map key %s: %w", key.Type(), err)
			}
			return string(encoded), nil
		}
	}
	return "", fmt.Errorf("superjson: unsupported map key type %s", key.Type())
}

func extendPath(path []string, segment string) []string {
	out := make([]string, len(path)+1)
	copy(out, path)
	out[len(path)] = segment
	return out
}

func escapeSuperJSONPathSegment(segment string) string {
	if !strings.ContainsAny(segment, `\.`) {
		return segment
	}
	segment = strings.ReplaceAll(segment, `\`, `\\`)
	segment = strings.ReplaceAll(segment, `.`, `\.`)
	return segment
}

func stringifySuperJSONPath(path []string) string {
	parts := make([]string, len(path))
	for i, segment := range path {
		parts[i] = escapeSuperJSONPathSegment(segment)
	}
	return strings.Join(parts, ".")
}

func parseSuperJSONPath(path string) ([]string, error) {
	if !strings.Contains(path, `\`) {
		return strings.Split(path, "."), nil
	}
	var segments []string
	var current strings.Builder
	for i := 0; i < len(path); i++ {
		ch := path[i]
		if ch == '\\' {
			if i+1 >= len(path) {
				return nil, fmt.Errorf("superjson: invalid path %q", path)
			}
			next := path[i+1]
			if next != '\\' && next != '.' {
				return nil, fmt.Errorf("superjson: invalid path %q", path)
			}
			current.WriteByte(next)
			i++
			continue
		}
		if ch == '.' {
			segments = append(segments, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(ch)
	}
	segments = append(segments, current.String())
	return segments, nil
}

type superJSONAnnotation struct {
	path  []string
	kinds []string
}

func collectSuperJSONAnnotations(node any, prefix []string, out *[]superJSONAnnotation) error {
	switch typed := node.(type) {
	case []any:
		kinds := make([]string, 0, len(typed))
		for _, item := range typed {
			kind, ok := item.(string)
			if !ok {
				return fmt.Errorf("superjson: invalid type annotation %v", item)
			}
			kinds = append(kinds, kind)
		}
		*out = append(*out, superJSONAnnotation{
			path:  append([]string(nil), prefix...),
			kinds: kinds,
		})
		return nil
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			segments, err := parseSuperJSONPath(key)
			if err != nil {
				return err
			}
			nextPath := make([]string, 0, len(prefix)+len(segments))
			nextPath = append(nextPath, prefix...)
			nextPath = append(nextPath, segments...)
			if err := collectSuperJSONAnnotations(typed[key], nextPath, out); err != nil {
				return err
			}
		}
		return nil
	case nil:
		return nil
	default:
		return fmt.Errorf("superjson: unsupported meta.values node %T", node)
	}
}

func applySuperJSONAnnotation(root any, path []string, kinds []string) (any, error) {
	return setSuperJSONPath(root, path, func(value any) (any, error) {
		for _, kind := range kinds {
			switch kind {
			case "Date":
				text, ok := value.(string)
				if !ok {
					return nil, fmt.Errorf("superjson: Date annotation applied to %T", value)
				}
				parsed, err := time.Parse(time.RFC3339Nano, text)
				if err != nil {
					return nil, fmt.Errorf("superjson: invalid Date %q: %w", text, err)
				}
				value = parsed
			case "undefined":
				value = Undefined
			case "number":
				text, ok := value.(string)
				if !ok {
					return nil, fmt.Errorf("superjson: number annotation applied to %T", value)
				}
				parsed, err := strconv.ParseFloat(text, 64)
				if err != nil {
					return nil, fmt.Errorf("superjson: invalid number %q: %w", text, err)
				}
				value = parsed
			case "bigint", "regexp", "set", "map", "URL", "Error":
				// Left as the decoded JSON representation; the client only maps
				// Date, undefined and the superjson number annotations to Go types.
			default:
				// Unknown annotations are left untouched.
			}
		}
		return value, nil
	})
}

func setSuperJSONPath(node any, path []string, transform func(any) (any, error)) (any, error) {
	if len(path) == 0 {
		return transform(node)
	}
	segment := path[0]
	switch container := node.(type) {
	case map[string]any:
		child, ok := container[segment]
		if !ok {
			return nil, fmt.Errorf("superjson: annotation path %q does not exist", strings.Join(path, "."))
		}
		updated, err := setSuperJSONPath(child, path[1:], transform)
		if err != nil {
			return nil, err
		}
		container[segment] = updated
		return container, nil
	case []any:
		index, err := strconv.Atoi(segment)
		if err != nil || index < 0 || index >= len(container) {
			return nil, fmt.Errorf("superjson: invalid array index %q in annotation path", segment)
		}
		updated, err := setSuperJSONPath(container[index], path[1:], transform)
		if err != nil {
			return nil, err
		}
		container[index] = updated
		return container, nil
	default:
		return nil, fmt.Errorf("superjson: cannot apply annotation inside %T", node)
	}
}
