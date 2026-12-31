// Package charter reads the terms a project sets for its own audits from .strictly.yaml.
package charter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/naming"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// FileName is the configuration file looked up at the root of the Git repository,
// or next to the audit target when there is no repository.
const FileName = ".strictly.yaml"

// Charter holds the terms of an audit: which axioms apply and how strictly.
// The zero Charter is the built-in default.
type Charter struct {
	board      switchboard
	provisions provisions
	tests      bool
}

// limits holds the numbers a project set for its axioms, each under the axiom and the name of
// the parameter.
type limits map[string]int

func limitKey(axiom, parameter string) string {
	return axiom + "#" + parameter
}

// of returns the number set for a parameter of an axiom, or the fallback when the project set none.
func (l limits) of(axiom, parameter string, fallback int) int {
	if number, set := l[limitKey(axiom, parameter)]; set {
		return number
	}
	return fallback
}

// set records the number written for a parameter; one that allows nothing is rejected.
func (l limits) set(axiom, parameter string, number *int) error {
	if number == nil {
		return nil
	}
	if *number < 1 {
		return fmt.Errorf("%s must be at least 1, got %d", parameter, *number)
	}
	l[limitKey(axiom, parameter)] = *number
	return nil
}

// Names of the numeric parameters.
const (
	maxDepth  = "max_depth"
	maxFields = "max_fields"
	maxLines  = "max_lines"
	maxFiles  = "max_files"
	minLength = "min_length"
)

// defaultDepth is the depth every axiom with a depth allows when the project sets none.
const defaultDepth = 1

// Boundary establishes the terms of demeter/train-wreck as the project configured them.
func (c *Charter) Boundary() trust.Boundary {
	return c.provisions.boundary()
}

// Ceiling establishes the terms of calisthenics/one-level-indentation as the project configured them.
func (c *Charter) Ceiling() indentation.Ceiling {
	return c.provisions.ceiling()
}

// FieldLimit establishes the terms of calisthenics/max-instance-variables as the project configured them.
func (c *Charter) FieldLimit() state.Limit {
	return c.provisions.fieldLimit()
}

// SizeLimit establishes the terms of calisthenics/small-entities as the project configured them.
func (c *Charter) SizeLimit() size.Limit {
	return c.provisions.sizeLimit()
}

// Glossary establishes the terms of calisthenics/no-abbreviations as the project configured them.
func (c *Charter) Glossary() naming.Glossary {
	return c.provisions.glossary()
}

// vocabulary holds the words a project adds to the allowed and to the forbidden ones.
type vocabulary struct {
	allowed   wordList
	forbidden wordList
}

func (v vocabulary) glossary(shortest int) naming.Glossary {
	return naming.Adopt(shortest, v.allowed.words(), v.forbidden.words())
}

// wordList is a list of words as a project writes it in its configuration.
type wordList []string

// words returns a copy of the words.
func (w wordList) words() []string {
	return slices.Clone(w)
}

// roster lists the structs with auxiliary fields a project declares as First-Class Collections.
type roster []artifact.Identity

func (r roster) copy() []artifact.Identity {
	return slices.Clone(r)
}

// custody establishes the terms of first-class-collections with this roster entrusted.
func (r roster) custody(level string) (collections.Custody, error) {
	return collections.Establish(level, r)
}

// entrustment is what a project wrote for first-class-collections: how strictly it applies, and
// the structs with auxiliary fields it entrusts with a collection.
type entrustment struct {
	level     string
	dedicated roster
}

// custody establishes the terms of first-class-collections as the project wrote them.
func (e entrustment) custody() (collections.Custody, error) {
	return e.dedicated.custody(e.level)
}

// dedicatedTypes returns a copy of the structs declared as First-Class Collections.
func (e entrustment) dedicatedTypes() []artifact.Identity {
	return e.dedicated.copy()
}

// grades holds the severity a project set for each axiom.
type grades map[string]verdict.Severity

// of returns the severity set for an axiom, or the default_severity of its specification when
// the project set none.
func (g grades) of(axiom string) verdict.Severity {
	if severity, set := g[axiom]; set {
		return severity
	}
	// A specification without a valid default_severity yields the gravest severity; the tests
	// of the catalog keep every specification valid.
	severity, _ := catalog.DefaultSeverity(axiom)
	return severity
}

// set records the severity written for an axiom; a word that names no severity is rejected.
func (g grades) set(axiom string, written *string) error {
	if written == nil {
		return nil
	}
	severity, err := verdict.ParseSeverity(*written)
	if err != nil {
		return err
	}
	g[axiom] = severity
	return nil
}

// Severity says how much a violation of an axiom weighs in the Verdict, as the project set it
// or, by default, as the specification of the axiom declares.
func (c *Charter) Severity(axiom string) verdict.Severity {
	return c.board.severity(axiom)
}

// scrutiny holds, per axiom, whether the project set it to judge test files.
type scrutiny map[string]bool

