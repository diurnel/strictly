package artifact

import (
	"iter"
	"maps"
	"path"
	"strings"
)

// resolutionDepth limita quantos saltos de alias, tipo definido ou campo embutido são seguidos,
// protegendo a resolução contra declarações cíclicas.
const resolutionDepth = 8

// Identity identifica um tipo declarado no Project pelo pacote e pelo nome.
type Identity struct {
	Package string
	Name    string
}

// IsZero informa se a Identity não identifica tipo algum.
func (i Identity) IsZero() bool {
	return i == Identity{}
}

// String escreve a Identity como <pacote>.<Nome>.
func (i Identity) String() string {
	return i.Package + "." + i.Name
}

// Declaration é um tipo declarado no Project, junto do Artifact que o declara.
type Declaration struct {
	Identity   Identity
	Definition Definition
	source     *Artifact
}

// IsDeclared informa se há um tipo declarado, e não o valor zero.
func (d Declaration) IsDeclared() bool {
	return !d.Identity.IsZero()
}

// field devolve a posse direta do tipo declarado com o nome dado.
func (d Declaration) field(name string) (FieldSpec, bool) {
	return d.Definition.field(name)
}

// fieldNames devolve um índice rápido das posses diretas do tipo declarado.
func (d Declaration) fieldNames() map[string]bool {
	return d.Definition.fieldNames()
}

// embedsAny informa se algum campo embutido do tipo satisfaz a condição.
func (d Declaration) embedsAny(matches func(FieldSpec) bool) bool {
	return d.Definition.embedsAny(matches)
}

// parameters devolve os parâmetros de tipo do tipo declarado.
func (d Declaration) parameters() Parameters {
	return d.Definition.Parameters
}

// fields devolve as posses diretas do tipo declarado.
func (d Declaration) fields() Fields {
	return d.Definition.Fields
}

// name devolve o nome do tipo declarado.
func (d Declaration) name() string {
	return d.Identity.Name
}

// importPath devolve a identidade (o caminho de importação) do pacote que declara o tipo.
func (d Declaration) importPath() string {
	return d.Identity.Package
}

// underlying devolve a forma do tipo subjacente.
func (d Declaration) underlying() Reference {
	return d.Definition.Underlying
}

// isAlias informa se a declaração é um alias transparente.
func (d Declaration) isAlias() bool {
	return d.Definition.IsAlias
}

// adopting devolve a declaração com os campos de outra (ex: type Special Cart).
func (d Declaration) adopting(inner Declaration) Declaration {
	d.Definition = d.Definition.adopting(inner.Definition)
	d.source = inner.source
	return d
}

// Nature é o que uma Reference realmente é depois de resolvida no Project.
type Nature struct {
	Shape       Shape
	Declaration Declaration // Tipo declarado por trás da natureza; zero para coleção direta ou tipo de fora do Project
	holds       Reference   // A coleção, o iterador ou o tipo função como foi escrito, com o tipo do que guarda ou devolve
	written     *Artifact   // Artifact onde esse tipo foi escrito
	instance    instance    // Tipos passados, quando a natureza é a instância de um tipo genérico
}

// instantiated devolve a natureza como instância de um tipo genérico, com os tipos escritos
// na Reference que levou até ela.
func (n Nature) instantiated(ref Reference, within *Artifact) Nature {
	n.instance = instance{arguments: ref.Arguments, written: within}
	return n
}

// typeOfField devolve o Artifact onde o tipo de um campo desta natureza se resolve e esse tipo,
// com os parâmetros de tipo trocados pelos tipos passados.
func (n Nature) typeOfField(owner Declaration, field FieldSpec) (*Artifact, Reference) {
	held, written := n.instance.resolve(owner.parameters(), field.Type, owner.source)
	return written, held
}

// typeOfPossession devolve onde se resolve e qual é o tipo de uma posse alcançada nesta natureza.
func (n Nature) typeOfPossession(reached Possession) (*Artifact, Reference) {
	return n.typeOfField(reached.Owner, reached.Field)
}

