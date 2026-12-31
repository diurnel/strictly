package artifact

import (
	"iter"
	"slices"
)

// Behavior represents an executable behavior (method or function).
type Behavior struct {
	Name      string
	At        Location
	Signature Signature // Whom it belongs to, what it receives and what it returns
	Body      Body      // The shape of the body
	Traffic   Traffic   // What it does with collections
}

// Signature is what a behavior declares to its callers: the owner that receives it, whether it is
// visible outside the package, the type parameters, the parameters and what it returns.
type Signature struct {
	Receiver   Receiver   // Zero when it is a standalone function
	IsExported bool       // Visible outside the package
	Parameters Parameters // Type parameters of a generic function (func First[T any]); empty for the others
	Inputs     Inputs     // Declared parameters, in order
	Result     Reference  // Shape of the first returned value; zero when it returns nothing
}

// isFluent reports whether the behavior returns its owner's own type (Fluent Interface).
func (s Signature) isFluent() bool {
	return s.Receiver.returnedAs(s.Result)
}

// returnsTraceable reports whether the first returned value leads to some declared type.
func (s Signature) returnsTraceable() bool {
	return s.Result.IsTraceable()
}

// resultIn returns the returned type, with the owner's type parameters replaced by the types
// passed to the instance, and the Artifact where it resolves.
func (s Signature) resultIn(passed instance, written *Artifact) (Reference, *Artifact) {
	return s.Receiver.resolve(passed, s.Result, written)
}

// resultFor returns the type a generic function returns to a call, with the type parameters
// replaced by the types passed or deduced from the values given in the call, and the Artifact
// where it resolves: the call's, when the type is one of those passed; the function's, otherwise.
func (s Signature) resultFor(passed Arguments, caller, written *Artifact) (Reference, *Artifact) {
	called := instance{arguments: passed.boundTo(s.Parameters, s.Inputs), written: caller}
	return called.resolve(s.Parameters, s.Result, written)
}

// allInputs walks the parameters in declaration order.
func (s Signature) allInputs() iter.Seq[Input] {
	return s.Inputs.All()
}

// owner returns the name of the owner type; empty when it is a standalone function.
func (s Signature) owner() string {
	return s.Receiver.Type
}

// reachesOwnedField reports whether the chain starts at the receiver and talks directly to a
// possession of the owner.
func (s Signature) reachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return s.Receiver.reachesOwnedField(chain, ownedFields)
}

// exposedInputs walks the parameters the behavior shows outside the package: all of them, when
// it is exported; none, when it is not.
func (s Signature) exposedInputs() iter.Seq[Input] {
	if !s.IsExported {
		return slices.Values(Inputs(nil))
	}
	return s.Inputs.All()
}

// Receiver is the value a method is called on, as the method declares it.
type Receiver struct {
	Type       string     // Name of the owner type; empty when it is a standalone function
	Alias      string     // Name given to the receiver (e.g. "c", "this", "self")
	Parameters Parameters // Type parameters as the receiver names them (func (s *Stack[E]))
}

// returnedAs reports whether the returned value is the owner's own type (normalized without pointer).
func (r Receiver) returnedAs(result Reference) bool {
	return r.Type != "" && result.IsNamed() && result.withinPackage() && result.Name == r.Type
}

// resolve replaces, in the given type, a type parameter of the owner with the type passed to the instance.
func (r Receiver) resolve(passed instance, ref Reference, written *Artifact) (Reference, *Artifact) {
	return passed.resolve(r.Parameters, ref, written)
}

// reachesOwnedField reports whether the chain starts at the receiver itself and talks to one of its
// possessions.
func (r Receiver) reachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return chain.reachesOwnedField(r.Alias, ownedFields)
}

// Body is the shape of a behavior's body: its size, its control blocks, its collaboration chains
// and, when that is all it does, the owner's field it returns or writes.
type Body struct {
	Lines    int      // Lines of code (ncloc), from the signature to the end of the body: comments and blank lines are left out
	Blocks   Blocks   // Top-level control blocks
	Chains   Chains   // Collaboration chains
	Accessor Accessor // Filled when the body only returns or only writes a field of the owner
}

// isIdle reports whether the body has no control block and no chain.
func (b Body) isIdle() bool {
	return len(b.Blocks)+len(b.Chains) == 0
}

// allBlocks walks the top-level control blocks.
func (b Body) allBlocks() iter.Seq[Block] {
	return b.Blocks.All()
}

