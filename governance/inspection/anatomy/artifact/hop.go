package artifact

import (
	"slices"
	"strings"
)

// Hop é um salto de uma Chain já resolvido no Project: uma chamada ou a leitura de um campo,
// junto do que se sabe do tipo a quem o salto é feito.
type Hop struct {
	Name    string
	Called  bool
	object  bool // O tipo é declarado no Project e tem comportamento
	outside bool // O tipo é de um pacote que o Project não contém
	stays   bool // A chamada devolve o próprio tipo a quem foi feita
}

// keepsReceiver informa se, depois do salto, a cadeia continua falando com o mesmo objeto: o
// método devolve o tipo do seu receptor. Quando o tipo não se resolve no Project, resta o nome
// do método, comparado com os métodos fluentes que o Artifact enxerga.
func (h Hop) keepsReceiver(fluentNames map[string]bool) bool {
	if h.object || h.stays {
		return h.stays
	}
	return fluentNames[h.Name]
}

// talksToStranger informa se o salto atravessa um objeto: toda chamada atravessa, e a leitura de
// um campo só atravessa quando o tipo lido é do Project e não é uma estrutura de dados.
func (h Hop) talksToStranger() bool {
	return h.Called || h.object
}

// strangerCount vale um quando o salto atravessa um objeto.
func (h Hop) strangerCount() int {
	if h.talksToStranger() {
		return 1
	}
	return 0
}

// strangersFrom conta os objetos do Project atravessados a partir deste salto, ele e os que o
// seguem. Um salto feito a um tipo de fora encerra a contagem: dali em diante a cadeia segue o
// desenho de uma biblioteca que o projeto não governa.
func (h Hop) strangersFrom(following Hops) int {
	if h.outside {
		return 0
	}
	return h.strangerCount() + following.Strangers()
}

// Hops são os saltos de uma Chain, do primeiro ao último.
type Hops []Hop

// Strangers conta os saltos que atravessam um objeto do Project. A contagem termina no primeiro
// salto feito a um tipo de fora: dali em diante a cadeia segue o desenho de uma biblioteca que o
// projeto não governa.
func (h Hops) Strangers() int {
	if len(h) == 0 {
		return 0
	}
	return h[0].strangersFrom(h[1:])
}

// StayOnReceiver informa se todo salto antes do último mantém a cadeia no mesmo objeto. O
// último pode ser um método terminal (ex: Build(), Execute()). Uma cadeia de um salto só não
// tem salto intermediário.
func (h Hops) StayOnReceiver(fluentNames map[string]bool) bool {
	if len(h) < 2 {
		return false
	}
	return !slices.ContainsFunc(h[:len(h)-1], func(hop Hop) bool { return !hop.keepsReceiver(fluentNames) })
}

// with devolve os saltos com mais um, quando há um salto a acrescentar.
func (h Hops) with(hop Hop, taken bool) Hops {
	if !taken {
		return h
	}
	return append(h, hop)
}

// last devolve os últimos saltos: os da própria cadeia, sem os que levam até quem a inicia
// (ex: depois de w := c.wallet, a cadeia w.pocket.coins começa em w).
func (h Hops) last(count int) Hops {
	if count >= len(h) {
		return h
	}
	return h[len(h)-count:]
}

// bearing é onde uma cadeia está depois de alguns saltos: a natureza do valor alcançado e o
// pacote do seu tipo, que pode ser conhecido mesmo quando o tipo é de fora do Project.
type bearing struct {
	nature Nature
	home   string
}

// element devolve a Reference do que o valor alcançado guarda.
func (b bearing) element() Reference {
	return b.nature.element()
}

// leading devolve a Reference do que o valor alcançado entrega à primeira variável de um range.
func (b bearing) leading() Reference {
	return b.nature.leading()
}

// hop descreve o salto dado a partir deste ponto; um passo de elemento não é um salto.
func (b bearing) hop(step string, asked Hop) (Hop, bool) {
	if step == elementStep || step == leadingStep {
		return Hop{}, false
	}
	asked.Name, asked.Called = strings.CutSuffix(step, callSuffix)
	return asked, true
}

// typeOfPossession devolve onde se resolve e qual é o tipo de uma posse alcançada deste ponto.
func (b bearing) typeOfPossession(reached Possession) (*Artifact, Reference) {
	return b.nature.typeOfPossession(reached)
}

// sameTypeAs informa se os dois pontos da cadeia estão no mesmo tipo declarado no Project.
func (b bearing) sameTypeAs(other bearing) bool {
	return b.nature.sameAs(other.nature)
}

// Hops resolve os saltos de uma Chain: a quem cada um é feito, seguindo o tipo de quem inicia a
// cadeia e o que cada campo e cada método devolve. Um salto que não se resolve segue sem tipo.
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

// isOutside informa se o pacote é conhecido e não faz parte do Project: uma biblioteca externa.
func (c course) isOutside(importPath string) bool {
	return importPath != "" && !c.atlas.includes(importPath)
}

// bearingOf situa uma Reference escrita em um Artifact.
func (c course) bearingOf(within *Artifact, ref Reference) bearing {
	nature := c.reading.nature(within, ref)
	if nature.IsDeclared() {
		return bearing{nature: nature, home: nature.home()}
	}
	return bearing{nature: nature, home: c.homeOf(within, ref, 0)}
}

// homeOf devolve o pacote do tipo por trás de uma Reference que o Project não declara: o pacote
// que qualifica o tipo, a função ou a variável. Uma função ou variável do Project é seguida até
// o tipo que ela declara.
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

// declaredBehind devolve o tipo declarado por uma função ou variável do Project, com o Artifact
// onde foi escrito.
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

// beyond devolve onde a cadeia está depois de um passo; sem tipo, quando o passo não se resolve.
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

// held situa o que uma coleção ou um iterador guarda.
func (c course) held(holder Nature, element Reference) bearing {
	if !holder.holdsElements() {
		return bearing{}
	}
	return c.bearingOf(holder.written, element)
}

// returned situa o que um método devolve.
func (c course) returned(holder Nature, method string) bearing {
	called, found := c.lineage.methodOf(holder, method)
	if !found {
		return bearing{}
	}
	known, _ := c.atlas.deedOf(called)
	return c.bearingOf(holder.typeOfResult(known))
}
