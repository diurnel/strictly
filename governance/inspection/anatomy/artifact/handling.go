package artifact

import (
	"iter"
	"slices"
	"strings"
)

// HandlingKind classifica o que um Behavior faz com uma coleção.
type HandlingKind string

// O que um Behavior pode fazer com uma coleção: alterá-la, percorrê-la ou derivar um valor dela.
const (
	HandlingMutation    HandlingKind = "MUTATION"
	HandlingIteration   HandlingKind = "ITERATION"
	HandlingAggregation HandlingKind = "AGGREGATION"
)

// Access identifica um campo alcançado a partir de uma variável de tipo conhecido
// (ex: c.items => Root Cart, Path [items]). O caminho também pode passar pelo elemento de uma
// coleção (orders[0].lines) e pelo resultado de um método (repo.Cart().items).
type Access struct {
	Root Reference
	Path Path
	Via  Reference // Tipo para o qual o valor é convertido (byPrice(c.items)); zero quando não há conversão
}

// Converted devolve o Access do valor convertido para o tipo nomeado (ex: byPrice(c.items)). Como
// a sintaxe é a mesma de uma chamada, o Project decide se o nome é de um tipo ou de uma função.
func (a Access) Converted(target Reference) Access {
	a.Via = target
	return a
}

// IsTraceable informa se o Access parte de algo que leva a um tipo declarado.
func (a Access) IsTraceable() bool {
	return a.Root.IsTraceable()
}

// asCall devolve o Access do que T(x) devolve quando T é o nome de uma função, e não de um tipo.
func (a Access) asCall() Access {
	return Access{Root: Result(a.Via.Qualifier, a.Via.Name)}
}

// IsConverted informa se o Access é o de um valor convertido para outro tipo.
func (a Access) IsConverted() bool {
	return a.Via.IsNamed()
}

// unconverted devolve o Access do valor antes da conversão.
func (a Access) unconverted() Access {
	a.Via = Reference{}
	return a
}

// Passing devolve o Access do resultado de uma função chamada com valores dos tipos dados,
// quando a chamada não escreve os tipos passados: deles o Project deduz os parâmetros de tipo de
// uma função genérica. Qualquer outro Access volta como veio.
func (a Access) Passing(given ...Reference) Access {
	if len(a.Path) > 0 || a.Root.Shape != ShapeResult || a.Root.isInstance() {
		return a
	}
	a.Root.Arguments = InferredFrom(given...)
	return a
}

// Reaching devolve um novo Access um campo mais fundo, sem alterar o original.
func (a Access) Reaching(field string) Access {
	return a.onward().stepping(field)
}

// Element devolve o Access de um elemento da coleção apontada por este.
func (a Access) Element() Access {
	return a.onward().element()
}

func (a Access) element() Access {
	if len(a.Path) == 0 && a.Root.Holds() {
		return Access{Root: a.Root.Element()}
	}
	return a.stepping(elementStep)
}

// Leading devolve o Access do que a primeira variável de um range recebe: o elemento,
// quando se percorre um iterador de um valor por vez; nada rastreável, em qualquer outro caso.
func (a Access) Leading() Access {
	return a.onward().leading()
}

func (a Access) leading() Access {
	if len(a.Path) == 0 && a.Root.Holds() {
		return Access{Root: a.Root.Leading()}
	}
	return a.stepping(leadingStep)
}

// Invoking devolve o Access do que o valor apontado devolve quando é chamado: o valor é uma
// função, de um tipo função escrito no código (load(), loaders["db"](), makeLoader(r)()).
func (a Access) Invoking() Access {
	return a.onward().invoking()
}

func (a Access) invoking() Access {
	if len(a.Path) == 0 && a.Root.Shape == ShapeFunction {
		return Access{Root: a.Root.Returned()}
	}
	return a.stepping(callSuffix)
}

// onward devolve o Access de onde partem os passos seguintes: depois de uma conversão
// (byPrice(c.items).Swap), o valor é do tipo convertido, lido como o resultado de T(x).
func (a Access) onward() Access {
	if a.IsConverted() {
		return a.asCall()
	}
	return a
}

// stepping devolve um novo Access um passo mais fundo, sem alterar o original.
func (a Access) stepping(step string) Access {
	return Access{Root: a.Root, Path: a.Path.Through(step)}
}

