package branching_test

import (
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/branching"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

func TestDetect(t *testing.T) {
	policy := branching.GuardClausesOnly()

	t.Run("compliant: guard clause with early return (no else)", func(t *testing.T) {
		target := &artifact.Artifact{
			Contents: artifact.Contents{Behaviors: []artifact.Behavior{
				{
					Name: "Discount",
					Body: artifact.Body{Blocks: []artifact.Block{
						{Kind: artifact.BlockIf, At: artifact.Location{Path: "pricing.go", Line: 8}},
					}},
				},
			}},
		}

		if got := branching.Detect(policy, target); len(got) != 0 {
			t.Fatalf("expected 0 breaches, got %d", len(got))
		}
	})

	t.Run("violation: uses else keyword", func(t *testing.T) {
		target := &artifact.Artifact{
			Contents: artifact.Contents{Behaviors: []artifact.Behavior{
				{
					Name: "Discount",
					Body: artifact.Body{Blocks: []artifact.Block{
						{
							Kind:       artifact.BlockIf,
							At:         artifact.Location{Path: "pricing.go", Line: 8},
							ElseBranch: &artifact.Block{Kind: artifact.BlockIf, At: artifact.Location{Path: "pricing.go", Line: 10}},
						},
					}},
				},
			}},
		}

		got := branching.Detect(policy, target)
		if len(got) != 1 {
			t.Fatalf("expected 1 breach, got %d", len(got))
		}
		if got[0].At.Line != 10 {
			t.Errorf("expected breach at else line 10, got %d", got[0].At.Line)
		}
	})
}

func TestDetect_ReportsEveryElseOfAChain(t *testing.T) {
	// if a {} else if b {} else { if c {} else {} }
	lastElse := artifact.Block{
		Kind: artifact.BlockIf,
		At:   artifact.Location{Line: 5},
		Children: []artifact.Block{
			{Kind: artifact.BlockIf, ElseBranch: &artifact.Block{Kind: artifact.BlockIf, At: artifact.Location{Line: 7}}},
		},
	}
	chained := artifact.Block{Kind: artifact.BlockIf, At: artifact.Location{Line: 3}, ElseBranch: &lastElse}
	target := &artifact.Artifact{
		Contents: artifact.Contents{Behaviors: []artifact.Behavior{{
			Name: "Pick",
			Body: artifact.Body{Blocks: []artifact.Block{
				{Kind: artifact.BlockIf, ElseBranch: &chained},
			}},
		}}},
	}

	got := branching.Detect(branching.GuardClausesOnly(), target)
	if len(got) != 3 {
		t.Fatalf("got %d breaches, want 3: %+v", len(got), got)
	}
	for i, line := range []int{3, 5, 7} {
		assertLine(t, i, got[i], line)
	}
}

// assertLine checks that the breach at position is reported at line.
func assertLine(t *testing.T, position int, breach branching.Breach, line int) {
	t.Helper()
	if breach.At.Line != line {
		t.Errorf("breach %d at line %d, want %d", position, breach.At.Line, line)
	}
}
