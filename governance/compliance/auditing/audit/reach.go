package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// assembleProject extends the audit target with the project packages it depends on,
// so that types declared outside the files being judged can be resolved:
// the rest of each target package and, transitively, every imported package of the same module.
// External libraries are never read, and test files are read only when the audit covers them.
//
// A file of the Project that cannot be read or parsed is returned as an Omission: the types it
// declares stay unresolved, so what depends on them was not fully judged.
func assembleProject(
	inspected []*artifact.Artifact,
	dedicated []artifact.Identity,
	covered coverage,
) (*artifact.Project, []verdict.Omission, error) {
	extent := &reach{covered: covered, frontier: frontier{modules: modules{}, visited: ledger{}}, held: ledger{}}
	for _, source := range inspected {
		extent.hold(source)
	}
	for _, id := range dedicated {
		extent.seek(id.Package)
	}
	extent.exhaust()

	project := extent.project()
	missing := slices.IndexFunc(dedicated, func(id artifact.Identity) bool { return !project.Declares(id) })
	if missing >= 0 {
		return nil, nil, fmt.Errorf("dedicated type %q in %s does not exist in the project", dedicated[missing], charter.FileName)
	}
	return project, extent.unread, nil
}

// modules remembers the Go module of each directory seen.
type modules map[string]golang.Module

func (m modules) of(dir string) golang.Module {
	if module, known := m[dir]; known {
		return module
	}
	module := golang.ModuleOf(dir)
	m[dir] = module
	return module
}

// queue adds the directory of an import path to the worklist, for every module that declares it.
func (m modules) queue(importPath string, into *worklist) {
	for _, module := range m {
		into.pushWithin(module, importPath)
	}
}

// ledger marks what has already been taken, so nothing is read twice.
type ledger map[string]bool

// claim marks the entry and reports whether this was the first claim on it.
func (l ledger) claim(entry string) bool {
	if l[entry] {
		return false
	}
	l[entry] = true
	return true
}

// worklist holds the directories still to read.
type worklist []string

func (w *worklist) push(dir string) {
	*w = append(*w, dir)
}

// pushWithin queues the directory of an import path only when the module declares that package.
func (w *worklist) pushWithin(module golang.Module, importPath string) {
	if dir, inProject := module.DirOf(importPath); inProject {
		w.push(dir)
	}
}

func (w *worklist) pop() (string, bool) {
	last := len(*w) - 1
	if last < 0 {
		return "", false
	}
	dir := (*w)[last]
	*w = (*w)[:last]
	return dir, true
}

// frontier is where the reading of the Project stands: the directories still to read, the ones
// read already, and the module each directory seen belongs to.
type frontier struct {
	modules modules
	pending worklist
	visited ledger // Directories already read in full
}

// moduleOf returns the Go module of a directory.
func (f *frontier) moduleOf(dir string) golang.Module {
	return f.modules.of(dir)
}

// extend queues the directory of an Artifact and every directory of the module it imports.
func (f *frontier) extend(dir string, module golang.Module, source *artifact.Artifact) {
	f.pending.push(dir)
	for imported := range source.AllImports() {
		f.pending.pushWithin(module, imported.Path)
	}
}

// seek queues the directory of a package named by import path.
func (f *frontier) seek(importPath string) {
	f.modules.queue(importPath, &f.pending)
}

// next takes the next directory still to read, skipping the ones read already.
func (f *frontier) next() (string, bool) {
	dir, more := f.pending.pop()
	for more && !f.visited.claim(dir) {
		dir, more = f.pending.pop()
	}
	return dir, more
}

// gathered holds every Artifact that makes up the Project.
type gathered []*artifact.Artifact

func (g *gathered) add(source *artifact.Artifact) {
	*g = append(*g, source)
}

// assemble makes a Project out of everything gathered.
func (g *gathered) assemble() *artifact.Project {
	return artifact.Assemble(*g)
}

// unread holds what the Project needed and could not be read.
type unread []verdict.Omission

func (u *unread) note(path string, cause error) {
	*u = append(*u, verdict.Omission{Path: path, Reason: cause.Error()})
}

// reach tracks how far into the Project an audit has read.
type reach struct {
	covered  coverage
	frontier frontier
	held     ledger // Files already inspected
	sources  gathered
	unread   unread
}

// project assembles the Project out of everything read so far.
func (r *reach) project() *artifact.Project {
	return r.sources.assemble()
}

// hold takes an Artifact inspected as part of the audit target into the Project.
func (r *reach) hold(source *artifact.Artifact) {
	file, err := filepath.Abs(source.Path)
	if err != nil {
		return
	}
	r.held.claim(file)
	r.settle(source, filepath.Dir(file))
}

// settle gives the Artifact its package identity and queues every directory it depends on.
func (r *reach) settle(source *artifact.Artifact, dir string) {
	module := r.frontier.moduleOf(dir)
	source.Package = module.PackageOf(dir, source)
	r.sources.add(source)
	r.frontier.extend(dir, module, source)
}

// seek queues the directory of a package named by import path.
func (r *reach) seek(importPath string) {
	r.frontier.seek(importPath)
}

// exhaust reads pending directories until the Project holds everything the target depends on.
func (r *reach) exhaust() {
	for dir, more := r.frontier.next(); more; dir, more = r.frontier.next() {
		r.read(dir)
	}
}

func (r *reach) read(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		r.unread.note(dir, err)
		return
	}
	for _, entry := range entries {
		r.inspect(dir, entry)
	}
}

func (r *reach) inspect(dir string, entry os.DirEntry) {
	file := filepath.Join(dir, entry.Name())
	if entry.IsDir() || !r.covered.admits(entry.Name()) || !r.held.claim(file) {
		return
	}
	src, err := os.ReadFile(file)
	if err != nil {
		r.unread.note(file, err)
		return
	}
	source, err := golang.Inspect(file, src)
	if err != nil {
		r.unread.note(file, err)
		return
	}
	r.settle(source, dir)
}
