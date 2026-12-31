// Command strictly judges source code against design axioms and exits with the verdict.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// Exit codes of the command.
const (
	exitApproved = 0
	exitRejected = 1
	exitError    = 2 // Bad usage, an audit that could not run, or one that could not inspect everything
)

const (
	formatHuman = "human"
	formatAgent = "agent"
)

const usage = `strictly — Deterministic architectural & design guardrail for AI-generated code

Usage:
  strictly check [path] [--axioms=all|id1,id2 | --only=id1,id2]
                 [--format=human|agent] [--diff[=files|new]] [--since=<commit>]
                 [--fail-on=error|warning | --fail-on-warning]

  --axioms  add axioms to the ones the configuration enables, by id or by
            category; all adds every axiom, the opt-in ones included
  --only    enforce these axioms and no other, whatever the configuration says
  --diff    judge only the files that changed since the last commit: modified,
            staged or not yet tracked (needs Git). --diff=new judges everything
            and reports only the violations that were not there before
  --since   with --diff, count the changes from where the branch left this
            commit (a branch, a tag or a hash) instead of from the last commit
  --fail-on the mildest severity that rejects: error (default) or warning.
            Each axiom has a severity (error, warning or notice), set under
            the axiom in .strictly.yaml; a notice never rejects
  --fail-on-warning
            the same as --fail-on=warning; with --fail-on=error, a usage error
  strictly explain <axiom-id>
  strictly axioms

Exit codes:
  0  approved: everything was inspected and no violation reaches --fail-on;
     or no axiom is enabled: no file is read, a warning replaces the verdict
  1  rejected: at least one violation reaches --fail-on
  2  error: bad usage, nothing to inspect (with an axiom enabled), or files that could not be inspected and no violation reaching --fail-on`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one command and returns its exit code.
func run(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		fmt.Fprintln(stderr, usage)
		return exitError
	}

	switch arguments[0] {
	case "check":
		return runCheck(arguments[1:], stdout, stderr)
	case "explain":
		return runExplain(arguments[1:], stdout, stderr)
	case "axioms":
		return runListAxioms(stdout)
	}
	fmt.Fprintln(stderr, usage)
	return exitError
}

// request is what a `check` command line asks for: the audit and the format of its output.
type request struct {
	scope  audit.Scope
	format string
}

// diffMode is how much of what changed an audit judges: nothing special, the changed files
// whole, or everything with only the violations the change brought.
type diffMode string

const (
	diffOff   diffMode = ""
	diffFiles diffMode = "files"
	diffNew   diffMode = "new"
)

// String is the mode as it is written on the command line.
func (d *diffMode) String() string {
	return string(*d)
}

// Set reads --diff (which the flag package hands over as "true"), --diff=files and --diff=new.
func (d *diffMode) Set(written string) error {
	switch written {
	case "true", string(diffFiles):
		*d = diffFiles
	case string(diffNew):
		*d = diffNew
	case "false":
		*d = diffOff
	default:
		return fmt.Errorf("unknown diff mode %q (want %q or %q)", written, diffFiles, diffNew)
	}
	return nil
}

// threshold is the mildest severity that rejects the audit, as --fail-on writes it.
type threshold verdict.Severity

// String is the threshold as it is written on the command line.
func (t *threshold) String() string {
	return verdict.Severity(*t).String()
}

// Set reads --fail-on=error and --fail-on=warning. A notice never rejects, so it is no threshold.
func (t *threshold) Set(written string) error {
	severity, err := verdict.ParseSeverity(written)
	if err != nil || severity == verdict.Notice {
		return fmt.Errorf("unknown threshold %q (want %q or %q)", written, verdict.Error, verdict.Warning)
	}
	*t = threshold(severity)
	return nil
}

// since is the Diff the mode asks for, counting the changes from a commit. --since makes it ask
// for the changed files when no mode was written.
func (d *diffMode) since(commit string) audit.Diff {
	mode := *d
	if mode == diffOff && commit != "" {
		mode = diffFiles
	}
	return audit.Diff{ChangedOnly: mode == diffFiles, NewOnly: mode == diffNew, Since: commit}
}

