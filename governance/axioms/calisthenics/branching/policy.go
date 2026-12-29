package branching

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/no-else"

// Policy governs the use of guard clauses instead of else branches.
type Policy struct {
	forbidElse bool
}

// GuardClausesOnly turns on the ban on else branches.
func GuardClausesOnly() Policy {
	return Policy{forbidElse: true}
}
