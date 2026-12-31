package artifact

import (
	"iter"
	"slices"
	"strings"
)

// HandlingKind classifies what a Behavior does with a Collection.
type HandlingKind string

// What a Behavior can do with a Collection: change it, walk it or derive a value from it.
const (
	HandlingMutation    HandlingKind = "MUTATION"
	HandlingIteration   HandlingKind = "ITERATION"
	HandlingAggregation HandlingKind = "AGGREGATION"
)

// Access identifies a field reached from a variable of known type
// (e.g. c.items => Root Cart, Path [items]). The path may also go through the element of a
// Collection (orders[0].lines) and through the result of a method (repo.Cart().items).
type Access struct {
	Root Reference
	Path Path
	Via  Reference // Type the value is converted to (byPrice(c.items)); zero when there is no conversion
}

// Converted returns the Access of the value converted to the named type (e.g. byPrice(c.items)). As
// the syntax is the same as a call's, the Project decides whether the name is a type's or a function's.
func (a Access) Converted(target Reference) Access {
	a.Via = target
	return a
}

// IsTraceable reports whether the Access starts from something that leads to a declared type.
func (a Access) IsTraceable() bool {
	return a.Root.IsTraceable()
}

// asCall returns the Access of what T(x) returns when T is the name of a function, not of a type.
func (a Access) asCall() Access {
	return Access{Root: Result(a.Via.Qualifier, a.Via.Name)}
}

// IsConverted reports whether the Access is that of a value converted to another type.
func (a Access) IsConverted() bool {
	return a.Via.IsNamed()
}

// unconverted returns the Access of the value before the conversion.
func (a Access) unconverted() Access {
	a.Via = Reference{}
	return a
}

// Passing returns the Access of the result of a function called with values of the given types,
// when the call does not write the types passed: from them the Project infers the type parameters of
// a generic function. Any other Access comes back as it came.
func (a Access) Passing(given ...Reference) Access {
	if len(a.Path) > 0 || a.Root.Shape != ShapeResult || a.Root.isInstance() {
		return a
	}
	a.Root.Arguments = InferredFrom(given...)
	return a
}

// Reaching returns a new Access one field deeper, without changing the original.
func (a Access) Reaching(field string) Access {
	return a.onward().stepping(field)
}

// Element returns the Access of an element of the Collection this one points to.
func (a Access) Element() Access {
	return a.onward().element()
}

func (a Access) element() Access {
	if len(a.Path) == 0 && a.Root.Holds() {
		return Access{Root: a.Root.Element()}
	}
	return a.stepping(elementStep)
}

// Leading returns the Access of what the first variable of a range receives: the element,
// when walking an iterator of one value at a time; nothing traceable, in any other case.
func (a Access) Leading() Access {
	return a.onward().leading()
}

func (a Access) leading() Access {
	if len(a.Path) == 0 && a.Root.Holds() {
		return Access{Root: a.Root.Leading()}
	}
	return a.stepping(leadingStep)
}

// Invoking returns the Access of what the value pointed to returns when it is called: the value is a
// function, of a function type written in the code (load(), loaders["db"](), makeLoader(r)()).
func (a Access) Invoking() Access {
	return a.onward().invoking()
}

func (a Access) invoking() Access {
	if len(a.Path) == 0 && a.Root.Shape == ShapeFunction {
		return Access{Root: a.Root.Returned()}
	}
	return a.stepping(callSuffix)
}

// onward returns the Access the next steps start from: after a conversion
// (byPrice(c.items).Swap), the value is of the converted type, read as the result of T(x).
func (a Access) onward() Access {
	if a.IsConverted() {
		return a.asCall()
	}
	return a
}

// stepping returns a new Access one step deeper, without changing the original.
func (a Access) stepping(step string) Access {
	return Access{Root: a.Root, Path: a.Path.Through(step)}
}

// IsSubject reports whether the Access can be the target of a Handling: a field,
// a package variable or the result of a call, which may deliver either of them.
func (a Access) IsSubject() bool {
	if len(a.Path) == 0 {
		return a.Root.Shape == ShapeVariable || a.Root.Shape == ShapeResult
	}
	return a.Path.endsAtField() || a.Path.endsAtCall()
}

// function returns the package function whose result is the Access itself, with no step beyond.
func (a Access) function() (Reference, bool) {
	return a.Root, len(a.Path) == 0 && a.Root.Shape == ShapeResult
}

// Steps walks the steps of the path, from first to last.
func (a Access) Steps() iter.Seq[string] {
	return a.Path.all()
}

// Calling returns the Access of the result of a method called on the value this one points to.
func (a Access) Calling(method string) Access {
	return a.onward().stepping(method + callSuffix)
}

