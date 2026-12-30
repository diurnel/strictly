package artifact

import (
	"iter"
	"maps"
	"path"
	"strings"
)

// resolutionDepth limits how many hops through an alias, a defined type or an embedded field are
// followed, protecting the resolution against cyclic declarations.
const resolutionDepth = 8

// Identity identifies a type declared in the Project by its package and its name.
type Identity struct {
	Package string
	Name    string
}

// IsZero reports whether the Identity identifies no type.
func (i Identity) IsZero() bool {
	return i == Identity{}
}

// String writes the Identity as <package>.<Name>.
func (i Identity) String() string {
	return i.Package + "." + i.Name
}

// Declaration is a type declared in the Project, together with the Artifact that declares it.
type Declaration struct {
	Identity   Identity
	Definition Definition
	source     *Artifact
}

// IsDeclared reports whether there is a declared type, and not the zero value.
func (d Declaration) IsDeclared() bool {
	return !d.Identity.IsZero()
}

// field returns the direct Possession of the declared type with the given name.
func (d Declaration) field(name string) (FieldSpec, bool) {
	return d.Definition.field(name)
}

// fieldNames returns a quick index of the direct Possessions of the declared type.
func (d Declaration) fieldNames() map[string]bool {
	return d.Definition.fieldNames()
}

// embedsAny reports whether any embedded field of the type satisfies the condition.
func (d Declaration) embedsAny(matches func(FieldSpec) bool) bool {
	return d.Definition.embedsAny(matches)
}

// parameters returns the type parameters of the declared type.
func (d Declaration) parameters() Parameters {
	return d.Definition.Parameters
}

// fields returns the direct Possessions of the declared type.
func (d Declaration) fields() Fields {
	return d.Definition.Fields
}

// name returns the name of the declared type.
func (d Declaration) name() string {
	return d.Identity.Name
}

// importPath returns the identity (the import path) of the package that declares the type.
func (d Declaration) importPath() string {
	return d.Identity.Package
}

// underlying returns the shape of the underlying type.
func (d Declaration) underlying() Reference {
	return d.Definition.Underlying
}

// isAlias reports whether the declaration is a transparent alias.
func (d Declaration) isAlias() bool {
	return d.Definition.IsAlias
}

// adopting returns the declaration with the fields of another (e.g. type Special Cart).
func (d Declaration) adopting(inner Declaration) Declaration {
	d.Definition = d.Definition.adopting(inner.Definition)
	d.source = inner.source
	return d
}

// Nature is what a Reference really is once resolved in the Project.
type Nature struct {
	Shape       Shape
	Declaration Declaration // Declared type behind the Nature; zero for a Direct Collection or a type outside the Project
	holds       Reference   // The Collection, the iterator or the function type as written, with the type of what it holds or returns
	written     *Artifact   // Artifact where that type was written
	instance    instance    // Types passed, when the Nature is the instance of a generic type
}

// instantiated returns the Nature as an instance of a generic type, with the types written
// in the Reference that led to it.
func (n Nature) instantiated(ref Reference, within *Artifact) Nature {
	n.instance = instance{arguments: ref.Arguments, written: within}
	return n
}

// typeOfField returns the Artifact where the type of a field of this Nature resolves and that type,
// with the type parameters replaced by the types passed.
func (n Nature) typeOfField(owner Declaration, field FieldSpec) (*Artifact, Reference) {
	held, written := n.instance.resolve(owner.parameters(), field.Type, owner.source)
	return written, held
}

// typeOfPossession returns where the type of a Possession reached in this Nature resolves, and which type it is.
func (n Nature) typeOfPossession(reached Possession) (*Artifact, Reference) {
	return n.typeOfField(reached.Owner, reached.Field)
}

// typeOfResult returns the Artifact where the type returned by a method of this Nature resolves
// and that type, with the type parameters replaced by the types passed.
func (n Nature) typeOfResult(returned deed) (*Artifact, Reference) {
	result, written := returned.resultIn(n.instance)
	return written, result
}

