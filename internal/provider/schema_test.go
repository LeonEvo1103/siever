package provider_test

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"siever/internal/filter"
	"siever/internal/mutant"
	"siever/internal/proof"
)

func TestStrictSchemas(t *testing.T) {
	var check func(json.RawMessage)
	check = func(raw json.RawMessage) {
		var s struct {
			Type       string
			Additional *bool `json:"additionalProperties"`
			Properties map[string]json.RawMessage
			Required   []string
			Items      json.RawMessage
		}
		if err := json.Unmarshal(raw, &s); err != nil {
			t.Fatal(err)
		}
		switch s.Type {
		case "object":
			slices.Sort(s.Required)
			if s.Additional == nil || *s.Additional || !slices.Equal(s.Required, slices.Sorted(maps.Keys(s.Properties))) {
				t.Fatalf("object fails strict mode: %s", raw)
			}
			for _, field := range s.Properties {
				check(field)
			}
		case "array":
			check(s.Items)
		case "string", "boolean", "integer":
		default:
			t.Fatal(s.Type)
		}
	}
	check(mutant.Schema)
	check(filter.Schema)
	check(proof.Schema)
}
