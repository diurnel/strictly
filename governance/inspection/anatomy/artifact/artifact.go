// Package artifact é o modelo de inspeção: a forma normalizada de um arquivo de código,
// livre da sintaxe da sua linguagem, que os axiomas julgam.
package artifact

import (
	"iter"
	"slices"
)

// FieldSpec descreve um campo declarado em um tipo.
type FieldSpec struct {
	Name      string
	Type      Reference // Forma estrutural do tipo declarado do campo
	Primitive string    // Nome do primitivo declarado, também atrás de ponteiro (*int => int); vazio quando não é um
	Kind      FieldKind // Como o campo é declarado: com nome exportado, com nome não exportado ou embutido
	At        Location
}

// FieldKind diz como um campo é declarado. Um campo embutido não tem nome próprio: é conhecido
// pelo nome do seu tipo, e o que ele expõe é decidido pelo tipo embutido.
type FieldKind string

// Formas de declarar um campo.
const (
	FieldExported   FieldKind = "EXPORTED"   // Com nome próprio, visível fora do pacote
	FieldUnexported FieldKind = "UNEXPORTED" // Com nome próprio, visível só dentro do pacote
	FieldEmbedded   FieldKind = "EMBEDDED"   // Sem nome próprio (campo embutido)
)

// IsExported informa se o campo tem nome próprio visível fora do pacote.
func (k FieldKind) IsExported() bool {
	return k == FieldExported
}

// IsEmbedded informa se o campo é embutido, sem nome próprio.
func (k FieldKind) IsEmbedded() bool {
	return k == FieldEmbedded
}

// Fields são as posses diretas de um tipo, na ordem em que foram declaradas.
type Fields []FieldSpec

// All percorre os campos na ordem de declaração.
func (f Fields) All() iter.Seq[FieldSpec] {
	return slices.Values(f)
}

// Named devolve o campo declarado com o nome dado.
func (f Fields) Named(name string) (FieldSpec, bool) {
	at := slices.IndexFunc(f, func(field FieldSpec) bool { return field.Name == name })
	if at < 0 {
		return FieldSpec{}, false
	}
	return f[at], true
}

// anyEmbedded informa se algum campo embutido satisfaz a condição.
func (f Fields) anyEmbedded(matches func(FieldSpec) bool) bool {
	return slices.ContainsFunc(f, func(field FieldSpec) bool { return field.Kind.IsEmbedded() && matches(field) })
}

// Names devolve um índice rápido com o nome de cada campo.
func (f Fields) Names() map[string]bool {
	names := make(map[string]bool, len(f))
	for _, field := range f {
		names[field.Name] = true
	}
	return names
}

// TypeSpec descreve um tipo declarado: o nome, a visibilidade, onde está e o que ele é.
type TypeSpec struct {
	Name       string
	IsExported bool       // Visível fora do pacote
	Definition Definition // O que o tipo é: a forma subjacente, os parâmetros de tipo e as posses
	LineCount  int        // Lines of code of the declaration (ncloc): comments and blank lines are left out
	At         Location
}

// Definition é o que um tipo declarado é: uma estrutura/classe com suas posses diretas (campos),
// uma interface com os seus métodos, ou um tipo definido/alias sobre outro tipo.
type Definition struct {
	Underlying Reference  // Forma do tipo subjacente (STRUCT, COLLECTION, NAMED ou OPAQUE)
	IsAlias    bool       // true para alias transparente (ex: type Items = []Item)
	Parameters Parameters // Parâmetros de tipo de um tipo genérico (type Stack[T any])
	Fields     Fields
	Methods    Methods // Métodos declarados por uma interface
}

// fieldCount devolve quantos campos a definição declara, embutidos incluídos.
func (d Definition) fieldCount() int {
	return len(d.Fields)
}

// embedsAny informa se algum campo embutido satisfaz a condição.
func (d Definition) embedsAny(matches func(FieldSpec) bool) bool {
	return d.Fields.anyEmbedded(matches)
}

// field devolve a posse direta com o nome dado.
func (d Definition) field(name string) (FieldSpec, bool) {
	return d.Fields.Named(name)
}

// fieldNames devolve um índice rápido das posses diretas.
func (d Definition) fieldNames() map[string]bool {
	return d.Fields.Names()
}