// holdsElements reports whether the Nature holds elements: a Collection or an iterator.
func (n Nature) holdsElements() bool {
	return n.holds.Holds()
}

// element returns the Reference of what the Collection or the iterator of pairs holds.
func (n Nature) element() Reference {
	return n.holds.Element()
}

// leading returns the Reference of what an iterator delivers to the first variable of a range.
func (n Nature) leading() Reference {
	return n.holds.Leading()
}

// returned returns where the type of what a function of this Nature returns when called resolves,
// and which type it is; opaque when the Nature is not that of a function type written in the code.
func (n Nature) returned() (*Artifact, Reference) {
	return n.written, n.holds.Returned()
}

// Identity returns the identity of the declared type behind the Nature; zero when there is none.
func (n Nature) Identity() Identity {
	return n.Declaration.Identity
}

// home returns the package that declares the type behind the Nature.
func (n Nature) home() string {
	return n.Declaration.importPath()
}

// sameAs reports whether the two Natures are the same type declared in the Project.
func (n Nature) sameAs(other Nature) bool {
	return n.IsDeclared() && other.IsDeclared() && n.Identity() == other.Identity()
}

// IsDeclared reports whether there is a type declared in the Project behind the Nature.
func (n Nature) IsDeclared() bool {
	return n.Declaration.IsDeclared()
}

// IsStruct reports whether the Nature is a struct declared in the Project.
func (n Nature) IsStruct() bool {
	return n.Shape == ShapeStruct
}

// IsCollection reports whether the Nature is a Collection, direct or with a type of its own.
func (n Nature) IsCollection() bool {
	return n.Shape == ShapeCollection
}

// IsDirectCollection reports whether the Collection has no type of its own (literal, pointer or alias).
func (n Nature) IsDirectCollection() bool {
	return n.IsCollection() && !n.Declaration.IsDeclared()
}

// Possession is a field located in the Project: who owns it and what it is.
type Possession struct {
	Owner  Declaration
	Field  FieldSpec
	Nature Nature
}

// HoldsCollection reports whether the field is a Collection, direct or with a type of its own.
func (p Possession) HoldsCollection() bool {
	return p.Nature.IsCollection()
}

// HoldsDirectCollection reports whether the field is a Collection without a type of its own.
func (p Possession) HoldsDirectCollection() bool {
	return p.Nature.IsDirectCollection()
}

// CollectionType returns the defined type of the Collection; zero when it is direct.
func (p Possession) CollectionType() Identity {
	return p.Nature.Identity()
}

// OwnerType returns the type that owns the field.
func (p Possession) OwnerType() Identity {
	return p.Owner.Identity
}

// Companions counts the other fields that share the type with this one.
func (p Possession) Companions() int {
	return len(p.Owner.fields()) - 1
}

// IsOwned reports whether the Possession is the field of a type, and not a package variable.
func (p Possession) IsOwned() bool {
	return p.Owner.IsDeclared()
}

// Label names the field together with its owner (e.g. Cart.items); a package variable has no owner.
func (p Possession) Label() string {
	if !p.Owner.IsDeclared() {
		return p.Field.Name
	}
	return p.Owner.name() + "." + p.Field.Name
}

// localName returns the name by which the imported package is cited in the file.
func (i Import) localName(declared string) Qualifier {
	if i.Alias != "" {
		return Qualifier(i.Alias)
	}
	if declared != "" {
		return Qualifier(declared)
	}
	return Qualifier(path.Base(i.Path))
}

type declarations map[Identity]Declaration

func (d declarations) record(source *Artifact, spec TypeSpec) {
	id := Identity{Package: source.Package, Name: spec.Name}
	if _, taken := d[id]; taken {
		return
	}
	d[id] = Declaration{Identity: id, Definition: spec.Definition, source: source}
}

type packageNames map[string]string

func (n packageNames) holds(importPath string) bool {
	_, known := n[importPath]
	return known
}

