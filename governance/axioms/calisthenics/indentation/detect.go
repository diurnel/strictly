package indentation

import (
	"iter"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Detect audits every Behavior of an Artifact against the indentation Ceiling.
func Detect(ceiling Ceiling, target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}

	var found findings
	for behavior := range target.AllBehaviors() {
		found.walkAll(ceiling, behavior.Name, behavior.AllBlocks(), 1)
	}
	return found
}

// findings accumulates the breaches as the blocks of an Artifact are walked.
type findings []Breach

func (f *findings) walkAll(ceiling Ceiling, behaviorName string, blocks iter.Seq[artifact.Block], depth int) {
	for block := range blocks {
		f.walkBlock(ceiling, behaviorName, block, depth)
	}
}

// walkBlock reports the Block that goes past the Ceiling or descends into its two branches.
// The else branch stays at the decision level of the if, along a chain of `else if` too.
func (f *findings) walkBlock(ceiling Ceiling, behaviorName string, block artifact.Block, depth int) {
	if ceiling.ExceededBy(depth) {
		// Children of a Block already in breach are not reported, to avoid token noise
		*f = append(*f, Breach{
			Behavior:    behaviorName,
			ActualDepth: depth,
			MaxAllowed:  ceiling.maxDepth,
			At:          block.At,
		})
		return
	}
	f.walkAll(ceiling, behaviorName, block.AllChildren(), depth+1)
	if branch, found := block.Else(); found {
		f.walkBlock(ceiling, behaviorName, branch, depth)
	}
}
