package artifact

import (
	"slices"
	"strings"
)

// Location identifies the exact point in the code where a fact occurs.
type Location struct {
	Path   string
	Line   int
	Column int
}

// Chain represents a sequence of collaboration between objects (e.g. customer.GetWallet().Deduct()).
type Chain struct {
	Initiator     string
	IsPackageCall bool
	Steps         Steps
	Route         Access // The Chain with the type of its initiator and the form of each Hop; empty when unknown
	At            Location
}

// Steps are the Hops of a Chain, from first to last.
type Steps []string

// intermediateAmong reports whether every Hop before the last is among the given methods.
// A Chain of a single Hop has no intermediate Hop.
func (s Steps) intermediateAmong(methods map[string]bool) bool {
	if len(s) < 2 || len(methods) == 0 {
		return false
	}
	return !slices.ContainsFunc(s[:len(s)-1], func(step string) bool { return !methods[step] })
}

// called returns the Access of a Chain in which every Hop is a call.
func (s Steps) called() Access {
	route := Access{}
	for _, step := range s {
		route = route.Calling(step)
	}
	return route
}

// after writes the Hops in sequence, starting from the initiator of the Chain.
func (s Steps) after(initiator string) string {
	return initiator + "." + strings.Join(s, ".")
}

// Chains are the collaboration Chains found in a Behavior.
type Chains []Chain

// Each visits each Chain in the order it appears in the code.
func (c Chains) Each(visit func(Chain)) {
	for _, chain := range c {
		visit(chain)
	}
}

// Expression writes the Chain as it appears in the code: the initiator and each Hop.
func (c Chain) Expression() string {
	return c.Steps.after(c.Initiator)
}

// reachesOwnedField checks whether the owner itself (receiver/this) talks directly
// to one of its Possessions (e.g. c.wallet.Deduct()).
func (c Chain) reachesOwnedField(ownerAlias string, ownedFields map[string]bool) bool {
	if ownerAlias == "" || c.Initiator != ownerAlias || len(c.Steps) < 2 {
		return false
	}
	return ownedFields[c.Steps[0]]
}

// StaysOnReceiver checks whether each intermediate Hop is a fluent method, one that returns the
// receiver itself. The last Hop may be a terminal method (e.g. Build(), Execute(), Save()).
func (c Chain) StaysOnReceiver(fluentMethods map[string]bool) bool {
	return c.Steps.intermediateAmong(fluentMethods)
}

// route returns the typed path of the Chain. When it was not recorded, each Hop is read
// as a call made to an unknown type.
func (c Chain) route() Access {
	if len(c.Route.Path) > 0 {
		return c.Route
	}
	return c.Steps.called()
}
