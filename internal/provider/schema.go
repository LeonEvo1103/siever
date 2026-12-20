package provider

import (
	"fmt"
	"slices"
)

// shape checks the subset used by our two strict schemas. Typed decoding
// subsequently checks scalar types and rejects unknown fields.
type shape struct {
	Type       string           `json:"type"`
	Properties map[string]shape `json:"properties"`
	Items      *shape           `json:"items"`
	Enum       []string         `json:"enum"`
}

func (s shape) check(path string, v any) error {
	if v == nil {
		return fmt.Errorf("missing or null %s", path)
	}
	switch s.Type {
	case "object":
		m, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("expected object at %s", path)
		}
		for k, sub := range s.Properties {
			if err := sub.check(path+"."+k, m[k]); err != nil {
				return err
			}
		}
		if len(m) != len(s.Properties) {
			return fmt.Errorf("unexpected property at %s", path)
		}
	case "array":
		a, ok := v.([]any)
		if !ok {
			return fmt.Errorf("expected array at %s", path)
		}
		for i, elem := range a {
			if err := s.Items.check(fmt.Sprintf("%s[%d]", path, i), elem); err != nil {
				return err
			}
		}
	case "string":
		if len(s.Enum) > 0 {
			str, ok := v.(string)
			if !ok || !slices.Contains(s.Enum, str) {
				return fmt.Errorf("invalid value at %s", path)
			}
		}
	}
	return nil
}
