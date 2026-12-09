package octen

import (
	"math"
	"reflect"
	"strconv"
	"strings"
)

// paramsValidator is implemented by params whose required input is not a plain query string.
type paramsValidator interface{ validate() error }

// validateParams rejects a blank query (or the endpoint's own missing input) and any NaN or ±Inf
// number before a request is sent: encoding/json refuses non-finite floats with an error that
// names neither field nor value.
func validateParams(v any) error {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Ptr || rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return blankQuery()
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return &ValidationError{Field: "params", Message: "params must be a request struct."}
	}
	if pv, ok := rv.Interface().(paramsValidator); ok {
		if err := pv.validate(); err != nil {
			return err
		}
	} else if q, ok := jsonField(rv, "query"); !ok || q.Kind() != reflect.String || strings.TrimSpace(q.String()) == "" {
		return blankQuery()
	}
	return checkFinite(rv, "")
}

func isBlank(s *string) bool { return s == nil || strings.TrimSpace(*s) == "" }

func blankQuery() error {
	return &ValidationError{Field: "query", Message: "query is required and must be a non-empty string."}
}

// jsonField finds the exported struct field serialised under name.
func jsonField(rv reflect.Value, name string) (reflect.Value, bool) {
	t := rv.Type()
	for i := 0; i < t.NumField(); i++ {
		if f := t.Field(i); f.IsExported() && jsonName(f) == name {
			return rv.Field(i), true
		}
	}
	return reflect.Value{}, false
}

func jsonName(f reflect.StructField) string {
	name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
	if name == "" {
		return f.Name
	}
	return name
}

func checkFinite(rv reflect.Value, path string) error {
	return checkFiniteOnPath(rv, path, map[visit]struct{}{})
}

// visit identifies a map, slice or pointer on the current path; a slice also needs its length.
type visit struct {
	ptr uintptr
	typ reflect.Type
	n   int
}

// checkFiniteOnPath also refuses a value that contains itself, which would otherwise recurse until
// the stack overflows. A value reached twice by different paths is not a cycle.
func checkFiniteOnPath(rv reflect.Value, path string, onPath map[visit]struct{}) error {
	switch rv.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice:
		if !rv.IsNil() {
			v := visit{ptr: rv.Pointer(), typ: rv.Type()}
			if rv.Kind() == reflect.Slice {
				v.n = rv.Len()
			}
			if _, ok := onPath[v]; ok {
				return &ValidationError{Field: path, Message: path + " contains itself; a request can't contain a cycle."}
			}
			onPath[v] = struct{}{}
			defer delete(onPath, v)
		}
	}
	switch rv.Kind() {
	case reflect.Float32, reflect.Float64:
		if f := rv.Float(); math.IsNaN(f) || math.IsInf(f, 0) {
			return &ValidationError{Field: path, Message: path + " must be a finite number, got " + strconv.FormatFloat(f, 'g', -1, 64) + "."}
		}
	case reflect.Ptr, reflect.Interface:
		if !rv.IsNil() {
			return checkFiniteOnPath(rv.Elem(), path, onPath)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if err := checkFiniteOnPath(rv.Index(i), path+"["+strconv.Itoa(i)+"]", onPath); err != nil {
				return err
			}
		}
	case reflect.Map:
		iter := rv.MapRange()
		for iter.Next() {
			if err := checkFiniteOnPath(iter.Value(), join(path, iter.Key().String()), onPath); err != nil {
				return err
			}
		}
	case reflect.Struct:
		t := rv.Type()
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() || f.Tag.Get("json") == "-" {
				continue
			}
			if err := checkFiniteOnPath(rv.Field(i), join(path, jsonName(f)), onPath); err != nil {
				return err
			}
		}
	}
	return nil
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