// beforeCall splits the Access of a method call into its receiver and the name of the method.
func (a Access) beforeCall() (Path, string, bool) {
	return a.Path.beforeCall()
}

// ReachesField reports whether the Access ends at a field, and not at the root variable,
// at an element or at the result of a method.
func (a Access) ReachesField() bool {
	return a.Path.endsAtField()
}

// Matches reports whether two Accesses point to the same field.
func (a Access) Matches(other Access) bool {
	return a.Root == other.Root && a.Via == other.Via && a.Path.Equals(other.Path)
}

// Steps of a Path that are not field names. None of them is a valid identifier.
const (
	elementStep = "[]"  // The element of a Collection
	leadingStep = "[<]" // What the first variable of a range receives
	callSuffix  = "()"  // The result of a method (e.g. "Cart()")
)

// Path is the sequence of steps walked from the root variable of an Access:
// field names, Collection elements and method results.
type Path []string

// beforeCall splits the path from its last step when that step is the result of a method:
// [cart, Sort()] => [cart], "Sort".
func (p Path) beforeCall() (Path, string, bool) {
	if len(p) == 0 {
		return nil, "", false
	}
	method, isCall := strings.CutSuffix(p[len(p)-1], callSuffix)
	return p[:len(p)-1], method, isCall
}

// endsAtField reports whether the last step of the path is a field.
func (p Path) endsAtField() bool {
	if len(p) == 0 {
		return false
	}
	last := p[len(p)-1]
	return last != elementStep && last != leadingStep && !strings.HasSuffix(last, callSuffix)
}

// endsAtCall reports whether the last step of the path is the result of a method.
func (p Path) endsAtCall() bool {
	_, _, isCall := p.beforeCall()
	return isCall
}

// all walks the steps in the order they are given.
func (p Path) all() iter.Seq[string] {
	return slices.Values(p)
}

// Through returns a new Path one field deeper, without changing the original.
func (p Path) Through(field string) Path {
	deeper := make(Path, 0, len(p)+1)
	deeper = append(deeper, p...)
	return append(deeper, field)
}

// Equals reports whether the two paths go through the same fields, in the same order.
func (p Path) Equals(other Path) bool {
	return slices.Equal(p, other)
}

// Handling is a typical Collection operation (mutation, iteration or aggregation)
// applied to a field inside a Behavior.
type Handling struct {
	Kind    HandlingKind
	Subject Access
	At      Location
}

// ranking orders Handling kinds from the strongest to the weakest.
type ranking []HandlingKind

// strength is the order of strength of the Handlings: changing weighs more than walking,
// which weighs more than deriving a value.
var strength = ranking{HandlingMutation, HandlingIteration, HandlingAggregation}

// among returns, in order of strength and without repetition, the kinds that pass the filter.
func (r ranking) among(applied func(HandlingKind) bool) []HandlingKind {
	return slices.DeleteFunc(slices.Clone(r), func(kind HandlingKind) bool { return !applied(kind) })
}

// outranks reports whether the first kind is stronger than the second.
func (r ranking) outranks(first, second HandlingKind) bool {
	return slices.Index(r, first) < slices.Index(r, second)
}

// ReceiverPosition is the position of the receiver of a method among its parameters: a converted
// value the method is called on (byPrice(c.items).Swap(0, 1)) is handed over at this position.
const ReceiverPosition = -1

// Intake is a Handling that a Behavior applies to its own parameter, and not to a field
// (e.g. func sortItems(items []Item) { sort.Slice(items, ...) } mutates parameter 0).
type Intake struct {
	Position int // Position of the parameter, not counting the receiver; ReceiverPosition for the receiver
	Kind     HandlingKind
	Via      Reference // Type the parameter was converted to first (sort.Sort(byPrice(items))); zero when there is none
}

// Intakes are the Handlings a Behavior applies to its parameters.
type Intakes []Intake

// All yields every Intake in the order it was recorded.
func (i Intakes) All() iter.Seq[Intake] {
	return slices.Values(i)
}

// At returns the Handling kinds applied to the parameter at the given position, without repetition
// and from the strongest to the weakest. A Handling made after a conversion counts only
// when the conversion is accepted.
func (i Intakes) At(position int, accepted func(Reference) bool) []HandlingKind {
	return strength.among(func(kind HandlingKind) bool {
		return slices.ContainsFunc(i, func(intake Intake) bool {
			return intake.Position == position && intake.Kind == kind && accepted(intake.Via)
		})
	})
}

// StrongerThan reports whether a Handling kind is stronger than another;
// any kind is stronger than none.
func (k HandlingKind) StrongerThan(other HandlingKind) bool {
	return other == "" || strength.outranks(k, other)
}