// eachChain visits each collaboration chain of the body.
func (b Body) eachChain(visit func(Chain)) {
	b.Chains.Each(visit)
}

// accessing returns the accessor method when the whole body returns or writes one of the given
// possessions.
func (b Body) accessing(ownedFields map[string]bool) (Accessor, bool) {
	return b.Accessor, b.Accessor.touches(ownedFields)
}

// Input is a parameter declared by a Behavior.
type Input struct {
	Name      string
	Type      Reference // Shape of the parameter's declared type
	Primitive string    // Name of the declared primitive, also behind a pointer; empty when it is not one
	Pointers  int       // How many pointers stand before the declared type: 1 for *int and *Cart, 0 for int
	At        Location
}

// Inputs are the parameters of a Behavior, in the order they were declared.
type Inputs []Input

// All walks the parameters in declaration order.
func (i Inputs) All() iter.Seq[Input] {
	return slices.Values(i)
}

// typeAt returns the declared type of the parameter at the given position; zero when there is no
// parameter there.
func (i Inputs) typeAt(position int) Reference {
	if position >= len(i) {
		return Reference{}
	}
	return i[position].Type
}

// AccessorKind says what an accessor method does with the field.
type AccessorKind string

// Kinds of accessor method.
const (
	AccessorGetter AccessorKind = "GETTER" // The body is only `return owner.field`
	AccessorSetter AccessorKind = "SETTER" // The body is only `owner.field = parameter`
)

// Accessor describes a method whose whole body is returning or writing a field of its owner.
type Accessor struct {
	Kind  AccessorKind
	Field string
}

// touches reports whether the accessor method returns or writes one of the given possessions.
func (a Accessor) touches(ownedFields map[string]bool) bool {
	return a.Kind != "" && ownedFields[a.Field]
}

// AllInputs walks the parameters declared by this behavior.
func (b Behavior) AllInputs() iter.Seq[Input] {
	return b.Signature.allInputs()
}

// ExposedInputs walks the parameters the behavior shows outside the package.
func (b Behavior) ExposedInputs() iter.Seq[Input] {
	return b.Signature.exposedInputs()
}

// OwnerType returns the name of the method's owner type; empty when it is a standalone function.
func (b Behavior) OwnerType() string {
	return b.Signature.owner()
}

// ReachesOwnedField reports whether the chain starts at this method's receiver and talks directly
// to a possession of its owner (e.g. c.wallet.Deduct()).
func (b Behavior) ReachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return b.Signature.reachesOwnedField(chain, ownedFields)
}

// Accesses returns the accessor method when the whole body returns or writes a possession of the
// owner.
func (b Behavior) Accesses(ownedFields map[string]bool) (Accessor, bool) {
	return b.Body.accessing(ownedFields)
}

// EachChain walks every collaboration chain of this behavior.
func (b Behavior) EachChain(visit func(Chain)) {
	b.Body.eachChain(visit)
}

// AllBlocks walks the top-level control blocks of this behavior.
func (b Behavior) AllBlocks() iter.Seq[Block] {
	return b.Body.allBlocks()
}

// AllHandlings walks the collection Handlings this behavior performs.
func (b Behavior) AllHandlings() iter.Seq[Handling] {
	return b.Traffic.allHandlings()
}

// AllHandovers walks the fields this behavior hands over to other functions.
func (b Behavior) AllHandovers() iter.Seq[Handover] {
	return b.Traffic.allHandovers()
}

// IsIdle reports whether the behavior has no control block, no chain and no collection Handling or
// Handover: nothing an axiom can judge.
func (b Behavior) IsIdle() bool {
	return b.Body.isIdle() && b.Traffic.isIdle()
}

// isFluent reports whether the method returns its owner's own type (Fluent Interface).
func (b Behavior) isFluent() bool {
	return b.Signature.isFluent()
}

// Behaviors are the behaviors declared in an Artifact.
type Behaviors []Behavior

// All walks the behaviors in declaration order.
func (b Behaviors) All() iter.Seq[Behavior] {
	return slices.Values(b)
}

// FluentMethods returns a quick index of the methods that return their own owner.
func (b Behaviors) FluentMethods() map[string]bool {
	fluent := make(map[string]bool)
	for _, behavior := range b.returningOwner() {
		fluent[behavior.Name] = true
	}
	return fluent
}

// returningOwner returns only the Fluent Interface methods.
func (b Behaviors) returningOwner() Behaviors {
	return slices.DeleteFunc(slices.Clone(b), func(behavior Behavior) bool {
		return !behavior.isFluent()
	})
}