// allFields percorre as posses diretas na ordem de declaração.
func (d Definition) allFields() iter.Seq[FieldSpec] {
	return d.Fields.All()
}

// allMethods percorre os métodos declarados por uma interface.
func (d Definition) allMethods() iter.Seq[MethodSpec] {
	return d.Methods.All()
}

// adopting devolve a definição com os campos de outra (ex: type Special Cart).
func (d Definition) adopting(inner Definition) Definition {
	d.Fields = inner.Fields
	return d
}

// asReceiver devolve o tipo como o receiver dos métodos que ele declara, com os seus parâmetros de tipo.
func (t TypeSpec) asReceiver() Receiver {
	return Receiver{Type: t.Name, Parameters: t.Definition.Parameters}
}

// FieldCount devolve quantos campos o tipo declara, embutidos incluídos.
func (t TypeSpec) FieldCount() int {
	return t.Definition.fieldCount()
}

// EmbedsAny informa se algum campo embutido do tipo satisfaz a condição.
func (t TypeSpec) EmbedsAny(matches func(FieldSpec) bool) bool {
	return t.Definition.embedsAny(matches)
}

// AllFields percorre as posses diretas do tipo.
func (t TypeSpec) AllFields() iter.Seq[FieldSpec] {
	return t.Definition.allFields()
}

// Field devolve a posse direta com o nome dado.
func (t TypeSpec) Field(name string) (FieldSpec, bool) {
	return t.Definition.field(name)
}

// FieldNames devolve um índice rápido das posses diretas do tipo.
func (t TypeSpec) FieldNames() map[string]bool {
	return t.Definition.fieldNames()
}

// MethodSpec descreve um método declarado por uma interface: não tem corpo, só o que devolve.
type MethodSpec struct {
	Name   string
	Result Reference // Forma do primeiro valor devolvido
}

// Methods são os métodos declarados por uma interface.
type Methods []MethodSpec

// All percorre os métodos na ordem de declaração.
func (m Methods) All() iter.Seq[MethodSpec] {
	return slices.Values(m)
}

// AllMethods percorre os métodos que o tipo declara como interface.
func (t TypeSpec) AllMethods() iter.Seq[MethodSpec] {
	return t.Definition.allMethods()
}

// VariableSpec descreve uma variável de pacote.
type VariableSpec struct {
	Name string
	Type Reference // Forma do tipo, escrito ou inferido do valor inicial
	At   Location
}

// Variables são as variáveis de pacote declaradas em um Artifact.
type Variables []VariableSpec

// All percorre as variáveis na ordem de declaração.
func (v Variables) All() iter.Seq[VariableSpec] {
	return slices.Values(v)
}

// Types são os tipos declarados em um Artifact.
type Types []TypeSpec

// All percorre os tipos na ordem de declaração.
func (t Types) All() iter.Seq[TypeSpec] {
	return slices.Values(t)
}

// Named devolve o tipo declarado com o nome dado.
func (t Types) Named(name string) (TypeSpec, bool) {
	at := slices.IndexFunc(t, func(spec TypeSpec) bool { return spec.Name == name })
	if at < 0 {
		return TypeSpec{}, false
	}
	return t[at], true
}

// Import registra um pacote importado e o nome local opcional dado a ele.
type Import struct {
	Alias string
	Path  string
}

// Imports são os pacotes importados por um Artifact.
type Imports []Import

// All percorre os pacotes importados na ordem de declaração.
func (i Imports) All() iter.Seq[Import] {
	return slices.Values(i)
}

// pathBehind devolve o caminho do pacote citado no arquivo pelo nome local dado.
func (i Imports) pathBehind(qualifier string, declared packageNames) (string, bool) {
	at := slices.IndexFunc(i, func(imported Import) bool {
		return imported.localName(declared[imported.Path]) == qualifier
	})
	if at < 0 {
		return "", false
	}
	return i[at].Path, true
}

// Artifact é o Aggregate Root que representa uma unidade de código normalizada.
type Artifact struct {
	Path        string
	Package     string   // Identidade do pacote dentro do Project (ex: caminho de importação)
	PackageName string   // Nome declarado do pacote
	Role        Role     // O que o arquivo é para o projeto
	Contents    Contents // O que o arquivo importa e declara
}