// Forward is a parameter that a Behavior passes on as an argument to another function
// (e.g. func relay(items []Item) { order(items) } passes parameter 0 on to position 0 of order).
type Forward struct {
	Position int       // Position of the parameter passed on, not counting the receiver; ReceiverPosition for the receiver
	Through  Access    // The call that receives it, as the Access of its result
	To       int       // Position of the argument in the call; ReceiverPosition when it is the value the method is called on
	Via      Reference // Type the parameter was converted to before it was passed on; zero when there is none
}

// Forwards are the parameters a Behavior passes on to other functions.
type Forwards []Forward

// All yields every Forward in the order it was recorded.
func (f Forwards) All() iter.Seq[Forward] {
	return slices.Values(f)
}

// From walks the Forwards of the parameter at the given position.
func (f Forwards) From(position int) iter.Seq[Forward] {
	return slices.Values(slices.DeleteFunc(slices.Clone(f), func(forward Forward) bool {
		return forward.Position != position
	}))
}

// Handover is a field handed over as an argument to another function or method
// (e.g. sortItems(c.items) => Subject Cart.items, Through sortItems(), Position 0).
type Handover struct {
	Subject  Access // The field handed over
	Through  Access // The call that receives it, as the Access of its result
	Position int    // Position of the argument in the call; ReceiverPosition when it is the value the method is called on
	At       Location
}

// Handovers are the fields a Behavior hands over to other functions.
type Handovers []Handover

// All walks the Handovers in the order they appear in the code.
func (h Handovers) All() iter.Seq[Handover] {
	return slices.Values(h)
}

// Handlings are the Collection Handlings found in a Behavior.
type Handlings []Handling

// All walks the Handlings in the order they appear in the code.
func (h Handlings) All() iter.Seq[Handling] {
	return slices.Values(h)
}

// Traffic is what a Behavior does with Collections: the Handlings it applies to fields, the fields it
// hands over to other functions, what it does with its own parameters and what it returns as it is.
type Traffic struct {
	Handlings Handlings
	Handovers Handovers
	Intakes   Intakes  // Handlings applied to its own parameters
	Forwards  Forwards // Parameters passed on as an argument to other functions
	Yields    Access   // Field or package variable returned as it is; zero when there is none
}

// isIdle reports whether the Behavior neither handles nor hands over any field.
func (t Traffic) isIdle() bool {
	return len(t.Handlings)+len(t.Handovers) == 0
}

// allHandlings walks the Handlings in the order they appear in the code.
func (t Traffic) allHandlings() iter.Seq[Handling] {
	return t.Handlings.All()
}

// allHandovers walks the Handovers in the order they appear in the code.
func (t Traffic) allHandovers() iter.Seq[Handover] {
	return t.Handovers.All()
}

// handles returns the Handlings the Behavior applies to the parameter at the given position, without
// those made after a conversion that is not accepted.
func (t Traffic) handles(position int, accepted func(Reference) bool) []HandlingKind {
	return t.Intakes.At(position, accepted)
}

// passesOn walks the Forwards the Behavior makes of the parameter at the given position.
func (t Traffic) passesOn(position int) iter.Seq[Forward] {
	return t.Forwards.From(position)
}

// trail decides which possession of the Project an Access reaches, looking through conversions,
// package variables and what functions and methods return unchanged.
type trail struct {
	atlas   atlas
	reading reading
	lineage lineage
	passage passage
}

// locate finds the possession an Access reaches, starting at the given depth.
func (t trail) locate(within *Artifact, subject Access, depth int) (Possession, bool) {
	if !subject.IsSubject() || depth >= resolutionDepth {
		return Possession{}, false
	}
	if subject.IsConverted() {
		return t.convertedFrom(within, subject, depth)
	}
	if len(subject.Path) == 0 {
		return t.standalone(within, subject.Root, depth)
	}
	return t.follow(t.reading.nature(within, subject.Root), subject.Path, depth)
}

// convertedFrom finds the converted value of a conversion to a type of the Project. As the syntax
// is the same, T(x) is the call of a function when the package declares a function T: then what
// it returns is found. A conversion to a type outside the Project is not found.
func (t trail) convertedFrom(within *Artifact, subject Access, depth int) (Possession, bool) {
	if t.callsFunction(within, subject.Via) {
		return t.locate(within, subject.asCall(), depth+1)
	}
	if !t.converts(within, subject.Via) {
		return Possession{}, false
	}
	return t.locate(within, subject.unconverted(), depth+1)
}