// IsBoolFlag lets --diff be written without a value.
func (d *diffMode) IsBoolFlag() bool {
	return true
}

// parseCheck reads the arguments of `check`. Flags may come before or after the path.
func parseCheck(arguments []string) (request, error) {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	axioms := flags.String("axioms", "", "Comma-separated list of axioms to add to the configured ones, or all")
	format := flags.String("format", formatHuman, "Output format: human | agent")

	only := flags.String("only", "", "Comma-separated list of the only axioms to enforce")
	var diff diffMode
	flags.Var(&diff, "diff", "Judge only what changed since the last commit: files (default) or new")

	since := flags.String("since", "", "With --diff, the commit to count the changes from")
	var failOn threshold
	flags.Var(&failOn, "fail-on", "The mildest severity that rejects: error (default) or warning")
	failOnWarning := flags.Bool("fail-on-warning", false, "Same as --fail-on=warning")

	paths, err := positionals(flags, arguments)
	if err != nil {
		return request{}, err
	}
	if len(paths) > 1 {
		return request{}, fmt.Errorf("check takes one path, got %d: %s", len(paths), strings.Join(paths, " "))
	}
	if *format != formatHuman && *format != formatAgent {
		return request{}, fmt.Errorf("unknown format %q (want %q or %q)", *format, formatHuman, formatAgent)
	}
	severity, err := failOn.joined(*failOnWarning, written(flags, "fail-on"))
	if err != nil {
		return request{}, err
	}
	scope := audit.Scope{
		TargetPath: targetAmong(paths),
		Axioms:     audit.Axioms{Enabled: parseAxiomFilter(*axioms), Only: parseAxiomFilter(*only)},
		Diff:       diff.since(*since),
		FailOn:     severity,
	}
	return request{scope: scope, format: *format}, nil
}

// joined folds --fail-on-warning, an alias of --fail-on=warning, into the threshold --fail-on
// wrote. The alias contradicts a --fail-on written as error. --fail-on-warning=false is no alias.
func (t *threshold) joined(failOnWarning, failOnWritten bool) (verdict.Severity, error) {
	if !failOnWarning {
		return verdict.Severity(*t), nil
	}
	if failOnWritten && verdict.Severity(*t) != verdict.Warning {
		return 0, fmt.Errorf("--fail-on-warning and --fail-on=%s ask for different thresholds: use one of them", t)
	}
	return verdict.Warning, nil
}

// written reports whether the command line set the flag of that name.
func written(flags *flag.FlagSet, name string) bool {
	found := false
	flags.Visit(func(set *flag.Flag) { found = found || set.Name == name })
	return found
}

// positionals parses the flags and returns the arguments that are not flags. The flag package
// stops at the first of them, so parsing resumes after each one.
func positionals(flags *flag.FlagSet, arguments []string) ([]string, error) {
	if err := flags.Parse(arguments); err != nil {
		return nil, err
	}
	if flags.NArg() == 0 {
		return nil, nil
	}
	first, remaining := flags.Arg(0), flags.Args()[1:]
	rest, err := positionals(flags, remaining)
	return append([]string{first}, rest...), err
}

func targetAmong(paths []string) string {
	if len(paths) == 0 {
		return "."
	}
	return paths[0]
}

func runCheck(arguments []string, stdout, stderr io.Writer) int {
	asked, err := parseCheck(arguments)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(stdout, usage)
		return exitApproved
	}
	if err != nil {
		fmt.Fprintf(stderr, "usage error: %v\n\n%s\n", err, usage)
		return exitError
	}

	started := time.Now()
	judgment, err := audit.Conduct(asked.scope)
	if err != nil {
		return failed(err, asked, stdout, stderr)
	}

	render(judgment, asked.format, time.Since(started), stdout, stderr)
	return exitCodeOf(judgment)
}

