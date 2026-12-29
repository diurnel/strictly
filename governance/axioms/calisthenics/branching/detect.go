package branching

import (
	"iter"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Detect inspects the conditional blocks of an Artifact for else branches.
func Detect(policy Policy, target *artifact.Artifact) []Breach {
	if !policy.forbidElse || target == nil {
		return nil
	}

	var found findings
	for behavior := range target.AllBehaviors() {
		found.inspectAll(behavior.Name, behavior.AllBlocks())
	}
	return found
}

// findings accumulates the breaches as the blocks of an Artifact are walked.
type findings []Breach

func (f *findings) inspectAll(behaviorName string, blocks iter.Seq[artifact.Block]) {
	for block := range blocks {
		f.inspectBlock(behaviorName, block)
	}
}

// inspectBlock reports the else of the block itself and then descends into both branches.
// The else branch is inspected as a block: in an `else if`, it carries its own else.
func (f *findings) inspectBlock(behaviorName string, block artifact.Block) {
	branch, found := block.Else()
	if found {
		*f = append(*f, Breach{
			Behavior: behaviorName,
			At:       branch.At,
		})
	}
	f.inspectAll(behaviorName, block.AllChildren())
	if found {
		f.inspectBlock(behaviorName, branch)
	}
}