// callsFunction reports whether the name written in an Artifact is that of a package function of the Project.
func (t trail) callsFunction(within *Artifact, named Reference) bool {
	pkg, known := t.atlas.packageBehind(within, named.Qualifier)
	_, found := t.atlas.deedOf(routine{Owner: Identity{Package: pkg}, Name: named.Name})
	return known && found
}

// converts reports whether T(x), written in an Artifact, is a conversion to a type declared in the Project.
func (t trail) converts(within *Artifact, target Reference) bool {
	_, declared := t.atlas.declared(within, target)
	return declared && !t.callsFunction(within, target)
}

// standalone finds the possession of an Access without a path: the package variable itself,
// or what a package function delivers.
func (t trail) standalone(within *Artifact, root Reference, depth int) (Possession, bool) {
	if root.Shape == ShapeVariable {
		return t.variableBehind(within, root)
	}
	called, found := t.passage.functionBehind(within, Access{Root: root})
	if !found {
		return Possession{}, false
	}
	return t.yieldOf(called, depth)
}

// variableBehind returns a package variable as a possession without an owner.
func (t trail) variableBehind(within *Artifact, root Reference) (Possession, bool) {
	held, found := t.atlas.variableNamed(within, root)
	if !found {
		return Possession{}, false
	}
	spec := held.spec
	field := FieldSpec{Name: spec.Name, Type: spec.Type, At: spec.At}
	return Possession{Field: field, Nature: t.reading.nature(held.written, spec.Type)}, true
}

// yieldOf finds the field or the variable a function or method returns unchanged.
func (t trail) yieldOf(called routine, depth int) (Possession, bool) {
	known, _ := t.atlas.deedOf(called)
	written, yielded := known.yielded()
	return t.locate(written, yielded, depth+1)
}

// follow goes down one step at a time; the last step of the path is the possession sought.
func (t trail) follow(holder Nature, steps Path, depth int) (Possession, bool) {
	if len(steps) == 1 {
		return t.arrival(holder, steps[0], depth)
	}
	next, found := t.passage.past(holder, steps[0])
	if !found {
		return Possession{}, false
	}
	return t.follow(next, steps[1:], depth)
}

// arrival finds the possession at the last step of the path: the field with that name,
// or what the method called there delivers as it is.
func (t trail) arrival(holder Nature, step string, depth int) (Possession, bool) {
	method, isCall := strings.CutSuffix(step, callSuffix)
	if !isCall {
		return t.lineage.possessionOf(holder, step)
	}
	called, found := t.lineage.methodOf(holder, method)
	if !found {
		return Possession{}, false
	}
	return t.yieldOf(called, depth)
}

// forwarding decides which parameter a handover reaches and what is done with it, following what
// one function passes on to another.
type forwarding struct {
	atlas   atlas
	passage passage
	trail   trail
}

// relays returns what is done with the parameter that receives the field of a Handover, by the
// function or the method called and by those it passes the parameter on to.
func (f forwarding) relays(within *Artifact, handover Handover) []Relay {
	called, found := f.passage.routineBehind(within, handover.Through)
	if !found {
		return nil
	}
	relays := f.relaysOf(called, handover.Position, 0)
	for i := range relays {
		relays[i].Routine = called.Name
	}
	return relays
}

// relaysOf gathers what a function does with a parameter and what the functions it passes the parameter on to do.
func (f forwarding) relaysOf(called routine, position, depth int) []Relay {
	known, _ := f.atlas.deedOf(called)
	kinds := known.handles(position, f.accepting(known.written))
	relays := make([]Relay, 0, len(kinds))
	for _, kind := range kinds {
		relays = append(relays, Relay{Kind: kind, Performer: called.Owner})
	}
	if depth >= resolutionDepth {
		return relays
	}
	for forward := range known.passesOn(position) {
		relays = append(relays, f.forwarded(known.written, forward, depth)...)
	}
	return relays
}

// forwarded follows a parameter passed on to the function that receives it. A parameter converted
// before it is passed on is followed only when the conversion is to a type of the Project.
func (f forwarding) forwarded(written *Artifact, forward Forward, depth int) []Relay {
	next, found := f.passage.routineBehind(written, forward.Through)
	if !found || !f.accepting(written)(forward.Via) {
		return nil
	}
	return f.relaysOf(next, forward.To, depth+1)
}

// accepting returns the filter of the handlings and forwards made after a conversion, in the
// function written in the given Artifact: those made without a conversion, and those made after a
// conversion to a type of the Project.
func (f forwarding) accepting(within *Artifact) func(Reference) bool {
	return func(via Reference) bool {
		return !via.IsNamed() || f.trail.converts(within, via)
	}
}
