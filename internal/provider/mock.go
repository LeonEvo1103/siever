package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"siever/internal/mutant"
)

// Mock replays an optional JSON fixture. Without one, it makes deterministic
// single-line edits for offline smoke tests. It never claims equivalence.
type Mock struct{ Fixture string }

func (m Mock) Complete(_ context.Context, req Request) (json.RawMessage, error) {
	if m.Fixture != "" {
		b, err := os.ReadFile(m.Fixture)
		if err != nil {
			return nil, err
		}
		var fixture map[string]json.RawMessage
		if err := json.Unmarshal(b, &fixture); err != nil {
			return nil, err
		}
		if field, ok := fixture[req.Name]; ok {
			return json.Marshal(map[string]json.RawMessage{req.Name: field})
		}
		if req.Name != "reviews" {
			return nil, fmt.Errorf("missing %s fixture", req.Name)
		}
	}
	input := []byte(req.Prompt[strings.LastIndex(req.Prompt, "\n")+1:])
	if req.Name == "reviews" {
		var in struct{ Survivors []struct{ ID int } }
		if err := json.Unmarshal(input, &in); err != nil {
			return nil, err
		}
		var reviews []map[string]any
		for _, s := range in.Survivors {
			reviews = append(reviews, map[string]any{"id": s.ID, "equivalent": false, "reason": "Mock review retains all survivors.", "trigger": "Exercise the changed expression.", "missing_test": "Assert its original result."})
		}
		return json.Marshal(map[string]any{"reviews": reviews})
	}
	var in mutant.Input
	if err := json.Unmarshal(input, &in); err != nil {
		return nil, err
	}
	edits := map[string]string{
		"<=": "<", ">=": ">", "==": "!=", "!=": "==", "<": "<=", ">": ">=",
		"true": "false", "false": "true", "0": "1", "1": "0", " + ": " - ", " - ": " + ",
	}
	token := regexp.MustCompile(`<=|>=|==|!=|<|>| [+-] |\b(true|false|0|1)\b`)
	items := []mutant.Mutant{}
	for _, s := range in.Sources {
		for i, line := range strings.Split(s.Code, "\n") {
			if len(items) >= in.Count {
				break
			}
			loc := token.FindStringIndex(line)
			if loc == nil {
				continue
			}
			repl := edits[line[loc[0]:loc[1]]]
			items = append(items, mutant.Mutant{
				File: s.File, LineHint: s.First + i, Original: line, Mutated: line[:loc[0]] + repl + line[loc[1]:],
				Category: "boundary", Severity: "medium", Title: "Mock boundary change", Explanation: "Changes the result of an expression.",
			})
		}
	}
	return json.Marshal(map[string]any{"mutants": items})
}