// IsSubject informa se o Access pode ser o alvo de uma manipulação de coleção: um campo,
// uma variável de pacote ou o resultado de uma chamada, que pode entregar um dos dois.
func (a Access) IsSubject() bool {
	if len(a.Path) == 0 {
		return a.Root.Shape == ShapeVariable || a.Root.Shape == ShapeResult
	}
	return a.Path.endsAtField() || a.Path.endsAtCall()
}

// function devolve a função de pacote cujo resultado é o próprio Access, sem nenhum passo além.
func (a Access) function() (Reference, bool) {
	return a.Root, len(a.Path) == 0 && a.Root.Shape == ShapeResult
}

// Steps percorre os passos do caminho, do primeiro ao último.
func (a Access) Steps() iter.Seq[string] {
	return a.Path.all()
}

// Calling devolve o Access do resultado de um método chamado no valor apontado por este.
func (a Access) Calling(method string) Access {
	return a.onward().stepping(method + callSuffix)
}

// beforeCall separa o Access de uma chamada de método em quem a recebe e o nome do método.
func (a Access) beforeCall() (Path, string, bool) {
	return a.Path.beforeCall()
}

// ReachesField informa se o Access termina em um campo, e não na variável raiz,
// em um elemento ou no resultado de um método.
func (a Access) ReachesField() bool {
	return a.Path.endsAtField()
}

// Matches informa se dois Access apontam para o mesmo campo.
func (a Access) Matches(other Access) bool {
	return a.Root == other.Root && a.Via == other.Via && a.Path.Equals(other.Path)
}

// Passos de um Path que não são nomes de campo. Nenhum deles é um identificador válido.
const (
	elementStep = "[]"  // O elemento de uma coleção
	leadingStep = "[<]" // O que a primeira variável de um range recebe
	callSuffix  = "()"  // O resultado de um método (ex: "Cart()")
)

// Path é a sequência de passos percorrida a partir da variável raiz de um Access:
// nomes de campo, elementos de coleção e resultados de método.
type Path []string

// beforeCall separa o caminho do seu último passo quando ele é o resultado de um método:
// [cart, Sort()] => [cart], "Sort".
func (p Path) beforeCall() (Path, string, bool) {
	if len(p) == 0 {
		return nil, "", false
	}
	method, isCall := strings.CutSuffix(p[len(p)-1], callSuffix)
	return p[:len(p)-1], method, isCall
}

// endsAtField informa se o último passo do caminho é um campo.
func (p Path) endsAtField() bool {
	if len(p) == 0 {
		return false
	}
	last := p[len(p)-1]
	return last != elementStep && last != leadingStep && !strings.HasSuffix(last, callSuffix)
}

// endsAtCall informa se o último passo do caminho é o resultado de um método.
func (p Path) endsAtCall() bool {
	_, _, isCall := p.beforeCall()
	return isCall
}

// all percorre os passos na ordem em que são dados.
func (p Path) all() iter.Seq[string] {
	return slices.Values(p)
}

// Through devolve um novo Path um campo mais fundo, sem alterar o original.
func (p Path) Through(field string) Path {
	deeper := make(Path, 0, len(p)+1)
	deeper = append(deeper, p...)
	return append(deeper, field)
}

// Equals informa se os dois caminhos passam pelos mesmos campos, na mesma ordem.
func (p Path) Equals(other Path) bool {
	return slices.Equal(p, other)
}

// Handling é uma operação típica de coleção (mutação, iteração ou agregação)
// aplicada a um campo dentro de um Behavior.
type Handling struct {
	Kind    HandlingKind
	Subject Access
	At      Location
}

// ranking ordena naturezas de manipulação da mais forte para a mais fraca.
type ranking []HandlingKind

// strength é a ordem de força das manipulações: alterar pesa mais do que percorrer,
// que pesa mais do que derivar um valor.
var strength = ranking{HandlingMutation, HandlingIteration, HandlingAggregation}

// among devolve, em ordem de força e sem repetição, as naturezas que passam no filtro.
func (r ranking) among(applied func(HandlingKind) bool) []HandlingKind {
	return slices.DeleteFunc(slices.Clone(r), func(kind HandlingKind) bool { return !applied(kind) })
}

// outranks informa se a primeira natureza é mais forte do que a segunda.
func (r ranking) outranks(first, second HandlingKind) bool {
	return slices.Index(r, first) < slices.Index(r, second)
}

// ReceiverPosition é a posição do receiver de um método entre os seus parâmetros: um valor
// convertido a quem o método é chamado (byPrice(c.items).Swap(0, 1)) é entregue nessa posição.
const ReceiverPosition = -1

