package artifact

import "slices"

// census guarda, por pacote, os arquivos escritos por alguém do projeto que não são testes: o
// que conta para o tamanho de um pacote e dos seus tipos.
type census map[string][]*Artifact

func (c census) record(source *Artifact) {
	if !source.counted() {
		return
	}
	c[source.Package] = append(c[source.Package], source)
}

// paths devolve os caminhos dos arquivos de um pacote, em ordem.
func (c census) paths(importPath string) []string {
	paths := make([]string, 0, len(c[importPath]))
	for _, source := range c[importPath] {
		paths = append(paths, source.Path)
	}
	slices.Sort(paths)
	return paths
}

// methodLines soma as linhas dos métodos que um tipo do pacote declara, em qualquer arquivo.
func (c census) methodLines(importPath, owner string) int {
	lines := 0
	for _, source := range c[importPath] {
		lines += source.methodLines(owner)
	}
	return lines
}

// methodLines soma as linhas dos métodos de um tipo declarados neste Artifact.
func (a *Artifact) methodLines(owner string) int {
	lines := 0
	for behavior := range a.AllBehaviors() {
		lines += behavior.linesOwnedBy(owner)
	}
	return lines
}

// linesOwnedBy devolve as linhas do comportamento quando ele é método do tipo dado.
func (b Behavior) linesOwnedBy(owner string) int {
	if b.OwnerType() != owner {
		return 0
	}
	return b.Body.Lines
}

// LinesOf devolve o tamanho de um tipo declarado no Artifact: as linhas da sua declaração mais
// as dos seus métodos, onde quer que estejam no pacote.
func (p *Project) LinesOf(within *Artifact, spec TypeSpec) int {
	return p.atlas.linesOf(within, spec)
}

// FileCount devolve quantos arquivos o pacote do Artifact tem, sem testes nem arquivos gerados.
func (p *Project) FileCount(within *Artifact) int {
	return p.atlas.fileCount(within)
}

// Leads informa se o Artifact é o primeiro arquivo do seu pacote, onde o pacote é julgado.
func (p *Project) Leads(within *Artifact) bool {
	return p.atlas.leads(within)
}
