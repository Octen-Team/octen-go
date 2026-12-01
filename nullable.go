package octen

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
)

// Nullable is a field of an update request with three states: the zero value leaves the field
// unchanged and is not sent, Null sends null to clear it, and Value sends v.
type Nullable[T any] struct {
	value T
	set   bool
	null  bool
}

// Null returns a Nullable that sends null.
func Null[T any]() Nullable[T] { return Nullable[T]{set: true, null: true} }

// Value returns a Nullable that sends v. A nil slice or map is sent as [] or {}, not null.
func Value[T any](v T) Nullable[T] { return Nullable[T]{value: v, set: true} }

// IsSet reports whether the field is sent, as a value or as null.
func (n Nullable[T]) IsSet() bool { return n.set }

// IsNull reports whether the field is sent as null.
func (n Nullable[T]) IsNull() bool { return n.set && n.null }

// Get returns the value and true when the field is sent with a value.
func (n Nullable[T]) Get() (T, bool) { return n.value, n.set && !n.null }

// MarshalJSON encodes null or the value; an unset field is left out by the struct holding it.
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if !n.set || n.null {
		return []byte("null"), nil
	}
	rv := reflect.ValueOf(&n.value).Elem()
	switch {
	case rv.Kind() == reflect.Slice && rv.IsNil():
		return []byte("[]"), nil
	case rv.Kind() == reflect.Map && rv.IsNil():
		return []byte("{}"), nil
	}
	return marshalNoEscape(n.value)
}

// UnmarshalJSON reads null as Null and any other value as Value; a field absent from the JSON
// stays unset, so a saved patch decodes back to the same three states.
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	if string(bytes.TrimSpace(b)) == "null" {
		*n = Null[T]()
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*n = Value(v)
	return nil
}

func (n Nullable[T]) unset() bool { return !n.set }

// nullableElem lets the contract test see the type a Nullable carries.
func (Nullable[T]) nullableElem() reflect.Type { return reflect.TypeOf((*T)(nil)).Elem() }

type unsetter interface{ unset() bool }

// marshalObject encodes the exported fields of struct v in order, leaving out unset Nullable
// fields and empty omitempty ones; Go 1.22 has no omitzero to do this with tags.
func marshalObject(v any) ([]byte, error) {
	rv := reflect.ValueOf(v)
	var buf bytes.Buffer
	buf.WriteByte('{')
	first := true
	for i := 0; i < rv.NumField(); i++ {
		f := rv.Type().Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" {
			continue
		}
		fv := rv.Field(i)
		if u, ok := fv.Interface().(unsetter); ok && u.unset() {
			continue
		}
		if hasJSONOption(opts, "omitempty") && isEmptyJSON(fv) {
			continue
		}
		b, err := marshalNoEscape(fv.Interface())
		if err != nil {
			return nil, err
		}
		if !first {
			buf.WriteByte(',')
		}
		first = false
		key, _ := json.Marshal(name)
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(b)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func hasJSONOption(opts, want string) bool {
	for _, o := range strings.Split(opts, ",") {
		if o == want {
			return true
		}
	}
	return false
}

// isEmptyJSON matches the values encoding/json leaves out for omitempty.
func isEmptyJSON(v reflect.Value) bool {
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
	}
	return false
}

// marshalNoEscape matches encodeBody, which does not escape <, > and & either.
func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