// Intake é uma manipulação que um Behavior aplica ao próprio parâmetro, e não a um campo
// (ex: func sortItems(items []Item) { sort.Slice(items, ...) } muta o parâmetro 0).
type Intake struct {
	Position int // Posição do parâmetro, sem contar o receiver; ReceiverPosition para o receiver
	Kind     HandlingKind
	Via      Reference // Tipo para o qual o parâmetro foi convertido antes (sort.Sort(byPrice(items))); zero quando não há
}

// Intakes são as manipulações que um Behavior aplica aos seus parâmetros.
type Intakes []Intake

// At devolve as naturezas de manipulação aplicadas ao parâmetro da posição dada, sem repetição
// e da mais forte para a mais fraca. Uma manipulação feita depois de uma conversão só conta
// quando a conversão é aceita.
func (i Intakes) At(position int, accepted func(Reference) bool) []HandlingKind {
	return strength.among(func(kind HandlingKind) bool {
		return slices.ContainsFunc(i, func(intake Intake) bool {
			return intake.Position == position && intake.Kind == kind && accepted(intake.Via)
		})
	})
}

// StrongerThan informa se uma natureza de manipulação é mais forte do que outra;
// qualquer natureza é mais forte do que nenhuma.
func (k HandlingKind) StrongerThan(other HandlingKind) bool {
	return other == "" || strength.outranks(k, other)
}

// Forward é um parâmetro que um Behavior repassa como argumento a outra função
// (ex: func relay(items []Item) { order(items) } repassa o parâmetro 0 à posição 0 de order).
type Forward struct {
	Position int       // Posição do parâmetro repassado, sem contar o receiver; ReceiverPosition para o receiver
	Through  Access    // A chamada que o recebe, como o Access do seu resultado
	To       int       // Posição do argumento na chamada; ReceiverPosition quando é o valor a quem o método é chamado
	Via      Reference // Tipo para o qual o parâmetro foi convertido antes de repassado; zero quando não há
}

// Forwards são os parâmetros que um Behavior repassa a outras funções.
type Forwards []Forward

// From percorre os repasses do parâmetro da posição dada.
func (f Forwards) From(position int) iter.Seq[Forward] {
	return slices.Values(slices.DeleteFunc(slices.Clone(f), func(forward Forward) bool {
		return forward.Position != position
	}))
}

// Handover é um campo entregue como argumento a outra função ou método
// (ex: sortItems(c.items) => Subject Cart.items, Through sortItems(), Position 0).
type Handover struct {
	Subject  Access // O campo entregue
	Through  Access // A chamada que o recebe, como o Access do seu resultado
	Position int    // Posição do argumento na chamada; ReceiverPosition quando é o valor a quem o método é chamado
	At       Location
}

// Handovers são os campos que um Behavior entrega a outras funções.
type Handovers []Handover

// All percorre as entregas na ordem em que aparecem no código.
func (h Handovers) All() iter.Seq[Handover] {
	return slices.Values(h)
}

// Handlings são as manipulações de coleção encontradas em um Behavior.
type Handlings []Handling

// All percorre as manipulações na ordem em que aparecem no código.
func (h Handlings) All() iter.Seq[Handling] {
	return slices.Values(h)
}

// Traffic é o que um Behavior faz com coleções: as manipulações que aplica a campos, os campos que
// entrega a outras funções, o que faz com os próprios parâmetros e o que devolve como está.
type Traffic struct {
	Handlings Handlings
	Handovers Handovers
	Intakes   Intakes  // Manipulações aplicadas aos próprios parâmetros
	Forwards  Forwards // Parâmetros repassados como argumento a outras funções
	Yields    Access   // Campo ou variável de pacote devolvido como está; zero quando não há
}

// isIdle informa se o comportamento não manipula nem entrega campo algum.
func (t Traffic) isIdle() bool {
	return len(t.Handlings)+len(t.Handovers) == 0
}

// allHandlings percorre as manipulações na ordem em que aparecem no código.
func (t Traffic) allHandlings() iter.Seq[Handling] {
	return t.Handlings.All()
}

// allHandovers percorre as entregas na ordem em que aparecem no código.
func (t Traffic) allHandovers() iter.Seq[Handover] {
	return t.Handovers.All()
}

// handles devolve as manipulações que o comportamento aplica ao parâmetro da posição dada, sem
// as feitas depois de uma conversão que não é aceita.
func (t Traffic) handles(position int, accepted func(Reference) bool) []HandlingKind {
	return t.Intakes.At(position, accepted)
}

// passesOn percorre os repasses que o comportamento faz do parâmetro da posição dada.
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
