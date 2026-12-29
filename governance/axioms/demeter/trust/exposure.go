package trust

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Exposure is the moment the wallet is handed to a Stranger.
type Exposure struct {
	Expression string
	Depth      int
	MaxAllowed int
	At         artifact.Location
}

// Guidance returns the concise guidance to fix the Exposure, in the language of the domain.
func (e Exposure) Guidance() string {
	return fmt.Sprintf(
		"don't hand your wallet to strangers: '%s' reaches %d hops deep (max %d); ask the immediate friend instead",
		e.Expression, e.Depth, e.MaxAllowed,
	)
}

func newExposure(chain artifact.Chain, depth, maxAllowed int) Exposure {
	return Exposure{
		Expression: chain.Expression(),
		Depth:      depth,
		MaxAllowed: maxAllowed,
		At:         chain.At,
	}
}