// typeOfResult devolve o Artifact onde o tipo devolvido por um método desta natureza se resolve
// e esse tipo, com os parâmetros de tipo trocados pelos tipos passados.
func (n Nature) typeOfResult(returned deed) (*Artifact, Reference) {
	result, written := returned.resultIn(n.instance)
	return written, result
}

// holdsElements informa se a natureza guarda elementos: uma coleção ou um iterador.
func (n Nature) holdsElements() bool {
	return n.holds.Holds()
}

// element devolve a Reference do que a coleção ou o iterador de pares guarda.
func (n Nature) element() Reference {
	return n.holds.Element()
}

// leading devolve a Reference do que um iterador entrega à primeira variável de um range.
func (n Nature) leading() Reference {
	return n.holds.Leading()
}

// returned devolve onde se resolve e qual é o tipo do que uma função desta natureza devolve
// quando é chamada; opaco quando a natureza não é a de um tipo função escrito no código.
func (n Nature) returned() (*Artifact, Reference) {
	return n.written, n.holds.Returned()
}

// Identity devolve a identidade do tipo declarado por trás da natureza; zero quando não há.
func (n Nature) Identity() Identity {
	return n.Declaration.Identity
}

// home devolve o pacote que declara o tipo por trás da natureza.
func (n Nature) home() string {
	return n.Declaration.importPath()
}

// sameAs informa se as duas naturezas são o mesmo tipo declarado no Project.
func (n Nature) sameAs(other Nature) bool {
	return n.IsDeclared() && other.IsDeclared() && n.Identity() == other.Identity()
}

// IsDeclared informa se há um tipo declarado no Project por trás da natureza.
func (n Nature) IsDeclared() bool {
	return n.Declaration.IsDeclared()
}

// IsStruct informa se a natureza é uma estrutura declarada no Project.
func (n Nature) IsStruct() bool {
	return n.Shape == ShapeStruct
}

// IsCollection informa se a natureza é uma coleção, direta ou de tipo próprio.
func (n Nature) IsCollection() bool {
	return n.Shape == ShapeCollection
}

// IsDirectCollection informa se a coleção não tem tipo próprio (literal, ponteiro ou alias).
func (n Nature) IsDirectCollection() bool {
	return n.IsCollection() && !n.Declaration.IsDeclared()
}

// Possession é um campo localizado no Project: quem o possui e o que ele é.
type Possession struct {
	Owner  Declaration
	Field  FieldSpec
	Nature Nature
}

// HoldsCollection informa se o campo é uma coleção, direta ou de tipo próprio.
func (p Possession) HoldsCollection() bool {
	return p.Nature.IsCollection()
}

// HoldsDirectCollection informa se o campo é uma coleção sem tipo próprio.
func (p Possession) HoldsDirectCollection() bool {
	return p.Nature.IsDirectCollection()
}

// CollectionType devolve o tipo definido da coleção; zero quando ela é direta.
func (p Possession) CollectionType() Identity {
	return p.Nature.Identity()
}

// OwnerType devolve o tipo que possui o campo.
func (p Possession) OwnerType() Identity {
	return p.Owner.Identity
}

// Companions conta os outros campos que dividem o tipo com este.
func (p Possession) Companions() int {
	return len(p.Owner.fields()) - 1
}

// IsOwned informa se a posse é o campo de um tipo, e não uma variável de pacote.
func (p Possession) IsOwned() bool {
	return p.Owner.IsDeclared()
}

// Label nomeia o campo junto do seu dono (ex: Cart.items); uma variável de pacote não tem dono.
func (p Possession) Label() string {
	if !p.Owner.IsDeclared() {
		return p.Field.Name
	}
	return p.Owner.name() + "." + p.Field.Name
}

