package tool

import (
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// SchemaOf reflects A into a JSON Schema a strict provider will accept.
// It panics if A cannot be represented, which is a programming error.
func SchemaOf[A any]() map[string]any {
	s, err := jsonschema.For[A](nil)
	if err != nil {
		panic(fmt.Sprintf("tool: cannot build a schema for %T: %v", *new(A), err))
	}

	b, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Sprintf("tool: cannot marshal the schema for %T: %v", *new(A), err))
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		panic(fmt.Sprintf("tool: cannot read back the schema for %T: %v", *new(A), err))
	}

	collapseNullableUnions(m)
	if _, ok := m["properties"]; !ok {
		m["properties"] = map[string]any{}
	}
	return m
}

// collapseNullableUnions rewrites {"type":["null","array"]} to {"type":"array"}.
// The reflector emits the union for every Go slice, map and pointer; strict
// provider modes reject a union type outright.
func collapseNullableUnions(node any) {
	switch n := node.(type) {
	case map[string]any:
		if types, ok := n["type"].([]any); ok {
			if only := soleNonNull(types); only != "" {
				n["type"] = only
			}
		}
		for _, v := range n {
			collapseNullableUnions(v)
		}
	case []any:
		for _, v := range n {
			collapseNullableUnions(v)
		}
	}
}

func soleNonNull(types []any) string {
	var found string
	for _, t := range types {
		s, ok := t.(string)
		if !ok {
			return ""
		}
		if s == "null" {
			continue
		}
		if found != "" {
			return "" // a genuine union; leave it and let the provider complain
		}
		found = s
	}
	return found
}