// failed reports an audit that issued no Verdict. One under which no axiom is enforced is no
// error: it is written as a warning that nothing was judged, with neither approval nor rejection.
func failed(err error, asked request, stdout, stderr io.Writer) int {
	if errors.Is(err, audit.ErrNothingEnforced) {
		asked.unjudged(stdout, stderr)
		return exitApproved
	}
	fmt.Fprintf(stderr, "audit error: %v\n", err)
	return exitError
}

// unjudged warns, in the format asked, that no axiom is enforced: in the agent format a line on
// stdout about the target as written on the command line, in the human format a line on stderr.
func (r request) unjudged(stdout, stderr io.Writer) {
	if r.format == formatAgent {
		fmt.Fprintf(stdout, "%s:1|%s|%s|%v\n", r.scope.TargetPath, verdict.Warning, unjudgedAxiom, audit.ErrNothingEnforced)
		return
	}
	fmt.Fprintf(stderr, "warning: %v\n", audit.ErrNothingEnforced)
}

// exitCodeOf never approves an audit that left files out, even when nothing was found.
func exitCodeOf(judgment verdict.Verdict) int {
	if judgment.IsRejected() {
		return exitRejected
	}
	if !judgment.IsComplete() {
		return exitError
	}
	return exitApproved
}

func runExplain(arguments []string, stdout, stderr io.Writer) int {
	if len(arguments) == 0 {
		fmt.Fprintln(stderr, "usage: strictly explain <axiom-id>")
		return exitError
	}

	doc, err := catalog.Explain(arguments[0])
	if err != nil {
		fmt.Fprintf(stderr, "explain error: %v\n", err)
		return exitRejected
	}
	fmt.Fprintln(stdout, doc)
	return exitApproved
}

func runListAxioms(stdout io.Writer) int {
	for _, id := range catalog.AvailableAxioms() {
		fmt.Fprintln(stdout, id)
	}
	return exitApproved
}

func render(judgment verdict.Verdict, format string, elapsed time.Duration, stdout, stderr io.Writer) {
	if format == formatAgent {
		renderForAgent(judgment, stdout)
		return
	}
	renderForHuman(judgment, elapsed.Round(time.Microsecond), stdout, stderr)
}

// incompleteAxiom labels, in the agent format, a file that could not be inspected.
// It is not an axiom: it tells the agent that the audit did not judge that file.
const incompleteAxiom = "audit/incomplete"

// unjudgedAxiom labels, in the agent format, an audit under which no axiom is enforced.
// It is not an axiom: it tells the agent that nothing was judged.
const unjudgedAxiom = "audit/unjudged"

// renderForAgent prints the ultra-compact output: ~15 tokens per line to preserve LLM context window.
// A file that could not be inspected keeps the approval away, so it is written as an error.
func renderForAgent(judgment verdict.Verdict, stdout io.Writer) {
	for viol := range judgment.AllViolations() {
		fmt.Fprintf(stdout, "%s:%d|%s|%s|%s\n", viol.At.Path, viol.At.Line, viol.Severity, viol.Axiom, viol.Guidance)
	}
	for omitted := range judgment.AllOmissions() {
		fmt.Fprintf(stdout, "%s:1|%s|%s|not inspected: %s\n", omitted.Path, verdict.Error, incompleteAxiom, omitted.Reason)
	}
}

func renderForHuman(judgment verdict.Verdict, elapsed time.Duration, stdout, stderr io.Writer) {
	for viol := range judgment.AllViolations() {
		fmt.Fprintf(stdout, "[%s] [%s] %s:%d:%d — %s\n", viol.Severity, viol.Axiom, viol.At.Path, viol.At.Line, viol.At.Column, viol.Guidance)
	}
	for omitted := range judgment.AllOmissions() {
		fmt.Fprintf(stderr, "warning: %s was not inspected: %s\n", omitted.Path, omitted.Reason)
	}
	fmt.Fprintln(stdout, judgment.Summary(elapsed))
}

func parseAxiomFilter(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	for i, part := range parts {
		parts[i] = strings.TrimSpace(part)
	}
	return slices.DeleteFunc(parts, func(part string) bool { return part == "" })
}