// Role diz o que um arquivo é para o projeto: escrito por um programa ou por alguém do projeto,
// teste ou código que o projeto entrega.
type Role struct {
	Generated bool // Escrito por um programa, não por alguém do projeto
	Test      bool // Arquivo de teste
}

// counted informa se o arquivo conta para o tamanho do seu pacote e dos seus tipos: escrito por
// alguém do projeto e não um teste.
func (r Role) counted() bool {
	return !r.Generated && !r.Test
}

// Contents é o que um arquivo importa e declara: pacotes importados, tipos, variáveis de pacote e
// comportamentos.
type Contents struct {
	Imports   Imports
	Types     Types
	Variables Variables
	Behaviors Behaviors
}

// allImports percorre os pacotes importados na ordem de declaração.
func (c Contents) allImports() iter.Seq[Import] {
	return c.Imports.All()
}

// allTypes percorre os tipos declarados na ordem de declaração.
func (c Contents) allTypes() iter.Seq[TypeSpec] {
	return c.Types.All()
}

// allVariables percorre as variáveis de pacote na ordem de declaração.
func (c Contents) allVariables() iter.Seq[VariableSpec] {
	return c.Variables.All()
}

// allBehaviors percorre os comportamentos na ordem de declaração.
func (c Contents) allBehaviors() iter.Seq[Behavior] {
	return c.Behaviors.All()
}

// fieldsOwnedBy devolve um índice rápido das posses diretas de um tipo declarado no arquivo.
func (c Contents) fieldsOwnedBy(typeName string) map[string]bool {
	owner, _ := c.Types.Named(typeName)
	return owner.FieldNames()
}

// fluentMethods devolve um índice rápido dos métodos de Fluent Interface declarados no arquivo.
func (c Contents) fluentMethods() map[string]bool {
	return c.Behaviors.FluentMethods()
}

// importedAs devolve o caminho do pacote que o arquivo cita pelo nome local dado.
func (c Contents) importedAs(qualifier string, declared packageNames) (string, bool) {
	return c.Imports.pathBehind(qualifier, declared)
}

// IsGenerated informa se o arquivo foi escrito por um programa, e não por alguém do projeto.
func (a *Artifact) IsGenerated() bool {
	return a.Role.Generated
}

// counted informa se o arquivo conta para o tamanho do seu pacote e dos seus tipos.
func (a *Artifact) counted() bool {
	return a.Role.counted()
}

// AllVariables percorre as variáveis de pacote declaradas no Artifact.
func (a *Artifact) AllVariables() iter.Seq[VariableSpec] {
	return a.Contents.allVariables()
}

// AllImports percorre os pacotes importados pelo Artifact.
func (a *Artifact) AllImports() iter.Seq[Import] {
	return a.Contents.allImports()
}

// AllTypes percorre os tipos declarados no Artifact.
func (a *Artifact) AllTypes() iter.Seq[TypeSpec] {
	return a.Contents.allTypes()
}

// AllBehaviors percorre os comportamentos declarados no Artifact.
func (a *Artifact) AllBehaviors() iter.Seq[Behavior] {
	return a.Contents.allBehaviors()
}

// FieldsOwnedBy retorna um índice rápido das posses diretas de um tipo.
func (a *Artifact) FieldsOwnedBy(typeName string) map[string]bool {
	return a.Contents.fieldsOwnedBy(typeName)
}

// FluentMethods devolve um índice rápido dos métodos de Fluent Interface declarados no Artifact.
func (a *Artifact) FluentMethods() map[string]bool {
	return a.Contents.fluentMethods()
}

// Origin devolve a identidade de um tipo de outro pacote citado pela Reference: o caminho de
// importação do pacote e o nome do tipo. Falso quando a Reference não nomeia um tipo qualificado
// ou o pacote não é importado pelo Artifact.
func (a *Artifact) Origin(ref Reference) (Identity, bool) {
	if !ref.IsNamed() || ref.Qualifier == "" {
		return Identity{}, false
	}
	importPath, found := a.importedAs(ref.Qualifier, nil)
	return Identity{Package: importPath, Name: ref.Name}, found
}

// importedAs devolve o caminho do pacote que o Artifact cita pelo nome local dado.
func (a *Artifact) importedAs(qualifier string, declared packageNames) (string, bool) {
	return a.Contents.importedAs(qualifier, declared)
}
