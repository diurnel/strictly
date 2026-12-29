// Package size judges the axiom calisthenics/small-entities: short types and packages with few files.
package size

import (
	"fmt"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// Axiom identifies the axiom this package judges.
const Axiom = "calisthenics/small-entities"

// The default limits, taken from the 90th percentile of the Go tree: a type, with its methods,
// holds at most 100 lines of code (ncloc, as SonarQube counts them, without comments or blank
// lines), and a package at most 10 files.
const (
	DefaultLines = 100
	DefaultFiles = 10
)

// Limit governs the size of a type, together with its methods, and that of a package.
type Limit struct {
	maxLines int
	maxFiles int
}

// Allow sets the limits of lines per type and of files per package.
func Allow(maxLines, maxFiles int) Limit {
	if maxLines <= 0 {
		maxLines = DefaultLines
	}
	if maxFiles <= 0 {
		maxFiles = DefaultFiles
	}
	return Limit{maxLines: maxLines, maxFiles: maxFiles}
}

// Breach is a type or a package larger than the limit.
type Breach struct {
	Subject string // What went past the limit (e.g. type 'Cart', package 'cart')
	Unit    string // lines or files
	Actual  int
	Max     int
	At      artifact.Location
}

// Guidance returns the concise guidance to fix the Breach.
func (b Breach) Guidance() string {
	return fmt.Sprintf("%s has %d %s (max %d); split it along its responsibilities", b.Subject, b.Actual, b.Unit, b.Max)
}

// Detect audits the types declared in an Artifact, each with the methods the Project
// knows of it, and the package of the Artifact. The package is judged only once, in its first file.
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

// long returns the breach of a type with more lines than the limit.
func (l Limit) long(lines int, spec artifact.TypeSpec) []Breach {
	if lines <= l.maxLines {
		return nil
	}
	subject := fmt.Sprintf("type '%s' with its methods", spec.Name)
	return []Breach{{Subject: subject, Unit: "lines", Actual: lines, Max: l.maxLines, At: spec.At}}
}

// crowded returns the breach of a package with more files than the limit, reported in the
// first file of the package.
func (l Limit) crowded(project *artifact.Project, target *artifact.Artifact) []Breach {
	files := project.FileCount(target)
	if files <= l.maxFiles || !project.Leads(target) {
		return nil
	}
	subject := fmt.Sprintf("package '%s'", target.PackageName)
	at := artifact.Location{Path: target.Path, Line: 1, Column: 1}
	return []Breach{{Subject: subject, Unit: "files", Actual: files, Max: l.maxFiles, At: at}}
}