func (n packageNames) record(source *Artifact) {
	if _, known := n[source.Package]; known || source.PackageName == "" {
		return
	}
	n[source.Package] = source.PackageName
}

// fluency holds, per package, the names of the Fluent Interface methods.
type fluency map[string]map[string]bool

func (f fluency) record(source *Artifact) {
	if f[source.Package] == nil {
		f[source.Package] = make(map[string]bool)
	}
	maps.Copy(f[source.Package], source.FluentMethods())
}

// within returns a copy of the fluent methods of a package.
func (f fluency) within(importPath string) map[string]bool {
	known := make(map[string]bool, len(f[importPath]))
	maps.Copy(known, f[importPath])
	return known
}

// routine identifies a function or method by its owner and its name; functions have an owner without a name.
type routine struct {
	Owner Identity
	Name  string
}

// performedBy identifies the function or the method that a Behavior of an Artifact declares.
func performedBy(source *Artifact, behavior Behavior) routine {
	return routine{Owner: Identity{Package: source.Package, Name: behavior.OwnerType()}, Name: behavior.Name}
}

// deed is what the Project knows of a function or method: the signature, what it does with
// Collections and the Artifact where it was written.
type deed struct {
	written   *Artifact
	signature Signature
	traffic   Traffic
}

// handles returns the Handlings the function applies to the parameter at the given position, without
// those made after a conversion that is not accepted.
func (d deed) handles(position int, accepted func(Reference) bool) []HandlingKind {
	return d.traffic.handles(position, accepted)
}

// passesOn walks the Forwards the function makes of the parameter at the given position.
func (d deed) passesOn(position int) iter.Seq[Forward] {
	return d.traffic.passesOn(position)
}

// returnsTraceable reports whether what the function returns leads to some declared type.
func (d deed) returnsTraceable() bool {
	return d.signature.returnsTraceable()
}

// returning returns the type the function returns, as written, and the Artifact where it resolves.
func (d deed) returning() (*Artifact, Reference) {
	return d.written, d.signature.Result
}

// resultFor returns the type the function returns to a call written in the given Artifact, with the
// type parameters replaced by the types passed or inferred, and the Artifact where it resolves.
func (d deed) resultFor(passed Arguments, caller *Artifact) (*Artifact, Reference) {
	result, written := d.signature.resultFor(passed, caller, d.written)
	return written, result
}

// resultIn returns the type the function returns to an instance of a generic type, with the
// type parameters replaced by the types passed, and the Artifact where it resolves.
func (d deed) resultIn(passed instance) (Reference, *Artifact) {
	return d.signature.resultIn(passed, d.written)
}

// yielded returns the field or the variable the function returns as it is and the Artifact where it was written.
func (d deed) yielded() (*Artifact, Access) {
	return d.written, d.traffic.Yields
}

type deeds map[routine]deed

func (d deeds) record(source *Artifact) {
	for behavior := range source.AllBehaviors() {
		d[performedBy(source, behavior)] = deed{written: source, signature: behavior.Signature, traffic: behavior.Traffic}
	}
	for spec := range source.AllTypes() {
		d.recordInterface(source, spec)
	}
}

// recordInterface records the methods an interface declares: of them only what they return is known,
// written with the type parameters of the interface itself.
func (d deeds) recordInterface(source *Artifact, spec TypeSpec) {
	owner := Identity{Package: source.Package, Name: spec.Name}
	receiver := spec.asReceiver()
	for method := range spec.AllMethods() {
		d[routine{Owner: owner, Name: method.Name}] = deed{written: source, signature: Signature{Receiver: receiver, Result: method.Result}}
	}
}

// variable is a package variable, together with the Artifact that declares it.
type variable struct {
	spec    VariableSpec
	written *Artifact
}

type variables map[Identity]variable

func (v variables) record(source *Artifact) {
	for spec := range source.AllVariables() {
		v[Identity{Package: source.Package, Name: spec.Name}] = variable{spec: spec, written: source}
	}
}