// set records what the project wrote for `tests` under an axiom; nothing written leaves the axiom
// to follow the top `tests`.
func (s scrutiny) set(axiom string, written *bool) {
	if written == nil {
		return
	}
	s[axiom] = *written
}

// of returns whether an axiom judges test files, as the project set it under the axiom, or the
// fallback when it set nothing there.
func (s scrutiny) of(axiom string, fallback bool) bool {
	if judges, set := s[axiom]; set {
		return judges
	}
	return fallback
}

// exemptions is the set of axioms a project switched off.
type exemptions map[string]bool

func (e exemptions) exempt(axiom string) {
	e[axiom] = true
}

// switchboard holds what a project wrote under every axiom for the terms all of them accept:
// whether the axiom applies, how much its violations weigh, and whether it judges test files.
type switchboard struct {
	disabled exemptions
	enabled  exemptions
	grades   grades
	tests    scrutiny
}

func newSwitchboard() switchboard {
	return switchboard{disabled: exemptions{}, enabled: exemptions{}, grades: grades{}, tests: scrutiny{}}
}

// enables reports whether an axiom applies: one the project did not switch off, and, for an
// opt-in axiom, one it switched on.
func (s switchboard) enables(axiom string) bool {
	if catalog.IsOptIn(axiom) {
		return s.enabled[axiom]
	}
	return !s.disabled[axiom]
}

// severity returns the severity of an axiom, as the project set it or as its specification declares.
func (s switchboard) severity(axiom string) verdict.Severity {
	return s.grades.of(axiom)
}

// set records the switches written for an axiom. A severity that names none is rejected, and then
// nothing is recorded.
func (s switchboard) set(axiom string, written switches) error {
	if err := s.grades.set(axiom, written.Severity); err != nil {
		return err
	}
	s.choose(axiom, written.Enabled)
	s.tests.set(axiom, written.Tests)
	return nil
}

// judgesTests reports whether an axiom judges test files, as the project set it under the axiom,
// or the fallback when it set nothing there.
func (s switchboard) judgesTests(axiom string, fallback bool) bool {
	return s.tests.of(axiom, fallback)
}

// choose records what the project wrote for `enabled`; nothing written leaves the default.
func (s switchboard) choose(axiom string, enabled *bool) {
	if enabled == nil {
		return
	}
	if *enabled {
		s.enabled.exempt(axiom)
		return
	}
	s.disabled.exempt(axiom)
}

// Enables reports whether an axiom applies to the project: one it did not switch off, and, for
// an opt-in axiom, one it switched on.
func (c *Charter) Enables(axiom string) bool {
	return c.board.enables(axiom)
}

// DedicatedTypes returns a copy of the structs with auxiliary fields declared as First-Class Collections.
func (c *Charter) DedicatedTypes() []artifact.Identity {
	return c.provisions.dedicatedTypes()
}

// Custody establishes the terms of first-class-collections as the project configured them.
func (c *Charter) Custody() (collections.Custody, error) {
	return c.provisions.custody()
}

// Kind is what a file is to an audit, as the Dialect that reads it tells.
type Kind int

const (
	// Unread is a file no Dialect reads.
	Unread Kind = iota
	// Source is code of the project.
	Source
	// Test is a test of the project.
	Test
)

// JudgesTests reports whether an axiom judges test files: as the project set `tests` under the
// axiom, or, when it set nothing there, as the top `tests` says.
func (c *Charter) JudgesTests(axiom string) bool {
	return c.board.judgesTests(axiom, c.tests)
}

// Admission decides which files an audit that enforces these axioms reads: test files too when
// at least one enforced axiom judges them.
func (c *Charter) Admission(enforced func(string) bool) Admission {
	return Admission{tests: slices.ContainsFunc(catalog.AvailableAxioms(), func(axiom string) bool {
		return enforced(axiom) && c.JudgesTests(axiom)
	})}
}

// Admission is which files an audit reads: source always, and tests when it reads them too.
type Admission struct {
	tests bool
}

// Admits reports whether the audit reads a file of this kind.
func (a Admission) Admits(file Kind) bool {
	return file == Source || a.tests && file == Test
}

// Sought says what the audit looks for in a target, so the reader of an audit that found
// nothing can tell a wrong path from a path that holds only what was left out.
func (a Admission) Sought() string {
	if a.tests {
		return "no Go file found"
	}
	return "no Go file found (test files are left out unless `tests: true` is set in " + FileName + ", at the top or under an axiom)"
}

// Discover reads the Charter that governs an audit target. Without a file, the defaults apply.
func Discover(target string) (Charter, error) {
	location, err := locate(target)
	if err != nil {
		return Charter{}, err
	}
	raw, err := os.ReadFile(location)
	if errors.Is(err, fs.ErrNotExist) {
		return Charter{}, nil
	}
	if err != nil {
		return Charter{}, err
	}
	terms, err := Parse(raw)
	if err != nil {
		return Charter{}, fmt.Errorf("%s: %w", location, err)
	}
	return terms, nil
}

