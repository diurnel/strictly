package artifact

import (
	"iter"
	"slices"
)

// Behavior representa um comportamento executável (método ou função).
type Behavior struct {
	Name      string
	At        Location
	Signature Signature // A quem pertence, o que recebe e o que devolve
	Body      Body      // A forma do corpo
	Traffic   Traffic   // O que faz com coleções
}

// Signature é o que um comportamento declara a quem o chama: o dono que o recebe, se é visível
// fora do pacote, os parâmetros de tipo, os parâmetros e o que devolve.
type Signature struct {
	Receiver   Receiver   // Zero quando é uma função isolada
	IsExported bool       // Visível fora do pacote
	Parameters Parameters // Parâmetros de tipo de uma função genérica (func First[T any]); vazio nas demais
	Inputs     Inputs     // Parâmetros declarados, na ordem
	Result     Reference  // Forma do primeiro valor devolvido; zero quando não devolve nada
}

// isFluent informa se o comportamento devolve o próprio tipo do seu dono (Fluent Interface).
func (s Signature) isFluent() bool {
	return s.Receiver.returnedAs(s.Result)
}

// returnsTraceable informa se o primeiro valor devolvido leva a algum tipo declarado.
func (s Signature) returnsTraceable() bool {
	return s.Result.IsTraceable()
}

// resultIn devolve o tipo devolvido, com os parâmetros de tipo do dono trocados pelos tipos
// passados à instância, e o Artifact onde ele se resolve.
func (s Signature) resultIn(passed instance, written *Artifact) (Reference, *Artifact) {
	return s.Receiver.resolve(passed, s.Result, written)
}

// resultFor devolve o tipo que uma função genérica devolve a uma chamada, com os parâmetros de
// tipo trocados pelos tipos passados ou deduzidos dos valores dados na chamada, e o Artifact onde
// ele se resolve: o da chamada, quando o tipo é um dos passados; o da função, nos demais casos.
func (s Signature) resultFor(passed Arguments, caller, written *Artifact) (Reference, *Artifact) {
	called := instance{arguments: passed.boundTo(s.Parameters, s.Inputs), written: caller}
	return called.resolve(s.Parameters, s.Result, written)
}

// allInputs percorre os parâmetros na ordem de declaração.
func (s Signature) allInputs() iter.Seq[Input] {
	return s.Inputs.All()
}

// owner devolve o nome do tipo dono; vazio quando é uma função isolada.
func (s Signature) owner() string {
	return s.Receiver.Type
}

// reachesOwnedField informa se a cadeia parte do receiver e fala diretamente com uma posse do dono.
func (s Signature) reachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return s.Receiver.reachesOwnedField(chain, ownedFields)
}

// exposedInputs percorre os parâmetros que o comportamento mostra fora do pacote: todos, quando
// ele é exportado; nenhum, quando não é.
func (s Signature) exposedInputs() iter.Seq[Input] {
	if !s.IsExported {
		return slices.Values(Inputs(nil))
	}
	return s.Inputs.All()
}

// Receiver é o valor a quem um método é chamado, como o método o declara.
type Receiver struct {
	Type       string     // Nome do tipo dono; vazio quando é uma função isolada
	Alias      string     // Nome dado ao receiver (ex: "c", "this", "self")
	Parameters Parameters // Parâmetros de tipo como o receiver os nomeia (func (s *Stack[E]))
}

// returnedAs informa se o valor devolvido é o próprio tipo do dono (normalizado sem ponteiro).
func (r Receiver) returnedAs(result Reference) bool {
	return r.Type != "" && result.IsNamed() && result.Qualifier == "" && result.Name == r.Type
}

// resolve troca, no tipo dado, um parâmetro de tipo do dono pelo tipo passado à instância.
func (r Receiver) resolve(passed instance, ref Reference, written *Artifact) (Reference, *Artifact) {
	return passed.resolve(r.Parameters, ref, written)
}

// reachesOwnedField informa se a cadeia parte do próprio receiver e fala com uma posse sua.
func (r Receiver) reachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return chain.reachesOwnedField(r.Alias, ownedFields)
}

// Body é a forma do corpo de um comportamento: o tamanho, os blocos de controle, as cadeias de
// colaboração e, quando é só isso, o campo do dono que ele devolve ou grava.
type Body struct {
	Lines    int      // Lines of code (ncloc), from the signature to the end of the body: comments and blank lines are left out
	Blocks   Blocks   // Blocos de controle do primeiro nível
	Chains   Chains   // Cadeias de colaboração
	Accessor Accessor // Preenchido quando o corpo só devolve ou só grava um campo do dono
}

// isIdle informa se o corpo não tem bloco de controle nem cadeia.
func (b Body) isIdle() bool {
	return len(b.Blocks)+len(b.Chains) == 0
}

// allBlocks percorre os blocos de controle do primeiro nível.
func (b Body) allBlocks() iter.Seq[Block] {
	return b.Blocks.All()
}