// behaved holds the types of the Project that declare some method. A package function enters with
// an owner without a name, which identifies no type.
type behaved map[Identity]bool

func (b behaved) record(source *Artifact) {
	for behavior := range source.AllBehaviors() {
		b[performedBy(source, behavior).Owner] = true
	}
}

// repertoire is what the Project knows of the code that runs: what each function or method does, which
// types declare methods and, per package, which methods belong to a Fluent Interface.
type repertoire struct {
	deeds   deeds
	behaved behaved
	fluent  fluency
}

func (r repertoire) record(source *Artifact) {
	r.deeds.record(source)
	r.behaved.record(source)
	r.fluent.record(source)
}

// deedOf returns what the Project knows of the identified function or method.
func (r repertoire) deedOf(called routine) (deed, bool) {
	known, found := r.deeds[called]
	return known, found
}

// declaresMethods reports whether the identified type declares any method.
func (r repertoire) declaresMethods(id Identity) bool {
	return r.behaved[id]
}

// fluentFor returns the Fluent Interface methods the Artifact can chain: those of its own
// package, in any file, and those of the packages of the Project it imports.
func (r repertoire) fluentFor(within *Artifact) map[string]bool {
	fluent := r.fluent.within(within.Package)
	for imported := range within.AllImports() {
		maps.Copy(fluent, r.fluent[imported.Path])
	}
	return fluent
}

// atlas keeps what the Project declares: the types, the packages, the repertoire, the package
// variables and the counted files. It decides which type, function, variable or package a
// Reference written in an Artifact names, and the size of a type or a package. It is the only
// collaborator that record fills.
type atlas struct {
	declarations declarations
	packages     packageNames
	repertoire   repertoire
	variables    variables
	census       census
}

func newAtlas() atlas {
	return atlas{
		declarations: declarations{},
		packages:     packageNames{},
		repertoire:   repertoire{deeds: deeds{}, behaved: behaved{}, fluent: fluency{}},
		variables:    variables{},
		census:       census{},
	}
}

func (a atlas) record(source *Artifact) {
	a.packages.record(source)
	a.repertoire.record(source)
	a.variables.record(source)
	a.census.record(source)
	for spec := range source.AllTypes() {
		a.declarations.record(source, spec)
	}
}

// declares reports whether the Project declares the identified type.
func (a atlas) declares(id Identity) bool {
	_, found := a.declarations[id]
	return found
}

// fieldsOwnedBy returns the direct possessions of a type of the Artifact's package.
func (a atlas) fieldsOwnedBy(within *Artifact, typeName string) map[string]bool {
	owner, _ := a.declared(within, Named("", typeName))
	return owner.fieldNames()
}

// fluentMethods returns the Fluent Interface methods the Artifact can chain.
func (a atlas) fluentMethods(within *Artifact) map[string]bool {
	return a.repertoire.fluentFor(within)
}

// deedOf returns what the Project knows of the identified function or method.
func (a atlas) deedOf(called routine) (deed, bool) {
	return a.repertoire.deedOf(called)
}

// declaresMethods reports whether the identified type declares any method.
func (a atlas) declaresMethods(id Identity) bool {
	return a.repertoire.declaresMethods(id)
}

// includes reports whether the package is part of the Project.
func (a atlas) includes(importPath string) bool {
	return a.packages.holds(importPath)
}

// linesOf returns the lines of a type's declaration plus those of its methods, wherever they are
// in the Artifact's package.
func (a atlas) linesOf(within *Artifact, spec TypeSpec) int {
	return spec.LineCount + a.census.methodLines(within.Package, spec.Name)
}

// fileCount returns how many counted files the Artifact's package has.
func (a atlas) fileCount(within *Artifact) int {
	return len(a.census[within.Package])
}

// leads reports whether the Artifact is the first counted file of its package.
func (a atlas) leads(within *Artifact) bool {
	paths := a.census.paths(within.Package)
	return len(paths) > 0 && paths[0] == within.Path
}

