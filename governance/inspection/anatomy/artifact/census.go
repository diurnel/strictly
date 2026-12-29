package artifact

import "slices"

// census holds, per package, the files written by someone in the project that are not tests:
// what counts toward the size of a package and of its types.
type census map[string][]*Artifact

func (c census) record(source *Artifact) {
	if !source.counted() {
		return
	}
	c[source.Package] = append(c[source.Package], source)
}

// paths returns the paths of the files of a package, in order.
func (c census) paths(importPath string) []string {
	paths := make([]string, 0, len(c[importPath]))
	for _, source := range c[importPath] {
		paths = append(paths, source.Path)
	}
	slices.Sort(paths)
	return paths
}

// methodLines sums the lines of the methods a type of the package declares, in any file.
func (c census) methodLines(importPath, owner string) int {
	lines := 0
	for _, source := range c[importPath] {
		lines += source.methodLines(owner)
	}
	return lines
}

// methodLines sums the lines of the methods of a type declared in this Artifact.
func (a *Artifact) methodLines(owner string) int {
	lines := 0
	for behavior := range a.AllBehaviors() {
		lines += behavior.linesOwnedBy(owner)
	}
	return lines
}

// linesOwnedBy returns the lines of the Behavior when it is a method of the given type.
func (b Behavior) linesOwnedBy(owner string) int {
	if b.OwnerType() != owner {
		return 0
	}
	return b.Body.Lines
}

// LinesOf returns the size of a type declared in the Artifact: the lines of its declaration plus
// those of its methods, wherever they are in the package.
func (p *Project) LinesOf(within *Artifact, spec TypeSpec) int {
	return p.atlas.linesOf(within, spec)
}

// FileCount returns how many files the package of the Artifact has, leaving out tests and generated files.
func (p *Project) FileCount(within *Artifact) int {
	return p.atlas.fileCount(within)
}

// Leads reports whether the Artifact is the first file of its package, where the package is judged.
func (p *Project) Leads(within *Artifact) bool {
	return p.atlas.leads(within)
}