// eachChain visita cada cadeia de colaboração do corpo.
func (b Body) eachChain(visit func(Chain)) {
	b.Chains.Each(visit)
}

// accessing devolve o método de acesso quando o corpo inteiro devolve ou grava uma das posses dadas.
func (b Body) accessing(ownedFields map[string]bool) (Accessor, bool) {
	return b.Accessor, b.Accessor.touches(ownedFields)
}

// Input é um parâmetro declarado por um Behavior.
type Input struct {
	Name      string
	Type      Reference // Forma do tipo declarado do parâmetro
	Primitive string    // Nome do primitivo declarado, também atrás de ponteiro; vazio quando não é um
	At        Location
}

// Inputs são os parâmetros de um Behavior, na ordem em que foram declarados.
type Inputs []Input

// All percorre os parâmetros na ordem de declaração.
func (i Inputs) All() iter.Seq[Input] {
	return slices.Values(i)
}

// typeAt devolve o tipo declarado do parâmetro da posição dada; zero quando não há parâmetro ali.
func (i Inputs) typeAt(position int) Reference {
	if position >= len(i) {
		return Reference{}
	}
	return i[position].Type
}

// AccessorKind diz o que um método de acesso faz com o campo.
type AccessorKind string

// Formas de método de acesso.
const (
	AccessorGetter AccessorKind = "GETTER" // O corpo é só `return dono.campo`
	AccessorSetter AccessorKind = "SETTER" // O corpo é só `dono.campo = parâmetro`
)

// Accessor descreve um método cujo corpo inteiro é devolver ou gravar um campo do seu dono.
type Accessor struct {
	Kind  AccessorKind
	Field string
}

// touches informa se o método de acesso devolve ou grava uma das posses dadas.
func (a Accessor) touches(ownedFields map[string]bool) bool {
	return a.Kind != "" && ownedFields[a.Field]
}

// AllInputs percorre os parâmetros declarados por este comportamento.
func (b Behavior) AllInputs() iter.Seq[Input] {
	return b.Signature.allInputs()
}

// ExposedInputs percorre os parâmetros que o comportamento mostra fora do pacote.
func (b Behavior) ExposedInputs() iter.Seq[Input] {
	return b.Signature.exposedInputs()
}

// OwnerType devolve o nome do tipo dono do método; vazio quando é uma função isolada.
func (b Behavior) OwnerType() string {
	return b.Signature.owner()
}

// ReachesOwnedField informa se a cadeia parte do receiver deste método e fala diretamente com
// uma posse do seu dono (ex: c.wallet.Deduct()).
func (b Behavior) ReachesOwnedField(chain Chain, ownedFields map[string]bool) bool {
	return b.Signature.reachesOwnedField(chain, ownedFields)
}

// Accesses devolve o método de acesso quando o corpo inteiro devolve ou grava uma posse do dono.
func (b Behavior) Accesses(ownedFields map[string]bool) (Accessor, bool) {
	return b.Body.accessing(ownedFields)
}

// EachChain percorre todas as cadeias de colaboração deste comportamento.
func (b Behavior) EachChain(visit func(Chain)) {
	b.Body.eachChain(visit)
}

// AllBlocks percorre os blocos de controle do primeiro nível deste comportamento.
func (b Behavior) AllBlocks() iter.Seq[Block] {
	return b.Body.allBlocks()
}

// AllHandlings percorre as manipulações de coleção feitas por este comportamento.
func (b Behavior) AllHandlings() iter.Seq[Handling] {
	return b.Traffic.allHandlings()
}

// AllHandovers percorre os campos que este comportamento entrega a outras funções.
func (b Behavior) AllHandovers() iter.Seq[Handover] {
	return b.Traffic.allHandovers()
}

// IsIdle informa se o comportamento não tem bloco de controle, cadeia nem manipulação ou entrega
// de coleção: nada que um axioma possa julgar.
func (b Behavior) IsIdle() bool {
	return b.Body.isIdle() && b.Traffic.isIdle()
}

// isFluent informa se o método devolve o próprio tipo do seu dono (Fluent Interface).
func (b Behavior) isFluent() bool {
	return b.Signature.isFluent()
}

// Behaviors são os comportamentos declarados em um Artifact.
type Behaviors []Behavior

// All percorre os comportamentos na ordem de declaração.
func (b Behaviors) All() iter.Seq[Behavior] {
	return slices.Values(b)
}

// FluentMethods devolve um índice rápido dos métodos que devolvem o próprio dono.
func (b Behaviors) FluentMethods() map[string]bool {
	fluent := make(map[string]bool)
	for _, behavior := range b.returningOwner() {
		fluent[behavior.Name] = true
	}
	return fluent
}

// returningOwner devolve apenas os métodos de Fluent Interface.
func (b Behaviors) returningOwner() Behaviors {
	return slices.DeleteFunc(slices.Clone(b), func(behavior Behavior) bool {
		return !behavior.isFluent()
	})
}
