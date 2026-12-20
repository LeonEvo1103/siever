package filter

import (
	"context"
	"encoding/json"
	"testing"

	"siever/internal/mutant"
	"siever/internal/provider"
)

type response []Review

func (r response) Complete(context.Context, provider.Request) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"reviews": r})
}

func TestSkepticMustAccountForEverySurvivor(t *testing.T) {
	one := Review{ID: 1, Equivalent: true, Reason: "Both paths return 0."}
	two := Review{ID: 4, Reason: "Output changed.", Trigger: "x=0", MissingTest: "Assert 0."}
	input := []Survivor{{ID: 1}, {ID: 4}}
	for _, bad := range []response{
		{one}, {one, one}, {one, two, one}, {one, {ID: 4, Reason: "Missing trigger"}},
		{{ID: 1, Equivalent: true}, two}, {{ID: 3, Equivalent: true, Reason: "Unknown"}, two},
	} {
		if _, err := Evaluate(t.Context(), bad, mutant.Input{}, input); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	got, err := Evaluate(t.Context(), response{two, one}, mutant.Input{}, input)
	if err != nil || got[1] != one || got[4] != two {
		t.Fatal(got, err)
	}
	if _, err := Evaluate(t.Context(), nil, mutant.Input{}, nil); err != nil {
		t.Error(err)
	}
}
