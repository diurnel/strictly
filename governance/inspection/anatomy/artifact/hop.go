package artifact

import (
	"slices"
	"strings"
)

// Hop is a hop of a Chain already resolved in the Project: a call or the read of a field,
// together with what is known of the type the hop is asked of.
type Hop struct {
	Name    string
	Called  bool
	object  bool // The type is declared in the Project and has behavior
	outside bool // The type belongs to a package the Project does not contain
	stays   bool // The call returns the very type it was asked of
}

// keepsReceiver reports whether, after the hop, the chain keeps talking to the same object: the
// method returns the type of its receiver. When the type does not resolve in the Project, what is
// left is the name of the method, compared with the fluent methods the Artifact sees.
func (h Hop) keepsReceiver(fluentNames map[string]bool) bool {
	if h.object || h.stays {
		return h.stays
	}
	return fluentNames[h.Name]
}

// talksToStranger reports whether the hop goes through an object: every call goes through one, and
// the read of a field goes through one only when the type read is of the Project and is not a
// data structure.
func (h Hop) talksToStranger() bool {
	return h.Called || h.object
}

// strangerCount is one when the hop goes through an object.
func (h Hop) strangerCount() int {
	if h.talksToStranger() {
		return 1
	}
	return 0
}

// strangersFrom counts the objects of the Project gone through from this hop on, this one and the
// ones that follow it. A hop asked of an outside type ends the count: from there on the chain
// follows the design of a library the project does not govern.
func (h Hop) strangersFrom(following Hops) int {
	if h.outside {
		return 0
	}
	return h.strangerCount() + following.Strangers()
}

// Hops are the hops of a Chain, from the first to the last.
type Hops []Hop

// Strangers counts the hops that go through an object of the Project. The count ends at the first
// hop asked of an outside type: from there on the chain follows the design of a library the
// project does not govern.
func (h Hops) Strangers() int {
	if len(h) == 0 {
		return 0
	}
	return h[0].strangersFrom(h[1:])
}

// StayOnReceiver reports whether every hop before the last keeps the chain on the same object. The
// last may be a terminal method (e.g. Build(), Execute()). A chain of a single hop has no
// intermediate hop.
func (h Hops) StayOnReceiver(fluentNames map[string]bool) bool {
	if len(h) < 2 {
		return false
	}
	return !slices.ContainsFunc(h[:len(h)-1], func(hop Hop) bool { return !hop.keepsReceiver(fluentNames) })
}

// with returns the hops with one more, when there is a hop to add.
func (h Hops) with(hop Hop, taken bool) Hops {
	if !taken {
		return h
	}
	return append(h, hop)
}

// last returns the last hops: those of the chain itself, without the ones that lead to whoever
// starts it (e.g. after w := c.wallet, the chain w.pocket.coins starts at w).
func (h Hops) last(count int) Hops {
	if count >= len(h) {
		return h
	}
	return h[len(h)-count:]
}

// bearing is where a chain stands after some hops: the Nature of the value reached and the
// package of its type, which may be known even when the type is from outside the Project.
type bearing struct {
	nature Nature
	home   string
}

// element returns the Reference of what the value reached holds.
func (b bearing) element() Reference {
	return b.nature.element()
}

// leading returns the Reference of what the value reached gives to the first variable of a range.
func (b bearing) leading() Reference {
	return b.nature.leading()
}

// hop describes the hop taken from this point; an element step is not a hop.
func (b bearing) hop(step string, asked Hop) (Hop, bool) {
	if step == elementStep || step == leadingStep {
		return Hop{}, false
	}
	asked.Name, asked.Called = strings.CutSuffix(step, callSuffix)
	return asked, true
}

// typeOfPossession returns where a possession reached from this point resolves and what its type is.
func (b bearing) typeOfPossession(reached Possession) (*Artifact, Reference) {
	return b.nature.typeOfPossession(reached)
}

// sameTypeAs reports whether the two points of the chain are on the same type declared in the Project.
func (b bearing) sameTypeAs(other bearing) bool {
	return b.nature.sameAs(other.nature)
}

