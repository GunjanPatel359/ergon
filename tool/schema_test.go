package tool

import (
	"encoding/json"
	"strings"
	"testing"
)

type probeArgs struct {
	Host  string   `json:"host" jsonschema:"hostname to probe"`
	Port  int      `json:"port,omitempty" jsonschema:"tcp port"`
	Tags  []string `json:"tags,omitempty"`
	Quiet bool     `json:"quiet,omitempty"`
}

type noArgs struct{}

func TestSchemaOfCollapsesNullableUnions(t *testing.T) {
	s := SchemaOf[probeArgs]()

	tags := s["properties"].(map[string]any)["tags"].(map[string]any)
	if got := tags["type"]; got != "array" {
		t.Fatalf("tags type = %#v, want %q — a union type is rejected by strict providers", got, "array")
	}
	if _, ok := tags["items"]; !ok {
		t.Fatal("collapsing the union dropped items")
	}
}

func TestSchemaOfMarksRequiredAndForbidsExtraProperties(t *testing.T) {
	s := SchemaOf[probeArgs]()

	req, _ := json.Marshal(s["required"])
	if string(req) != `["host"]` {
		t.Fatalf("required = %s, want [\"host\"] — only the non-omitempty field", req)
	}
	if s["additionalProperties"] != false {
		t.Fatalf("additionalProperties = %#v, want false", s["additionalProperties"])
	}
}

func TestSchemaOfCarriesDescriptions(t *testing.T) {
	s := SchemaOf[probeArgs]()

	host := s["properties"].(map[string]any)["host"].(map[string]any)
	if got := host["description"]; got != "hostname to probe" {
		t.Fatalf("host description = %#v", got)
	}
}

func TestSchemaOfGivesAnArgumentlessToolAnEmptyPropertyMap(t *testing.T) {
	s := SchemaOf[noArgs]()

	props, ok := s["properties"].(map[string]any)
	if !ok {
		t.Fatalf("properties = %#v, want an empty object — providers reject a schema with none", s["properties"])
	}
	if len(props) != 0 {
		t.Fatalf("properties = %#v, want empty", props)
	}
}

func TestSchemaOfHasNoRefs(t *testing.T) {
	b, err := json.Marshal(SchemaOf[probeArgs]())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := string(b); strings.Contains(got, `"$ref"`) || strings.Contains(got, `"$defs"`) {
		t.Fatalf("schema contains a reference, which strict providers reject: %s", got)
	}
}
