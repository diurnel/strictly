package indentation

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/one-level-indentation"

// Ceiling governs the maximum depth of control Blocks inside a Behavior.
type Ceiling struct {
	maxDepth int
}

// Enforce sets the allowed indentation ceiling (Jeff Bay's default: 1).
func Enforce(maxDepth int) Ceiling {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	return Ceiling{maxDepth: maxDepth}
}

// ExceededBy reports whether the depth goes past the ceiling.
func (c Ceiling) ExceededBy(depth int) bool {
	return depth > c.maxDepth
}