// localName devolve o nome pelo qual o pacote importado é citado no arquivo.
func (i Import) localName(declared string) string {
	if i.Alias != "" {
		return i.Alias
	}
	if declared != "" {
		return declared
	}
	return path.Base(i.Path)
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

// fluency guarda, por pacote, os nomes dos métodos de Fluent Interface.
type fluency map[string]map[string]bool

func (f fluency) record(source *Artifact) {
	if f[source.Package] == nil {
		f[source.Package] = make(map[string]bool)
	}
	maps.Copy(f[source.Package], source.FluentMethods())
}

// within devolve uma cópia dos métodos fluentes de um pacote.
func (f fluency) within(importPath string) map[string]bool {
	known := make(map[string]bool, len(f[importPath]))
	maps.Copy(known, f[importPath])
	return known
}

// routine identifica uma função ou método pelo dono e pelo nome; funções têm dono sem nome.
type routine struct {
	Owner Identity
	Name  string
}

// performedBy identifica a função ou o método que um Behavior de um Artifact declara.
func performedBy(source *Artifact, behavior Behavior) routine {
	return routine{Owner: Identity{Package: source.Package, Name: behavior.OwnerType()}, Name: behavior.Name}
}

// deed é o que o Project sabe de uma função ou método: a assinatura, o que faz com coleções e o
// Artifact onde foi escrito.
type deed struct {
	written   *Artifact
	signature Signature
	traffic   Traffic
}

// handles devolve as manipulações que a função aplica ao parâmetro da posição dada, sem as feitas
// depois de uma conversão que não é aceita.
func (d deed) handles(position int, accepted func(Reference) bool) []HandlingKind {
	return d.traffic.handles(position, accepted)
}

// passesOn percorre os repasses que a função faz do parâmetro da posição dada.
func (d deed) passesOn(position int) iter.Seq[Forward] {
	return d.traffic.passesOn(position)
}

// returnsTraceable informa se o que a função devolve leva a algum tipo declarado.
func (d deed) returnsTraceable() bool {
	return d.signature.returnsTraceable()
}

// returning devolve o tipo que a função devolve, como foi escrito, e o Artifact onde ele se resolve.
func (d deed) returning() (*Artifact, Reference) {
	return d.written, d.signature.Result
}

// resultFor devolve o tipo que a função devolve a uma chamada escrita no Artifact dado, com os
// parâmetros de tipo trocados pelos tipos passados ou deduzidos, e o Artifact onde ele se resolve.
func (d deed) resultFor(passed Arguments, caller *Artifact) (*Artifact, Reference) {
	result, written := d.signature.resultFor(passed, caller, d.written)
	return written, result
}

// resultIn devolve o tipo que a função devolve a uma instância de um tipo genérico, com os
// parâmetros de tipo trocados pelos tipos passados, e o Artifact onde ele se resolve.
func (d deed) resultIn(passed instance) (Reference, *Artifact) {
	return d.signature.resultIn(passed, d.written)
}

// yielded devolve o campo ou a variável que a função devolve como está e o Artifact onde ela foi escrita.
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

// recordInterface registra os métodos que uma interface declara: deles só se sabe o que devolvem,
// escrito com os parâmetros de tipo da própria interface.
func (d deeds) recordInterface(source *Artifact, spec TypeSpec) {
	owner := Identity{Package: source.Package, Name: spec.Name}
	receiver := spec.asReceiver()
	for method := range spec.AllMethods() {
		d[routine{Owner: owner, Name: method.Name}] = deed{written: source, signature: Signature{Receiver: receiver, Result: method.Result}}
	}
}

// variable é uma variável de pacote, junto do Artifact que a declara.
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

// behaved guarda os tipos do Project que declaram algum método. Uma função de pacote entra com
// dono sem nome, que não identifica tipo algum.
type behaved map[Identity]bool

func (b behaved) record(source *Artifact) {
	for behavior := range source.AllBehaviors() {
		b[performedBy(source, behavior).Owner] = true
	}
}

// repertoire é o que o Project sabe do código que executa: o que cada função ou método faz, quais
// tipos declaram métodos e, por pacote, quais métodos são de Fluent Interface.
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

// deedOf devolve o que o Project sabe da função ou do método identificado.
func (r repertoire) deedOf(called routine) (deed, bool) {
	known, found := r.deeds[called]
	return known, found
}

// declaresMethods informa se o tipo identificado declara algum método.
func (r repertoire) declaresMethods(id Identity) bool {
	return r.behaved[id]
}

// fluentFor devolve os métodos de Fluent Interface que o Artifact pode encadear: os do seu próprio
// pacote, em qualquer arquivo, e os dos pacotes do Project que ele importa.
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

// Declares informa se o Project declara o tipo identificado.
func (p *Project) Declares(id Identity) bool {
	return p.atlas.declares(id)
}

// FieldsOwnedBy devolve as posses diretas de um tipo do pacote do Artifact,
// mesmo quando o tipo é declarado em outro arquivo desse pacote.
func (p *Project) FieldsOwnedBy(within *Artifact, typeName string) map[string]bool {
	return p.atlas.fieldsOwnedBy(within, typeName)
}

// FluentMethods devolve os métodos de Fluent Interface que o Artifact pode encadear:
// os do seu próprio pacote, em qualquer arquivo, e os dos pacotes do Project que ele importa.
func (p *Project) FluentMethods(within *Artifact) map[string]bool {
	return p.atlas.fluentMethods(within)
}

// NatureOf resolve uma Reference escrita em um Artifact, atravessando alias e tipos definidos.
func (p *Project) NatureOf(within *Artifact, ref Reference) Nature {
	return p.reading.nature(within, ref)
}

// Possessions devolve os campos de um tipo declarado no Artifact, já com a natureza resolvida.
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

// Locate segue um Access passo a passo até a posse final (ex: order.cart.items), atravessando
// elementos de coleção e resultados de método. A posse final é um campo, uma variável de pacote
// ou o que uma chamada entrega como está (ex: c.Items() quando Items devolve c.items).
func (p *Project) Locate(within *Artifact, subject Access) (Possession, bool) {
	return p.trail.locate(within, subject, 0)
}

// Relay é uma manipulação aplicada a um campo depois de entregue a outra função: o que foi
// feito com o parâmetro que o recebeu, e quem fez.
type Relay struct {
	Kind      HandlingKind
	Performer Identity // Tipo dono do método que manipula; sem nome quando é uma função de pacote
	Routine   string   // Nome da função ou do método que recebeu o campo na chamada
}

// StrongerThan informa se esta manipulação é mais forte do que a outra;
// qualquer manipulação é mais forte do que nenhuma.
func (r Relay) StrongerThan(other Relay) bool {
	return r.Kind.StrongerThan(other.Kind)
}

// Relays resolve um Handover: encontra no Project a função ou o método chamado e devolve tudo o
// que é feito com o parâmetro que recebe o campo, por ele e por quem ele o repassa adiante.
// Não há Relay quando a chamada não é resolvida ou quando ninguém manipula esse parâmetro.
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

func (a atlas) packageBehind(within *Artifact, qualifier string) (string, bool) {
	if qualifier == "" {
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

// methodOf identifica o método que um valor da natureza dada atende pelo nome: o do próprio
// tipo ou, se ele não o declara, o promovido por um tipo embutido.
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

// promotedMethod tenta cada campo embutido em ordem até um deles promover o método procurado.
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

// past devolve a natureza alcançada depois de um passo intermediário do caminho.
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

// heldBy devolve a natureza do que uma coleção ou um iterador guarda.
func (p passage) heldBy(holder Nature, held Reference) (Nature, bool) {
	if !holder.holdsElements() {
		return Nature{}, false
	}
	return p.reading.nature(holder.written, held), true
}

// resultOf devolve a natureza do que um método devolve: o do próprio tipo, o promovido por um
// tipo embutido ou o declarado por uma interface. Sem método com esse nome, é a chamada de um
// valor de tipo função: o próprio valor (sem nome) ou um campo dele (s.load()).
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

// invoked devolve a natureza do que devolve a chamada de um valor de tipo função: o próprio
// valor, quando não há nome, ou o campo com esse nome. O tipo função escrito no código diz o que
// a chamada devolve, seja qual for a função guardada ali.
func (p passage) invoked(holder Nature, field string) (Nature, bool) {
	function, found := p.functionIn(holder, field)
	written, result := function.returned()
	return p.reading.nature(written, result), found && result.IsTraceable()
}

// functionIn devolve a natureza do valor chamado: o próprio valor, quando não há nome, ou o
// campo com esse nome.
func (p passage) functionIn(holder Nature, field string) (Nature, bool) {
	if field == "" {
		return holder, true
	}
	reached, found := p.lineage.possessionOf(holder, field)
	return reached.Nature, found
}