type document struct {
	Tests  bool    `yaml:"tests"`
	Axioms entries `yaml:"axioms"`
}

// switches are the terms every axiom accepts: whether it applies, how much its violations weigh,
// and whether it judges test files.
type switches struct {
	Enabled  *bool   `yaml:"enabled"`
	Severity *string `yaml:"severity"`
	Tests    *bool   `yaml:"tests"` // Nothing written: the axiom follows the top tests
}

type depthTerms struct {
	switches `yaml:",inline"`
	MaxDepth *int `yaml:"max_depth"`
}

type fieldTerms struct {
	switches  `yaml:",inline"`
	MaxFields *int `yaml:"max_fields"`
}

type sizeTerms struct {
	switches `yaml:",inline"`
	MaxLines *int `yaml:"max_lines"`
	MaxFiles *int `yaml:"max_files"`
}

type namingTerms struct {
	switches  `yaml:",inline"`
	MinLength *int     `yaml:"min_length"`
	Allowed   wordList `yaml:"allowed"`
	Forbidden wordList `yaml:"forbidden"`
}

type collectionTerms struct {
	switches  `yaml:",inline"`
	Level     string      `yaml:"level"`
	Dedicated dedications `yaml:"dedicated"`
}

// dedicatedTypes reads the dedicated structs the project declares.
func (t collectionTerms) dedicatedTypes() ([]artifact.Identity, error) {
	return t.Dedicated.identities()
}

// dedications are the dedicated structs of a project, each written as <import path>.<TypeName>.
type dedications []string

// Parse validates the content of a configuration file. Unknown keys, axioms and levels are rejected
// instead of being replaced by defaults.
func Parse(raw []byte) (Charter, error) {
	var doc document
	if err := decodeStrictly(raw, &doc); err != nil {
		return Charter{}, err
	}
	terms, err := doc.charter()
	if err != nil {
		return Charter{}, err
	}
	return terms, nil
}

// charter turns the document into a Charter, reporting every invalid axiom entry at once.
func (d document) charter() (Charter, error) {
	terms := Charter{board: newSwitchboard(), provisions: newProvisions(), tests: d.Tests}
	return terms, d.Axioms.adoptedBy(&terms)
}

// entries are the terms written for each axiom, as found in the file.
type entries map[string]yaml.Node

// adoptedBy gives every entry to the Charter, in the order of the axiom ids.
func (e entries) adoptedBy(terms *Charter) error {
	problems := make([]error, 0, len(e))
	for _, axiom := range slices.Sorted(maps.Keys(e)) {
		problems = append(problems, terms.adopt(axiom, e[axiom]))
	}
	return errors.Join(problems...)
}

func (c *Charter) adopt(axiom string, node yaml.Node) error {
	if !catalog.Knows(axiom) {
		return fmt.Errorf("unknown axiom %q", axiom)
	}
	raw, err := yaml.Marshal(&node)
	if err != nil {
		return err
	}
	common, err := c.provisions.adopt(axiom, raw)
	if err == nil {
		err = c.board.set(axiom, common)
	}
	if err != nil {
		return fmt.Errorf("axiom %s: %w", axiom, err)
	}
	return nil
}

// identities reads every entry, and reports all the malformed ones together.
func (d dedications) identities() ([]artifact.Identity, error) {
	ids := make([]artifact.Identity, 0, len(d))
	problems := make([]error, 0, len(d))
	for _, entry := range d {
		id, err := identityOf(entry)
		ids = append(ids, id)
		problems = append(problems, err)
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	return ids, nil
}

// identityOf splits "<import path>.<TypeName>" at the dot that follows the last path segment.
func identityOf(entry string) (artifact.Identity, error) {
	segment := strings.LastIndex(entry, "/") + 1
	dot := strings.LastIndex(entry[segment:], ".")
	if dot <= 0 || segment+dot == len(entry)-1 {
		return artifact.Identity{}, fmt.Errorf("dedicated type %q must be written as <import path>.<TypeName>", entry)
	}
	return artifact.Identity{Package: entry[:segment+dot], Name: entry[segment+dot+1:]}, nil
}

func decodeStrictly(raw []byte, into any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	err := decoder.Decode(into)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// locate finds where the configuration file of a target would be.
func locate(target string) (string, error) {
	start, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	if info, statErr := os.Stat(start); statErr == nil && !info.IsDir() {
		start = filepath.Dir(start)
	}
	return filepath.Join(repositoryRoot(start), FileName), nil
}

// repositoryRoot walks up to the directory that holds .git; without one, the start directory stands.
func repositoryRoot(start string) string {
	root, found := enclosingRepository(start)
	if !found {
		return start
	}
	return root
}

func enclosingRepository(dir string) (string, bool) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return dir, true
	}
	parent := filepath.Dir(dir)
	if parent == dir {
		return "", false
	}
	return enclosingRepository(parent)
}
