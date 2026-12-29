// Package size julga o axioma calisthenics/small-entities: tipos curtos e pacotes com poucos arquivos.
package size

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifica o axioma julgado por este pacote.
const Axiom = "calisthenics/small-entities"

// The default limits, taken from the 90th percentile of the Go tree: a type, with its methods,
// holds at most 100 lines of code (ncloc, as SonarQube counts them, without comments or blank
// lines), and a package at most 10 files.
const (
	DefaultLines = 100
	DefaultFiles = 10
)

// Limit governa o tamanho de um tipo, somado aos seus métodos, e o de um pacote.
type Limit struct {
	maxLines int
	maxFiles int
}

// Allow define os limites de linhas por tipo e de arquivos por pacote.
func Allow(maxLines, maxFiles int) Limit {
	if maxLines <= 0 {
		maxLines = DefaultLines
	}
	if maxFiles <= 0 {
		maxFiles = DefaultFiles
	}
	return Limit{maxLines: maxLines, maxFiles: maxFiles}
}

// Breach é um tipo ou um pacote maior do que o limite.
type Breach struct {
	Subject string // O que passou do limite (ex: type 'Cart', package 'cart')
	Unit    string // lines ou files
	Actual  int
	Max     int
	At      artifact.Location
}

// Guidance retorna a orientação concisa de correção.
func (b Breach) Guidance() string {
	return fmt.Sprintf("%s has %d %s (max %d); split it along its responsibilities", b.Subject, b.Actual, b.Unit, b.Max)
}

// Detect audita os tipos declarados em um Artifact, cada um com os métodos que o Project
// conhece dele, e o pacote do Artifact. O pacote é julgado uma vez só, no seu primeiro arquivo.
func Detect(limit Limit, project *artifact.Project, target *artifact.Artifact) []Breach {
	if target == nil {
		return nil
	}
	if project == nil {
		project = artifact.Assemble([]*artifact.Artifact{target})
	}
	found := limit.crowded(project, target)
	for spec := range target.AllTypes() {
		found = append(found, limit.long(project.LinesOf(target, spec), spec)...)
	}
	return found
}

// long devolve a quebra de um tipo com mais linhas do que o limite.
func (l Limit) long(lines int, spec artifact.TypeSpec) []Breach {
	if lines <= l.maxLines {
		return nil
	}
	subject := fmt.Sprintf("type '%s' with its methods", spec.Name)
	return []Breach{{Subject: subject, Unit: "lines", Actual: lines, Max: l.maxLines, At: spec.At}}
}

// crowded devolve a quebra de um pacote com mais arquivos do que o limite, reportada no
// primeiro arquivo do pacote.
func (l Limit) crowded(project *artifact.Project, target *artifact.Artifact) []Breach {
	files := project.FileCount(target)
	if files <= l.maxFiles || !project.Leads(target) {
		return nil
	}
	subject := fmt.Sprintf("package '%s'", target.PackageName)
	at := artifact.Location{Path: target.Path, Line: 1, Column: 1}
	return []Breach{{Subject: subject, Unit: "files", Actual: files, Max: l.maxFiles, At: at}}
}