// reading decides what a Reference written in an Artifact is: the nature it has, looking through
// aliases, defined types, package variables and what functions return.
type reading struct {
	atlas atlas
}

// lineage decides which declaration answers to a member name: the method or the field of the
// type itself or the one promoted by an embedded type, and whether a type has behavior.
type lineage struct {
	atlas   atlas
	reading reading
}

// passage resolves where a step of a path lands, as a Nature, for possessions and calls: the
// field reached, the element a collection holds, what a method returns (only when it leads to a
// traceable type) or what calling a function value returns, and which function or method a call
// invokes. It knows nothing of the package of a type outside the Project; course, which needs
// it, resolves the hops of a Chain on its own.
type passage struct {
	atlas   atlas
	reading reading
	lineage lineage
}

// Project is the body of code an audit can consult to understand its target.
// It ends where external libraries begin: outside types are not resolved.
type Project struct {
	atlas      atlas
	reading    reading
	trail      trail
	forwarding forwarding
	course     course
}

// Assemble gathers the type declarations of all Artifacts into a Project.
func Assemble(artifacts []*Artifact) *Project {
	project := &Project{atlas: newAtlas()}
	for _, source := range artifacts {
		project.admit(source)
	}
	// The collaborators are built after the last record, each holding the ones built before it.
	project.reading = reading{atlas: project.atlas}
	members := lineage{atlas: project.atlas, reading: project.reading}
	steps := passage{atlas: project.atlas, reading: project.reading, lineage: members}
	project.trail = trail{atlas: project.atlas, reading: project.reading, lineage: members, passage: steps}
	project.forwarding = forwarding{atlas: project.atlas, passage: steps, trail: project.trail}
	project.course = course{atlas: project.atlas, reading: project.reading, lineage: members}
	return project
}

func (p *Project) admit(source *Artifact) {
	if source == nil {
		return
	}
	p.atlas.record(source)
}

// Declares reports whether the Project declares the identified type.
func (p *Project) Declares(id Identity) bool {
	return p.atlas.declares(id)
}

// FieldsOwnedBy returns the direct Possessions of a type of the Artifact's package,
// even when the type is declared in another file of that package.
func (p *Project) FieldsOwnedBy(within *Artifact, typeName string) map[string]bool {
	return p.atlas.fieldsOwnedBy(within, typeName)
}

// FluentMethods returns the Fluent Interface methods the Artifact can chain:
// those of its own package, in any file, and those of the packages of the Project it imports.
func (p *Project) FluentMethods(within *Artifact) map[string]bool {
	return p.atlas.fluentMethods(within)
}

// NatureOf resolves a Reference written in an Artifact, looking through aliases and defined types.
func (p *Project) NatureOf(within *Artifact, ref Reference) Nature {
	return p.reading.nature(within, ref)
}

// Possessions returns the fields of a type declared in the Artifact, with their Nature already resolved.
func (p *Project) Possessions(within *Artifact, spec TypeSpec) []Possession {
	owner := Declaration{
		Identity:   Identity{Package: within.Package, Name: spec.Name},
		Definition: spec.Definition,
		source:     within,
	}
	possessions := make([]Possession, 0, spec.FieldCount())
	for field := range spec.AllFields() {
		possessions = append(possessions, Possession{
			Owner:  owner,
			Field:  field,
			Nature: p.NatureOf(within, field.Type),
		})
	}
	return possessions
}

// Locate follows an Access step by step up to the final Possession (e.g. order.cart.items), looking
// through Collection elements and method results. The final Possession is a field, a package variable
// or what a call delivers as it is (e.g. c.Items() when Items returns c.items).
func (p *Project) Locate(within *Artifact, subject Access) (Possession, bool) {
	return p.trail.locate(within, subject, 0)
}

// Relay is a Handling applied to a field after it was handed over to another function: what was
// done with the parameter that received it, and who did it.
type Relay struct {
	Kind      HandlingKind
	Performer Identity // Type that owns the handling method; without a name when it is a package function
	Routine   string   // Name of the function or the method that received the field in the call
}