// Hops resolves the hops of a Chain: whom each one is asked of, following the type of whoever
// starts the chain and what each field and each method returns. A hop that does not resolve goes
// on without a type.
func (p *Project) Hops(within *Artifact, chain Chain) Hops {
	return p.course.hops(within, chain)
}

// course resolves the hops of a Chain and who each hop is asked of: whether that type is an
// object of the Project, whether it belongs to an outside package and whether the call returns
// the type it was asked of. It tracks a bearing (the nature and the package of its type) rather
// than a Nature alone, because the package of a type outside the Project is known only from the
// Reference that names it; so it re-resolves each step from what was written instead of using
// passage, and a call that names no method of the type ends the chain's typing instead of being
// read as the call of a function value.
type course struct {
	atlas   atlas
	reading reading
	lineage lineage
}

// hops resolves the hops of a Chain written in an Artifact.
func (c course) hops(within *Artifact, chain Chain) Hops {
	route := chain.route()
	at := c.bearingOf(within, route.Root)
	hops := make(Hops, 0, len(route.Path))
	for step := range route.Steps() {
		next := c.beyond(at, step)
		asked := Hop{object: c.lineage.isObject(at.nature), outside: c.isOutside(at.home), stays: at.sameTypeAs(next)}
		hops = hops.with(at.hop(step, asked))
		at = next
	}
	return hops.last(len(chain.Steps))
}

// isOutside reports whether the package is known and is not part of the Project: an external library.
func (c course) isOutside(importPath string) bool {
	return importPath != "" && !c.atlas.includes(importPath)
}

// bearingOf places a Reference written in an Artifact.
func (c course) bearingOf(within *Artifact, ref Reference) bearing {
	nature := c.reading.nature(within, ref)
	if nature.IsDeclared() {
		return bearing{nature: nature, home: nature.home()}
	}
	return bearing{nature: nature, home: c.homeOf(within, ref, 0)}
}

// homeOf returns the package of the type behind a Reference the Project does not declare: the
// package that qualifies the type, the function or the variable. A function or variable of the
// Project is followed to the type it declares.
func (c course) homeOf(within *Artifact, ref Reference, depth int) string {
	if within == nil || !ref.IsTraceable() || ref.Holds() || depth >= resolutionDepth {
		return ""
	}
	if written, declared, found := c.declaredBehind(within, ref); found {
		return c.homeOf(written, declared, depth+1)
	}
	if ref.Qualifier == "" {
		return ""
	}
	pkg, _ := c.atlas.packageBehind(within, ref.Qualifier)
	return pkg
}

// declaredBehind returns the type declared by a function or variable of the Project, with the
// Artifact where it was written.
func (c course) declaredBehind(within *Artifact, ref Reference) (*Artifact, Reference, bool) {
	pkg, _ := c.atlas.packageBehind(within, ref.Qualifier)
	if returned, found := c.atlas.deedOf(routine{Owner: Identity{Package: pkg}, Name: ref.Name}); found && ref.Shape == ShapeResult {
		written, result := returned.returning()
		return written, result, true
	}
	if held, found := c.atlas.variableNamed(within, ref); found && ref.Shape == ShapeVariable {
		return held.written, held.spec.Type, true
	}
	return nil, Reference{}, false
}

// beyond returns where the chain stands after a step; without a type, when the step does not resolve.
func (c course) beyond(at bearing, step string) bearing {
	if step == elementStep {
		return c.held(at.nature, at.element())
	}
	if step == leadingStep {
		return c.held(at.nature, at.leading())
	}
	if method, isCall := strings.CutSuffix(step, callSuffix); isCall {
		return c.returned(at.nature, method)
	}
	reached, found := c.lineage.possessionOf(at.nature, step)
	if !found {
		return bearing{}
	}
	return c.bearingOf(at.typeOfPossession(reached))
}

// held places what a collection or an iterator holds.
func (c course) held(holder Nature, element Reference) bearing {
	if !holder.holdsElements() {
		return bearing{}
	}
	return c.bearingOf(holder.written, element)
}

// returned places what a method returns.
func (c course) returned(holder Nature, method string) bearing {
	called, found := c.lineage.methodOf(holder, method)
	if !found {
		return bearing{}
	}
	known, _ := c.atlas.deedOf(called)
	return c.bearingOf(holder.typeOfResult(known))
}
