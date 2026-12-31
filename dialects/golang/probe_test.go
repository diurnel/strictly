package golang_test

import (
	"slices"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// The probes read an Artifact through the iterators it exposes, collecting what they walk into a
// local slice, so that a test asks one value at a time instead of reaching through its fields.

// typesIn collects the types the Artifact declares, in declaration order.
func typesIn(art *artifact.Artifact) []artifact.TypeSpec {
	return slices.Collect(art.AllTypes())
}

// chainsIn collects the collaboration chains of a behavior, in the order they appear in the code.
func chainsIn(behavior artifact.Behavior) []artifact.Chain {
	var chains []artifact.Chain
	behavior.EachChain(func(chain artifact.Chain) {
		chains = append(chains, chain)
	})
	return chains
}

// blocksIn collects the top-level control blocks of a behavior.
func blocksIn(behavior artifact.Behavior) []artifact.Block {
	return slices.Collect(behavior.AllBlocks())
}

// childrenOf collects the blocks nested directly in a block.
func childrenOf(block artifact.Block) []artifact.Block {
	return slices.Collect(block.AllChildren())
}

// handlingsIn collects the collection Handlings of a behavior, in the order they appear in the code.
func handlingsIn(behavior artifact.Behavior) []artifact.Handling {
	return slices.Collect(behavior.AllHandlings())
}

// handoversIn collects the fields a behavior hands over, in the order they appear in the code.
func handoversIn(behavior artifact.Behavior) []artifact.Handover {
	return slices.Collect(behavior.AllHandovers())
}

// inputsOf collects the parameters of a behavior, in declaration order.
func inputsOf(behavior artifact.Behavior) []artifact.Input {
	return slices.Collect(behavior.AllInputs())
}

// stepsOf collects the steps of the path of an Access, from first to last.
func stepsOf(access artifact.Access) []string {
	return slices.Collect(access.Steps())
}

// receiverOf takes the receiver of a signature: zero when it belongs to a standalone function.
func receiverOf(signature artifact.Signature) artifact.Receiver {
	return signature.Receiver
}

// resultOf takes the shape of the first value a signature returns.
func resultOf(signature artifact.Signature) artifact.Reference {
	return signature.Result
}

// underlyingOf takes the shape of the underlying type of a definition.
func underlyingOf(definition artifact.Definition) artifact.Reference {
	return definition.Underlying
}

// isAlias reports whether a definition is a transparent alias.
func isAlias(definition artifact.Definition) bool {
	return definition.IsAlias
}

// yieldsOf takes the field or package variable a behavior returns as it is.
func yieldsOf(traffic artifact.Traffic) artifact.Access {
	return traffic.Yields
}

// linesIn takes the lines of code of a body.
func linesIn(body artifact.Body) int {
	return body.Lines
}

// intakesIn collects what a behavior does to its own parameters, in the order it was recorded.
func intakesIn(intakes artifact.Intakes) []artifact.Intake {
	return slices.Collect(intakes.All())
}

// forwardsIn collects the parameters a behavior passes on, in the order they were recorded.
func forwardsIn(forwards artifact.Forwards) []artifact.Forward {
	return slices.Collect(forwards.All())
}