// StrongerThan reports whether this Handling is stronger than the other;
// any Handling is stronger than none.
func (r Relay) StrongerThan(other Relay) bool {
	return r.Kind.StrongerThan(other.Kind)
}

// Relays resolves a Handover: it finds in the Project the function or the method called and returns
// everything done with the parameter that receives the field, by it and by those it passes it on to.
// There is no Relay when the call is not resolved or when no one handles that parameter.
func (p *Project) Relays(within *Artifact, handover Handover) []Relay {
	return p.forwarding.relays(within, handover)
}

func (a atlas) declared(within *Artifact, ref Reference) (Declaration, bool) {
	if within == nil || !ref.IsNamed() {
		return Declaration{}, false
	}
	pkg, known := a.packageBehind(within, ref.Qualifier)
	if !known {
		return Declaration{}, false
	}
	declaration, found := a.declarations[Identity{Package: pkg, Name: ref.Name}]
	return declaration, found
}

func (a atlas) packageBehind(within *Artifact, qualifier Qualifier) (string, bool) {
	if qualifier.withinPackage() {
		return within.Package, true
	}
	return within.importedAs(qualifier, a.packages)
}

func (a atlas) variableNamed(within *Artifact, root Reference) (variable, bool) {
	if within == nil {
		return variable{}, false
	}
	pkg, _ := a.packageBehind(within, root.Qualifier)
	held, found := a.variables[Identity{Package: pkg, Name: root.Name}]
	return held, found
}

// nature resolves a Reference written in an Artifact, starting at depth zero.
func (r reading) nature(within *Artifact, ref Reference) Nature {
	return r.natureOf(within, ref, 0)
}

func (r reading) natureOf(within *Artifact, ref Reference, depth int) Nature {
	if ref.Holds() || ref.Shape == ShapeFunction {
		return Nature{Shape: ref.Shape, holds: ref, written: within}
	}
	if ref.Shape == ShapeResult {
		return r.natureOfResult(within, ref, depth)
	}
	if ref.Shape == ShapeVariable {
		return r.natureOfVariable(within, ref, depth)
	}
	declaration, found := r.atlas.declared(within, ref)
	if !found || depth >= resolutionDepth {
		return Nature{Shape: ShapeOpaque}
	}
	nature := r.natureOfDeclaration(declaration, depth)
	return nature.instantiated(ref, within)
}

// natureOfResult resolves what a package function returns, with the type parameters of a generic
// function replaced by the types passed or inferred. When there is no function with that name,
// the call is read as a conversion to the type of the same name (e.g. Cart(x)).
func (r reading) natureOfResult(within *Artifact, ref Reference, depth int) Nature {
	if within == nil || depth >= resolutionDepth {
		return Nature{Shape: ShapeOpaque}
	}
	pkg, _ := r.atlas.packageBehind(within, ref.Qualifier)
	returned, found := r.atlas.deedOf(routine{Owner: Identity{Package: pkg}, Name: ref.Name})
	if !found {
		return r.natureOf(within, Named(ref.Qualifier, ref.Name), depth+1)
	}
	written, result := returned.resultFor(ref.Arguments, within)
	return r.natureOf(written, result, depth+1)
}

// natureOfVariable resolves the type of a package variable.
func (r reading) natureOfVariable(within *Artifact, ref Reference, depth int) Nature {
	held, found := r.atlas.variableNamed(within, ref)
	if !found || depth >= resolutionDepth {
		return Nature{Shape: ShapeOpaque}
	}
	return r.natureOf(held.written, held.spec.Type, depth+1)
}

func (r reading) natureOfDeclaration(declaration Declaration, depth int) Nature {
	underlying := declaration.underlying()
	if underlying.Shape == ShapeStruct {
		return Nature{Shape: ShapeStruct, Declaration: declaration}
	}
	inner := r.natureOf(declaration.source, underlying, depth+1)
	if declaration.isAlias() {
		return inner
	}
	if inner.IsStruct() {
		return Nature{Shape: ShapeStruct, Declaration: declaration.adopting(inner.Declaration)}
	}
	// A type defined over a collection is its dedicated type; over anything else (interface,
	// function, primitive) it is opaque, but it is still the owner of its methods.
	inner.Declaration = declaration
	return inner
}

