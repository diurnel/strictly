package audit

import (
	"os"
	"runtime"
	"slices"
	"sync"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/branching"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/encapsulation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/naming"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/charter"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// docket lists the axioms of an audit with their thresholds, on two benches: one judges each
// Artifact on its own; the other needs the Project, because the types an Artifact uses may be
// declared elsewhere.
type docket struct {
	alone  fileBench
	across projectBench
}

func newDocket(within jurisdiction, terms *charter.Charter, custody collections.Custody) docket {
	return docket{
		alone: fileBench{
			jurisdiction: within,
			ceiling:      terms.Ceiling(),
			policy:       branching.GuardClausesOnly(),
			fields:       terms.FieldLimit(),
			glossary:     terms.Glossary(),
		},
		across: projectBench{
			jurisdiction: within,
			boundary:     terms.Boundary(),
			custody:      custody,
			sizes:        terms.SizeLimit(),
		},
	}
}

// jurisdiction decides which axiom judges which file an audit has read: an axiom the audit
// enforces judges every file that is not a test, and a test file only when it judges test files.
type jurisdiction struct {
	enforced func(string) bool
	terms    *charter.Charter
}

// enforces reports whether the audit enforces an axiom.
func (j jurisdiction) enforces(axiom string) bool {
	return j.enforced(axiom)
}

// judges reports whether an axiom judges a file the audit has read.
func (j jurisdiction) judges(axiom string, source *artifact.Artifact) bool {
	return j.enforced(axiom) && (!source.IsTest() || j.terms.JudgesTests(axiom))
}

// hearing is the outcome of inspecting one file: the Artifact and the Violations found in it,
// or the Omission that says why the file could not be inspected.
type hearing struct {
	source     *artifact.Artifact
	violations []verdict.Violation
	omissions  []verdict.Omission
}

// unheard is the hearing of a file that could not be inspected.
func unheard(path string, cause error) hearing {
	return hearing{omissions: []verdict.Omission{{Path: path, Reason: cause.Error()}}}
}

// joining adds the inspected Artifact to the list, when there is one.
func (h hearing) joining(sources []*artifact.Artifact) []*artifact.Artifact {
	if h.source == nil {
		return sources
	}
	return append(sources, h.source)
}

// hearings holds the outcome of every file of the audit target, in the order of the files.
type hearings []hearing

// sources returns the Artifacts that could be inspected.
func (h hearings) sources() []*artifact.Artifact {
	var inspected []*artifact.Artifact
	for _, held := range h {
		inspected = held.joining(inspected)
	}
	return inspected
}

// judgedNothing reports whether no file was inspected and none was left out for a failure:
// every file found was written by a program.
func (h hearings) judgedNothing() bool {
	return len(h.sources()) == 0 && len(h.omissions()) == 0
}

func (h hearings) violations() []verdict.Violation {
	var found []verdict.Violation
	for _, held := range h {
		found = append(found, held.violations...)
	}
	return found
}

func (h hearings) omissions() []verdict.Omission {
	var omitted []verdict.Omission
	for _, held := range h {
		omitted = append(omitted, held.omissions...)
	}
	return omitted
}

// inspect reads every file with a bounded pool of workers and judges it with the axioms
// that need nothing beyond the file itself.
func (d docket) inspect(files []string) hearings {
	held := make(hearings, len(files))
	pending := make(chan int, len(files))
	for i := range files {
		pending <- i
	}
	close(pending)

	var workers sync.WaitGroup
	for range min(runtime.NumCPU(), len(files)) {
		workers.Go(func() { d.drain(pending, files, held) })
	}
	workers.Wait()
	return held
}

// drain hears the pending files one at a time; each worker writes only to the slots it takes.
func (d docket) drain(pending <-chan int, files []string, held hearings) {
	for i := range pending {
		held[i] = d.hear(files[i])
	}
}

// hear inspects and judges one file. A generated file is not judged and is not an Omission:
// nobody in the project wrote it. Its types are still read when the Project is assembled.
func (d docket) hear(path string) hearing {
	src, err := os.ReadFile(path)
	if err != nil {
		return unheard(path, err)
	}
	source, err := golang.Inspect(path, src)
	if err != nil {
		return unheard(path, err)
	}
	if source.IsGenerated() {
		return hearing{}
	}
	return hearing{source: source, violations: d.alone.judge(source)}
}

// judgeAcross judges the inspected Artifacts with the axioms that need the Project.
// It also returns the files of the Project that could not be read to resolve types.
func (d docket) judgeAcross(
	inspected []*artifact.Artifact,
	dedicated []artifact.Identity,
	covered coverage,
) ([]verdict.Violation, []verdict.Omission, error) {
	return d.across.judge(inspected, dedicated, covered)
}

// fileBench judges one Artifact with the axioms that need nothing beyond it.
type fileBench struct {
	jurisdiction jurisdiction
	ceiling      indentation.Ceiling
	policy       branching.Policy
	fields       state.Limit
	glossary     naming.Glossary
}

func (b fileBench) judge(source *artifact.Artifact) []verdict.Violation {
	return slices.Concat(b.arrows(source), b.branches(source), b.crowded(source), b.exposed(source), b.abbreviated(source))
}

func (b fileBench) crowded(source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(state.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range state.Detect(b.fields, source) {
		violations = append(violations, violation(state.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func (b fileBench) exposed(source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(primitives.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range primitives.Detect(source) {
		violations = append(violations, violation(primitives.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func (b fileBench) abbreviated(source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(naming.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range naming.Detect(b.glossary, source) {
		violations = append(violations, violation(naming.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func (b fileBench) arrows(source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(indentation.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range indentation.Detect(b.ceiling, source) {
		violations = append(violations, violation(indentation.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func (b fileBench) branches(source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(branching.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range branching.Detect(b.policy, source) {
		violations = append(violations, violation(branching.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

// projectBench judges the Artifacts of an audit with the axioms that resolve types beyond the
// Artifact they judge.
type projectBench struct {
	jurisdiction jurisdiction
	boundary     trust.Boundary
	custody      collections.Custody
	sizes        size.Limit
}

func (b projectBench) accessors(project *artifact.Project, source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(encapsulation.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range encapsulation.Detect(project, source) {
		violations = append(violations, violation(encapsulation.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func (b projectBench) oversized(project *artifact.Project, source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(size.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range size.Detect(b.sizes, project, source) {
		violations = append(violations, violation(size.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

// needsProject reports whether any enforced axiom resolves types beyond the Artifact it judges.
func (b projectBench) needsProject() bool {
	return slices.ContainsFunc([]string{trust.Axiom, collections.Axiom, encapsulation.Axiom, size.Axiom}, b.jurisdiction.enforces)
}

// dedicatedAmong keeps the configured dedicated types only while their axiom is enforced.
func (b projectBench) dedicatedAmong(configured []artifact.Identity) []artifact.Identity {
	if !b.jurisdiction.enforces(collections.Axiom) {
		return nil
	}
	return configured
}

// judge judges the inspected Artifacts with the axioms that need the Project.
// It also returns the files of the Project that could not be read to resolve types.
func (b projectBench) judge(
	inspected []*artifact.Artifact,
	dedicated []artifact.Identity,
	covered coverage,
) ([]verdict.Violation, []verdict.Omission, error) {
	if !b.needsProject() {
		return nil, nil, nil
	}
	project, unread, err := assembleProject(inspected, b.dedicatedAmong(dedicated), covered)
	if err != nil {
		return nil, nil, err
	}
	var violations []verdict.Violation
	for _, source := range inspected {
		violations = append(violations, b.exposures(project, source)...)
		violations = append(violations, b.misplaced(project, source)...)
		violations = append(violations, b.accessors(project, source)...)
		violations = append(violations, b.oversized(project, source)...)
	}
	return violations, unread, nil
}

func (b projectBench) exposures(project *artifact.Project, source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(trust.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, exposure := range trust.Detect(b.boundary, project, source) {
		violations = append(violations, violation(trust.Axiom, exposure.Guidance(), exposure.At))
	}
	return violations
}

func (b projectBench) misplaced(project *artifact.Project, source *artifact.Artifact) []verdict.Violation {
	if !b.jurisdiction.judges(collections.Axiom, source) {
		return nil
	}
	var violations []verdict.Violation
	for _, breach := range collections.Detect(b.custody, project, source) {
		violations = append(violations, violation(collections.Axiom, breach.Guidance(), breach.At))
	}
	return violations
}

func violation(axiom, guidance string, at artifact.Location) verdict.Violation {
	return verdict.Violation{
		Axiom:    axiom,
		Guidance: guidance,
		At:       verdict.Location{Path: at.Path, Line: at.Line, Column: at.Column},
	}
}
