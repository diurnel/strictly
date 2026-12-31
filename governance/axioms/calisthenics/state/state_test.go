package state_test

import (
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func structOf(name string, fields ...string) artifact.TypeSpec {
	declared := make(artifact.Fields, 0, len(fields))
	for _, field := range fields {
		declared = append(declared, artifact.FieldSpec{Name: field})
	}
	return artifact.TypeSpec{Name: name, Definition: artifact.Definition{Underlying: artifact.Reference{Shape: artifact.ShapeStruct}, Fields: declared}}
}

func TestDetect(t *testing.T) {
	target := &artifact.Artifact{
		Contents: artifact.Contents{Types: artifact.Types{
			structOf("Pair", "left", "right"),
			structOf("Triple", "a", "b", "c"),
			{Name: "Items", Definition: artifact.Definition{Underlying: artifact.CollectionOf(artifact.Named("", "Item"))}},
		}},
	}

	found := state.Detect(state.Allow(0), target)
	if len(found) != 1 || found[0].Type != "Triple" || !strings.Contains(found[0].Guidance(), "holds 3 instance variables (max 2)") {
		t.Errorf("default limit: got %+v, want only Triple", found)
	}
	if found := state.Detect(state.Allow(3), target); len(found) != 0 {
		t.Errorf("limit 3: got %+v, want none", found)
	}
	if found := state.Detect(state.Allow(1), target); len(found) != 2 {
		t.Errorf("limit 1: got %+v, want Pair and Triple", found)
	}
	if state.Detect(state.Allow(2), nil) != nil {
		t.Error("a nil artifact has no breach")
	}
}