// methodOf identifies the method a value of the given Nature answers to by name: the one of the type
// itself or, if it does not declare it, the one promoted by an embedded type.
func (l lineage) methodOf(holder Nature, name string) (routine, bool) {
	if !holder.IsDeclared() {
		return routine{}, false
	}
	return l.methodAmong(holder.Declaration, name, 0)
}

func (l lineage) methodAmong(owner Declaration, name string, depth int) (routine, bool) {
	own := routine{Owner: owner.Identity, Name: name}
	if _, declared := l.atlas.deedOf(own); declared {
		return own, true
	}
	if depth >= resolutionDepth {
		return routine{}, false
	}
	return l.promotedMethod(owner, owner.fields(), name, depth)
}

// promotedMethod tries each embedded field in order until one of them promotes the method sought.
func (l lineage) promotedMethod(owner Declaration, candidates Fields, name string, depth int) (routine, bool) {
	if len(candidates) == 0 {
		return routine{}, false
	}
	if promoted, found := l.methodEmbeddedIn(owner, candidates[0], name, depth); found {
		return promoted, true
	}
	return l.promotedMethod(owner, candidates[1:], name, depth)
}

func (l lineage) methodEmbeddedIn(owner Declaration, embedded FieldSpec, name string, depth int) (routine, bool) {
	inner := l.reading.nature(owner.source, embedded.Type)
	if !embedded.Kind.IsEmbedded() || !inner.IsDeclared() {
		return routine{}, false
	}
	return l.methodAmong(inner.Declaration, name, depth+1)
}

func (l lineage) possessionOf(holder Nature, fieldName string) (Possession, bool) {
	if !holder.IsStruct() {
		return Possession{}, false
	}
	owner, field, found := l.fieldOf(holder.Declaration, fieldName, 0)
	if !found {
		return Possession{}, false
	}
	return Possession{Owner: owner, Field: field, Nature: l.reading.nature(holder.typeOfField(owner, field))}, true
}

// fieldOf looks for the field in the type itself and, failing that, in the embedded types (promoted fields).
func (l lineage) fieldOf(owner Declaration, name string, depth int) (Declaration, FieldSpec, bool) {
	if own, found := owner.field(name); found {
		return owner, own, true
	}
	if depth >= resolutionDepth {
		return Declaration{}, FieldSpec{}, false
	}
	return l.promotedAmong(owner, owner.fields(), name, depth)
}

// promotedAmong tries each candidate field in order until one of them promotes the field sought.
func (l lineage) promotedAmong(owner Declaration, candidates Fields, name string, depth int) (Declaration, FieldSpec, bool) {
	if len(candidates) == 0 {
		return Declaration{}, FieldSpec{}, false
	}
	if promotedOwner, promoted, found := l.promotedField(owner, candidates[0], name, depth); found {
		return promotedOwner, promoted, true
	}
	return l.promotedAmong(owner, candidates[1:], name, depth)
}

func (l lineage) promotedField(owner Declaration, embedded FieldSpec, name string, depth int) (Declaration, FieldSpec, bool) {
	if !embedded.Kind.IsEmbedded() {
		return Declaration{}, FieldSpec{}, false
	}
	inner := l.reading.nature(owner.source, embedded.Type)
	if !inner.IsStruct() {
		return Declaration{}, FieldSpec{}, false
	}
	return l.fieldOf(inner.Declaration, name, depth+1)
}

// isObject reports whether the nature is a type of the Project with behavior, and not a data structure.
func (l lineage) isObject(nature Nature) bool {
	return l.behaves(nature, 0)
}

