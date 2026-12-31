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

// Maximums are the largest sizes allowed: lines of code per type, with its methods, and files per
// package. A zero or negative value takes the default.
type Maximums struct {
	Lines int
	Files int
}

// settled returns the Maximums with each zero or negative value replaced by its default.
func (m Maximums) settled() Maximums {
	if m.Lines <= 0 {
		m.Lines = DefaultLines
	}
	if m.Files <= 0 {
		m.Files = DefaultFiles
	}
	return m
}

// exceededByLines reports whether a type with so many lines goes past the maximum.
func (m Maximums) exceededByLines(lines int) bool {
	return lines > m.Lines
}

// exceededByFiles reports whether a package with so many files goes past the maximum.
func (m Maximums) exceededByFiles(files int) bool {
	return files > m.Files
}

// Limit governs the size of a type, together with its methods, and that of a package.
type Limit struct {
	maximums Maximums
}

// Allow sets the maximum lines per type and files per package.
func Allow(maximums Maximums) Limit {
	return Limit{maximums: maximums.settled()}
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
	if !l.maximums.exceededByLines(lines) {
		return nil
	}
	subject := fmt.Sprintf("type '%s' with its methods", spec.Name)
	return []Breach{{Subject: subject, Unit: "lines", Actual: lines, Max: l.maximums.Lines, At: spec.At}}
}

// crowded returns the breach of a package with more files than the limit, reported in the
// first file of the package.
func (l Limit) crowded(project *artifact.Project, target *artifact.Artifact) []Breach {
	files := project.FileCount(target)
	if !l.maximums.exceededByFiles(files) || !project.Leads(target) {
		return nil
	}
	subject := fmt.Sprintf("package '%s'", target.PackageName)
	at := artifact.Location{Path: target.Path, Line: 1, Column: 1}
	return []Breach{{Subject: subject, Unit: "files", Actual: files, Max: l.maximums.Files, At: at}}
}