// behaves reports whether a type declared in the Project has behavior: it is not a struct, it
// declares a method, or it embeds a type that has behavior, whose methods become its own.
func (l lineage) behaves(nature Nature, depth int) bool {
	if !nature.IsDeclared() || depth >= resolutionDepth {
		return false
	}
	if !nature.IsStruct() || l.atlas.declaresMethods(nature.Identity()) {
		return true
	}
	return l.embedsBehavior(nature.Declaration, depth)
}

// embedsBehavior reports whether any embedded field of the struct is a type with behavior.
func (l lineage) embedsBehavior(owner Declaration, depth int) bool {
	return owner.embedsAny(func(embedded FieldSpec) bool {
		return l.behaves(l.reading.nature(owner.source, embedded.Type), depth+1)
	})
}

// routineBehind identifies the function or the method a call invokes.
func (p passage) routineBehind(within *Artifact, call Access) (routine, bool) {
	receiver, method, isMethod := call.beforeCall()
	if !isMethod {
		return p.functionBehind(within, call)
	}
	holder, found := p.walk(p.reading.nature(within, call.Root), receiver)
	if !found {
		return routine{}, false
	}
	return p.lineage.methodOf(holder, method)
}

// functionBehind identifies the package function invoked by a call without a receiver.
func (p passage) functionBehind(within *Artifact, call Access) (routine, bool) {
	function, isFunction := call.function()
	if within == nil || !isFunction {
		return routine{}, false
	}
	pkg, known := p.atlas.packageBehind(within, function.Qualifier)
	return routine{Owner: Identity{Package: pkg}, Name: function.Name}, known
}

// walk goes through every step of a path and returns the nature reached at the end.
func (p passage) walk(holder Nature, steps Path) (Nature, bool) {
	if len(steps) == 0 {
		return holder, true
	}
	next, found := p.past(holder, steps[0])
	if !found {
		return Nature{}, false
	}
	return p.walk(next, steps[1:])
}

// past returns the Nature reached after an intermediate step of the path.
func (p passage) past(holder Nature, step string) (Nature, bool) {
	if step == elementStep {
		return p.heldBy(holder, holder.element())
	}
	if step == leadingStep {
		return p.heldBy(holder, holder.leading())
	}
	if method, isCall := strings.CutSuffix(step, callSuffix); isCall {
		return p.resultOf(holder, method)
	}
	reached, found := p.lineage.possessionOf(holder, step)
	return reached.Nature, found
}

// heldBy returns the Nature of what a Collection or an iterator holds.
func (p passage) heldBy(holder Nature, held Reference) (Nature, bool) {
	if !holder.holdsElements() {
		return Nature{}, false
	}
	return p.reading.nature(holder.written, held), true
}

// resultOf returns the Nature of what a method returns: the one of the type itself, the one promoted
// by an embedded type or the one declared by an interface. Without a method of that name, it is the
// call of a value of function type: the value itself (without a name) or a field of it (s.load()).
func (p passage) resultOf(holder Nature, method string) (Nature, bool) {
	called, found := p.lineage.methodOf(holder, method)
	if !found {
		return p.invoked(holder, method)
	}
	returned, _ := p.atlas.deedOf(called)
	if !returned.returnsTraceable() {
		return Nature{}, false
	}
	return p.reading.nature(holder.typeOfResult(returned)), true
}

// invoked returns the Nature of what the call of a value of function type returns: the value
// itself, when there is no name, or the field with that name. The function type written in the code
// says what the call returns, whatever function is held there.
func (p passage) invoked(holder Nature, field string) (Nature, bool) {
	function, found := p.functionIn(holder, field)
	written, result := function.returned()
	return p.reading.nature(written, result), found && result.IsTraceable()
}

// functionIn returns the Nature of the value called: the value itself, when there is no name, or the
// field with that name.
func (p passage) functionIn(holder Nature, field string) (Nature, bool) {
	if field == "" {
		return holder, true
	}
	reached, found := p.lineage.possessionOf(holder, field)
	return reached.Nature, found
}
