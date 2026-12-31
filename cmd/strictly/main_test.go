package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/catalog"
)

const cartSource = `package cart

type Cart struct {
	Owner string
	Items []int
}

func (c *Cart) Add(n int) {
	c.Items = append(c.Items, n)
}
`

func workspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module example.com/shop\n\ngo 1.27\n"
	for name, content := range files {
		writeFile(t, filepath.Join(root, filepath.FromSlash(name)), content)
	}
	return root
}

// writeFile writes content at path, creating its directory, and stops the test on a failure.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func execute(arguments ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = run(arguments, &out, &errs)
	return code, out.String(), errs.String()
}

func TestParseCheck(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string // rendered request, or "error: <fragment>"
	}{
		{"defaults", nil, ". [] human []   error"},
		{"path only", []string{"pkg"}, "pkg [] human"},
		{"flags before the path", []string{"--format=agent", "--axioms=demeter", "pkg"}, "pkg [demeter] agent"},
		{"flags after the path", []string{"pkg", "--format=agent", "--axioms=demeter"}, "pkg [demeter] agent"},
		{"flags around the path", []string{"-format", "agent", "pkg", "-axioms", "a, b ,,"}, "pkg [a b] agent"},
		{"all axioms", []string{"--axioms=all"}, ". [all] human"},
		{"only some axioms", []string{"--only=demeter, calisthenics/no-else"}, ". [] human [demeter calisthenics/no-else]  "},
		{"changed files", []string{"--diff", "pkg"}, "pkg [] human [] files"},
		{"new violations", []string{"pkg", "--diff=new"}, "pkg [] human [] new"},
		{"changes since a commit", []string{"--since=main"}, ". [] human [] files main"},
		{"new violations since a commit", []string{"--diff=new", "--since", "v1"}, ". [] human [] new v1"},
		{"fail on warnings", []string{"--fail-on=warning", "pkg"}, "pkg [] human []   warning"},
		{"fail on errors", []string{"pkg", "--fail-on", "error"}, "pkg [] human []   error"},
		{"fail on warnings by the alias", []string{"--fail-on-warning", "pkg"}, "pkg [] human []   warning"},
		{"the alias agrees with fail on warnings", []string{"--fail-on=warning", "--fail-on-warning"}, ". [] human []   warning"},
		{"the alias turned off", []string{"--fail-on=warning", "--fail-on-warning=false"}, ". [] human []   warning"},
		{"the alias turned off alone", []string{"--fail-on-warning=false"}, ". [] human []   error"},
		{"the alias contradicts fail on errors", []string{"--fail-on-warning", "--fail-on=error"}, "error: --fail-on-warning and --fail-on=error"},
		{"fail on notices", []string{"--fail-on=notice"}, "error: invalid"},
		{"unknown threshold", []string{"--fail-on=never"}, "error: invalid"},
		{"unknown diff mode", []string{"--diff=words"}, "error: invalid"},
		{"two paths", []string{"a", "b"}, "error: check takes one path"},
		{"unknown format", []string{"--format=json"}, "error: unknown format"},
		{"unknown flag", []string{"pkg", "--fromat=agent"}, "error: flag provided but not defined"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertParses(t, tt.args, tt.want)
		})
	}
}

// assertParses checks that the request parseCheck reads from arguments, or its error, renders with
// the prefix want.
func assertParses(t *testing.T, arguments []string, want string) {
	t.Helper()
	asked, err := parseCheck(arguments)
	scope := asked.scope
	axioms, diff := scope.Axioms, scope.Diff
	got := fmt.Sprintf("%s %v %s %v %s %s %s", scope.TargetPath, axioms.Enabled, asked.format, axioms.Only, modeOf(diff), diff.Since, scope.FailOn)
	if err != nil {
		got = "error: " + err.Error()
	}
	if !strings.HasPrefix(got, want) {
		t.Errorf("got %q, want prefix %q", got, want)
	}
}

// modeOf writes the Diff of a request as the mode --diff names.
func modeOf(diff audit.Diff) string {
	switch {
	case diff.NewOnly:
		return string(diffNew)
	case diff.ChangedOnly:
		return string(diffFiles)
	}
	return string(diffOff)
}

func TestRun_Check(t *testing.T) {
	rejected := workspace(t, map[string]string{"cart/cart.go": cartSource})
	approved := workspace(t, map[string]string{"clean/clean.go": "package clean\n\nfunc Clean() {}\n"})
	incomplete := workspace(t, map[string]string{
		"clean/clean.go":  "package clean\n\nfunc Clean() {}\n",
		"clean/broken.go": "package clean\n\nfunc Broken( {\n",
	})
	both := workspace(t, map[string]string{"cart/cart.go": cartSource, "cart/broken.go": "package cart\n\nfunc Broken( {\n"})

	t.Run("approved exits 0", func(t *testing.T) {
		code, stdout, stderr := execute("check", approved)
		if code != 0 || !strings.HasPrefix(stdout, "APPROVED: 1 artifacts") || stderr != "" {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})

	t.Run("rejected exits 1", func(t *testing.T) {
		code, stdout, _ := execute("check", rejected)
		if code != 1 || !strings.Contains(stdout, "REJECTED: 1 error(s), 0 warning(s), 0 notice(s) across 1 artifact(s)") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("a flag after the path is honoured", func(t *testing.T) {
		code, stdout, _ := execute("check", rejected, "--format=agent")
		if code != 1 || !strings.Contains(stdout, "cart.go:9|error|calisthenics/first-class-collections|") || strings.Contains(stdout, "REJECTED") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("an audit that left a file out exits 2 and says which", func(t *testing.T) {
		code, stdout, stderr := execute("check", incomplete)
		if code != 2 || !strings.HasPrefix(stdout, "INCOMPLETE: 0 violations across 1 artifact(s)") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
		if !strings.Contains(stderr, "broken.go was not inspected") || !strings.Contains(stdout, "1 file(s) could not be inspected") {
			t.Errorf("got stdout %q, stderr %q", stdout, stderr)
		}
	})

	t.Run("violations win over omissions, and both are shown", func(t *testing.T) {
		code, stdout, stderr := execute("check", both)
		if code != 1 || !strings.Contains(stdout, "REJECTED") || !strings.Contains(stdout, "1 file(s) could not be inspected") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
		if !strings.Contains(stderr, "broken.go was not inspected") {
			t.Errorf("got stderr %q", stderr)
		}
	})

	t.Run("the agent format reports an omission on stdout", func(t *testing.T) {
		code, stdout, stderr := execute("check", "--format=agent", incomplete)
		if code != 2 || !strings.Contains(stdout, "broken.go:1|error|audit/incomplete|not inspected: ") || stderr != "" {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})

	t.Run("usage and audit errors exit 2", func(t *testing.T) {
		for _, args := range [][]string{
			{"check", approved, "--format=json"},
			{"check", approved, rejected},
			{"check", approved, "--axioms=nonsense"},
			{"check", filepath.Join(approved, "missing")},
			{"check", approved, "--diff"},
			{"check", approved, "--axioms=demeter", "--only=demeter"},
			{"check", approved, "--only=nonsense"},
			{"check", approved, "--fail-on=notice"},
			{"check", approved, "--fail-on=never"},
			{"check", approved, "--fail-on=error", "--fail-on-warning"},
			{"check", workspace(t, map[string]string{"docs/README.md": "# no code\n"})},
			{"unknown"},
			{},
		} {
			assertUsageError(t, args)
		}
	})
}

// assertUsageError checks that a command line exits 2 with an error on stderr and nothing on stdout.
func assertUsageError(t *testing.T, arguments []string) {
	t.Helper()
	if code, stdout, stderr := execute(arguments...); code != 2 || stderr == "" || stdout != "" {
		t.Errorf("%v: got code %d, stdout %q, stderr %q", arguments, code, stdout, stderr)
	}
}

// labelSource holds one else, a violation of calisthenics/no-else.
const labelSource = `package ledger

func label(n int) string {
	if n > 9 {
		return "big"
	} else {
		return "small"
	}
}
`

// countSource nests a block in another, a violation of calisthenics/one-level-indentation.
const countSource = `package ledger

func count(rows []int) int {
	total := 0
	for _, row := range rows {
		if row > 0 {
			total++
		}
	}
	return total
}
`

// gradedCharter keeps first-class-collections an error, and makes no-else a warning and
// one-level-indentation a notice.
const gradedCharter = `axioms:
  calisthenics/no-else:
    severity: warning
  calisthenics/one-level-indentation:
    severity: notice
`

func TestRun_CheckGradesEachViolation(t *testing.T) {
	all := workspace(t, map[string]string{
		"cart/cart.go": cartSource, "ledger/label.go": labelSource, "ledger/count.go": countSource, ".strictly.yaml": gradedCharter,
	})
	lenient := workspace(t, map[string]string{"ledger/label.go": labelSource, "ledger/count.go": countSource, ".strictly.yaml": gradedCharter})

	t.Run("the human format leads each violation with its severity", func(t *testing.T) {
		code, stdout, _ := execute("check", all)
		for _, want := range []string{
			"[error] [calisthenics/first-class-collections] " + filepath.Join(all, "cart", "cart.go") + ":9:",
			"[notice] [calisthenics/one-level-indentation] " + filepath.Join(all, "ledger", "count.go") + ":6:",
			"[warning] [calisthenics/no-else] " + filepath.Join(all, "ledger", "label.go") + ":6:",
			"REJECTED: 1 error(s), 1 warning(s), 1 notice(s) across 3 artifact(s)",
		} {
			assertPrinted(t, stdout, want)
		}
		if code != 1 {
			t.Errorf("got code %d, want an error to reject", code)
		}
	})

	t.Run("the agent format carries the severity after the location", func(t *testing.T) {
		code, stdout, _ := execute("check", all, "--format=agent")
		want := filepath.Join(all, "cart", "cart.go") + ":9|error|calisthenics/first-class-collections|"
		if code != 1 || !strings.Contains(stdout, want) ||
			!strings.Contains(stdout, "count.go:6|notice|calisthenics/one-level-indentation|") ||
			!strings.Contains(stdout, "label.go:6|warning|calisthenics/no-else|") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("warnings and notices approve by default, and say so", func(t *testing.T) {
		code, stdout, _ := execute("check", lenient)
		if code != 0 || !strings.Contains(stdout, "APPROVED: 2 artifacts inspected in ") ||
			!strings.Contains(stdout, " with 0 error(s), 1 warning(s), 1 notice(s).") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("a warning rejects with --fail-on=warning, a notice never does", func(t *testing.T) {
		code, stdout, _ := execute("check", lenient, "--fail-on=warning")
		if code != 1 || !strings.Contains(stdout, "REJECTED: 0 error(s), 1 warning(s), 1 notice(s) across 2 artifact(s)") {
			t.Errorf("got code %d, stdout %q", code, stdout)
		}
		code, stdout, _ = execute("check", lenient, "--fail-on=warning", "--only=calisthenics/one-level-indentation")
		if code != 0 || !strings.Contains(stdout, " with 0 error(s), 0 warning(s), 1 notice(s).") {
			t.Errorf("notice only: got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("--fail-on-warning is --fail-on=warning", func(t *testing.T) {
		for _, args := range [][]string{{"--fail-on-warning"}, {"--fail-on=warning", "--fail-on-warning"}} {
			assertRejectsTheWarning(t, lenient, args)
		}
		code, stdout, _ := execute("check", lenient, "--fail-on-warning", "--only=calisthenics/one-level-indentation")
		if code != 0 || !strings.Contains(stdout, " with 0 error(s), 0 warning(s), 1 notice(s).") {
			t.Errorf("notice only: got code %d, stdout %q", code, stdout)
		}
	})

	t.Run("--fail-on-warning contradicts --fail-on=error", func(t *testing.T) {
		code, stdout, stderr := execute("check", lenient, "--fail-on-warning", "--fail-on=error")
		if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "usage error: --fail-on-warning and --fail-on=error ") {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
}

// assertPrinted checks that stdout holds want.
func assertPrinted(t *testing.T, stdout, want string) {
	t.Helper()
	if !strings.Contains(stdout, want) {
		t.Errorf("stdout lacks %q:\n%s", want, stdout)
	}
}

// assertRejectsTheWarning checks that the audit of lenient with flags rejects its one
// warning.
func assertRejectsTheWarning(t *testing.T, lenient string, flags []string) {
	t.Helper()
	code, stdout, _ := execute(append([]string{"check", lenient}, flags...)...)
	if code != 1 || !strings.Contains(stdout, "REJECTED: 0 error(s), 1 warning(s), 1 notice(s) across 2 artifact(s)") {
		t.Errorf("%v: got code %d, stdout %q", flags, code, stdout)
	}
}

const transferSource = "package ledger\n\nfunc Transfer(from, to string) {}\n"

const transitionCharter = `axioms:
  calisthenics/wrap-primitives:
    enabled: true
    severity: warning
`

func TestRun_CheckGradesWrapPrimitivesAsWarnings(t *testing.T) {
	root := workspace(t, map[string]string{"ledger/transfer.go": transferSource, ".strictly.yaml": transitionCharter})
	transfer := filepath.Join(root, "ledger", "transfer.go") + ":3:"

	t.Run("WRAP-04 the transition setup reports both parameters as warnings and approves", func(t *testing.T) {
		code, stdout, _ := execute("check", root)
		if code != 0 {
			t.Errorf("got code %d, want 0: warnings approve without --fail-on\n%s", code, stdout)
		}
		if got := strings.Count(stdout, "[warning] [calisthenics/wrap-primitives] "+transfer); got != 2 {
			t.Errorf("got %d wrap-primitives warnings at Transfer, want 2:\n%s", got, stdout)
		}
		if !strings.Contains(stdout, " with 0 error(s), 2 warning(s), 0 notice(s).") {
			t.Errorf("stdout lacks the two warnings in the summary:\n%s", stdout)
		}
	})

	t.Run("WRAP-05 the transition setup rejects with --fail-on=warning", func(t *testing.T) {
		code, stdout, _ := execute("check", root, "--fail-on=warning")
		if code != 1 || !strings.Contains(stdout, "REJECTED: 0 error(s), 2 warning(s), 0 notice(s)") {
			t.Errorf("got code %d, want 1 with the two warnings:\n%s", code, stdout)
		}
	})
}

// chainedLabelSource holds an else and a chain three hops deep through the interfaces of walkerSource.
const chainedLabelSource = `package cart

func label(a Walker, size int) string {
	a.B().C().D()
	if size > 9 {
		return "big"
	} else {
		return "small"
	}
}
`

const walkerSource = `package cart

type Walker interface{ B() Bee }
type Bee interface{ C() Sea }
type Sea interface{ D() }
`

// splitTestsCharter has no-else judge test files and train-wreck leave them out.
const splitTestsCharter = `axioms:
  calisthenics/no-else:
    tests: true
  demeter/train-wreck:
    tests: false
`

// errorsIn renders each error the agent format printed as "path:line axiom", with the path
// relative to root.
func errorsIn(root, stdout string) []string {
	var reported []string
	for line := range strings.SplitSeq(strings.TrimSpace(stdout), "\n") {
		location, axiom, _ := strings.Cut(strings.TrimPrefix(line, root+string(filepath.Separator)), "|error|")
		name, _, _ := strings.Cut(axiom, "|")
		reported = append(reported, filepath.ToSlash(location)+" "+name)
	}
	return reported
}

func TestRun_CheckJudgesTestFilesPerAxiom(t *testing.T) {
	root := workspace(t, map[string]string{
		"cart/cart.go":      chainedLabelSource,
		"cart/cart_test.go": chainedLabelSource,
		"cart/walker.go":    walkerSource,
		".strictly.yaml":    splitTestsCharter,
	})

	t.Run("TEST-06 no-else judges the test file and train-wreck leaves it out", func(t *testing.T) {
		code, stdout, stderr := execute("check", root, "--format=agent")
		reported := errorsIn(root, stdout)
		want := []string{
			"cart/cart.go:4 demeter/train-wreck",
			"cart/cart.go:7 calisthenics/no-else",
			"cart/cart_test.go:7 calisthenics/no-else",
		}
		if code != 1 || stderr != "" || strings.Join(reported, "\n") != strings.Join(want, "\n") {
			t.Errorf("got code %d, stderr %q, violations:\n%s\nwant code 1 and:\n%s",
				code, stderr, strings.Join(reported, "\n"), strings.Join(want, "\n"))
		}
	})
}

func TestRun_CheckRejectsTestsThatIsNotABoolean(t *testing.T) {
	for written, reported := range map[string]string{
		"maybe":  "!!str `maybe`",
		"1":      "!!int `1`",
		`"true"`: "!!str `true`",
		"[true]": "!!seq",
	} {
		t.Run("TEST-08 tests: "+written+" under an axiom exits 2 with the YAML error", func(t *testing.T) {
			assertRejectsTests(t, written, reported)
		})
	}
}

// assertRejectsTests writes tests under train-wreck, on the second line of its entry, beside a
// source file that breaks train-wreck, and checks that the audit judges nothing and exits 2.
func assertRejectsTests(t *testing.T, written, reported string) {
	t.Helper()
	root := workspace(t, map[string]string{
		"cart/cart.go":   chainedLabelSource,
		"cart/walker.go": walkerSource,
		".strictly.yaml": "axioms:\n  demeter/train-wreck:\n    max_depth: 2\n    tests: " + written + "\n",
	})
	want := "audit error: " + filepath.Join(root, ".strictly.yaml") + ": axiom demeter/train-wreck: yaml: unmarshal errors:\n" +
		"  line 2: cannot unmarshal " + reported + " into bool\n"
	code, stdout, stderr := execute("check", root)
	if code != 2 || stdout != "" || stderr != want {
		t.Errorf("got code %d, stdout %q, stderr %q; want code 2, no stdout, stderr %q", code, stdout, stderr, want)
	}
}

func TestRun_CheckGradesTestFilesAsProduction(t *testing.T) {
	root := workspace(t, map[string]string{
		"ledger/clean.go":      "package ledger\n\nfunc Clean() {}\n",
		"ledger/label_test.go": labelSource,
		".strictly.yaml":       "axioms:\n  calisthenics/no-else:\n    severity: warning\n    tests: true\n",
	})
	warned := "[warning] [calisthenics/no-else] " + filepath.Join(root, "ledger", "label_test.go") + ":6:"

	t.Run("TEST-07 an else in a test file prints as a warning and approves without --fail-on", func(t *testing.T) {
		code, stdout, _ := execute("check", root)
		if code != 0 || !strings.Contains(stdout, warned) || !strings.Contains(stdout, " with 0 error(s), 1 warning(s), 0 notice(s).") {
			t.Errorf("got code %d, stdout %q; want 0 with the warning at the test file", code, stdout)
		}
	})

	t.Run("TEST-07 an else in a test file rejects with --fail-on=warning", func(t *testing.T) {
		code, stdout, _ := execute("check", root, "--fail-on=warning")
		if code != 1 || !strings.Contains(stdout, warned) || !strings.Contains(stdout, "REJECTED: 0 error(s), 1 warning(s), 0 notice(s)") {
			t.Errorf("got code %d, stdout %q; want 1 with the warning at the test file", code, stdout)
		}
	})
}

// leftOutHint is what the audit says it looked for when it reads no test file.
const leftOutHint = "no Go file found (test files are left out unless `tests: true` is set in .strictly.yaml, at the top or under an axiom)"

// enforcedLeaveTestsOut sets tests: false on each axiom enforced by default, under the top tests: true.
const enforcedLeaveTestsOut = `tests: true
axioms:
  demeter/train-wreck:
    tests: false
  calisthenics/one-level-indentation:
    tests: false
  calisthenics/first-class-collections:
    tests: false
  calisthenics/no-else:
    tests: false
`

// emptyHanded writes a repository whose targets hold no Go file the audit reads unless it reads
// tests: an empty directory, a directory with no Go file, and a directory with only a test file.
// The .git directory marks the root, where the configuration of every target inside it is found.
func emptyHanded(t *testing.T, config string) string {
	t.Helper()
	root := workspace(t, map[string]string{"docs/README.md": "# no code\n", "onlytests/a_test.go": labelSource, ".strictly.yaml": config})
	for _, directory := range []string{".git", "empty"} {
		makeDirectory(t, filepath.Join(root, directory))
	}
	return root
}

// makeDirectory creates the directory at path and stops the test on a failure.
func makeDirectory(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// assertNothingToInspect checks that the audit of a target refuses it, saying what it looked for,
// and exits 2.
func assertNothingToInspect(t *testing.T, target, sought string) {
	t.Helper()
	want := "audit error: nothing to inspect in " + target + ": " + sought + "\n"
	if code, stdout, stderr := execute("check", target); code != 2 || stdout != "" || stderr != want {
		t.Errorf("got code %d, stdout %q, stderr %q; want code 2 and stderr %q", code, stdout, stderr, want)
	}
}

func TestRun_CheckSaysWhyNothingWasFound(t *testing.T) {
	leftOut := emptyHanded(t, "")
	for _, target := range []string{"empty", "docs", "onlytests", "onlytests/a_test.go", "docs/README.md"} {
		t.Run("TEST-17 "+target+" with no axiom judging tests prints the hint and exits 2", func(t *testing.T) {
			assertNothingToInspect(t, filepath.Join(leftOut, filepath.FromSlash(target)), leftOutHint)
		})
	}

	t.Run("TEST-17 a missing path fails with the error of the file system, before any hint", func(t *testing.T) {
		code, stdout, stderr := execute("check", filepath.Join(leftOut, "missing"))
		if code != 2 || stdout != "" || !strings.Contains(stderr, "no such file or directory") || strings.Contains(stderr, "no Go file found") {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})

	cutOff := emptyHanded(t, enforcedLeaveTestsOut)
	for _, target := range []string{"onlytests", "onlytests/a_test.go"} {
		t.Run("TEST-18 "+target+" under the top tests: true with every enforced axiom at tests: false prints the hint", func(t *testing.T) {
			assertNothingToInspect(t, filepath.Join(cutOff, filepath.FromSlash(target)), leftOutHint)
		})
	}

	judging := emptyHanded(t, "tests: true\n")
	for _, target := range []string{"empty", "docs", "docs/README.md"} {
		t.Run("TEST-22 "+target+" with an axiom judging tests prints no hint", func(t *testing.T) {
			assertNothingToInspect(t, filepath.Join(judging, filepath.FromSlash(target)), "no Go file found")
		})
	}
}

func TestRun_AxiomsAndExplain(t *testing.T) {
	code, listed, _ := execute("axioms")
	if code != 0 || !strings.Contains(listed, "demeter/train-wreck\n") {
		t.Fatalf("got code %d, stdout %q", code, listed)
	}
	if code, stdout, _ := execute("explain", "calisthenics/no-else"); code != 0 || !strings.Contains(stdout, "Don't Use the ELSE Keyword") {
		t.Errorf("got code %d, stdout %q", code, stdout)
	}
	if code, _, stderr := execute("explain", "nonsense"); code != 1 || stderr == "" {
		t.Errorf("got code %d, stderr %q", code, stderr)
	}
	if code, _, stderr := execute("explain"); code != 2 || stderr == "" {
		t.Errorf("got code %d, stderr %q", code, stderr)
	}
}

func TestRun_RefusesSizeLimitsThatAllowNothing(t *testing.T) {
	tests := []struct {
		name    string
		charter string
	}{
		{"SIZE-07 max_lines: 0 is refused and the audit exits 2", "axioms:\n  calisthenics/small-entities:\n    enabled: true\n    max_lines: 0\n"},
		{"SIZE-07 max_files: 0 is refused and the audit exits 2", "axioms:\n  calisthenics/small-entities:\n    enabled: true\n    max_files: 0\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRefusesLimits(t, tt.charter)
		})
	}
}

// assertRefusesLimits checks that the audit of a clean project under charter refuses its limits
// and exits 2.
func assertRefusesLimits(t *testing.T, charter string) {
	t.Helper()
	root := workspace(t, map[string]string{"clean/clean.go": "package clean\n\nfunc Clean() {}\n", ".strictly.yaml": charter})
	code, stdout, stderr := execute("check", root)
	if code != 2 || stdout != "" || !strings.Contains(stderr, "must be at least 1, got 0") {
		t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// unjudgedWarning is what the human format writes to stderr when no axiom is enabled.
const unjudgedWarning = "warning: no axiom is enabled: nothing can be judged\n"

// unjudgedLine is what the agent format writes to stdout about a target when no axiom is enabled.
func unjudgedLine(target string) string {
	return target + ":1|warning|audit/unjudged|no axiom is enabled: nothing can be judged\n"
}

// noAxiomEnabled sets enabled: false on each of the axioms, after the top lines of a configuration.
func noAxiomEnabled(top string) string {
	var config strings.Builder
	config.WriteString(top + "axioms:\n")
	for _, axiom := range catalog.AvailableAxioms() {
		config.WriteString("  " + axiom + ":\n    enabled: false\n")
	}
	return config.String()
}

// disabledProject writes a.go and a_test.go under a configuration, in a directory that is not a
// Git repository.
func disabledProject(t *testing.T, config string) string {
	t.Helper()
	return workspace(t, map[string]string{"a.go": labelSource, "a_test.go": labelSource, ".strictly.yaml": config})
}

// assertStreams checks the exit code and both streams of a command line.
func assertStreams(t *testing.T, arguments []string, wantStdout, wantStderr string) {
	t.Helper()
	if code, stdout, stderr := execute(arguments...); code != 0 || stdout != wantStdout || stderr != wantStderr {
		t.Errorf("%v: got code %d, stdout %q, stderr %q; want code 0, stdout %q, stderr %q", arguments, code, stdout, stderr, wantStdout, wantStderr)
	}
}

func TestRun_CheckWarnsWhenNoAxiomIsEnabled(t *testing.T) {
	root := disabledProject(t, noAxiomEnabled(""))

	t.Run("TEST-23 every axiom disabled, with a.go and a_test.go, prints only the warning to stderr and exits 0", func(t *testing.T) {
		assertStreams(t, []string{"check", root}, "", unjudgedWarning)
		assertStreams(t, []string{"check", root, "--format=human"}, "", unjudgedWarning)
	})

	t.Run("TEST-24 the agent format prints one audit/unjudged line about the target as written", func(t *testing.T) {
		assertStreams(t, []string{"check", root, "--format=agent"}, unjudgedLine(root), "")
	})

	t.Run("TEST-24 the agent format writes . for the target when none is given, and ./ as written", func(t *testing.T) {
		t.Chdir(root)
		assertStreams(t, []string{"check", "--format=agent"}, unjudgedLine("."), "")
		assertStreams(t, []string{"check", ".", "--format=agent"}, unjudgedLine("."), "")
		assertStreams(t, []string{"check", "./", "--format=agent"}, unjudgedLine("./"), "")
	})

	disabled := "  calisthenics/no-else:\n    enabled: false\n"
	configurations := []struct{ name, config string }{
		{"the top tests: true", noAxiomEnabled("tests: true\n")},
		{"the top tests: false", noAxiomEnabled("tests: false\n")},
		{"no tests anywhere", noAxiomEnabled("")},
		{"tests: true under a disabled axiom", strings.Replace(noAxiomEnabled(""), disabled, disabled+"    tests: true\n", 1)},
	}
	for _, tt := range configurations {
		t.Run("TEST-25 "+tt.name+" still prints the warning in both formats", func(t *testing.T) {
			written := disabledProject(t, tt.config)
			assertStreams(t, []string{"check", written}, "", unjudgedWarning)
			assertStreams(t, []string{"check", written, "--format=agent"}, unjudgedLine(written), "")
		})
	}

	for _, diff := range []string{"--diff", "--diff=files", "--diff=new"} {
		t.Run("TEST-26 "+diff+" outside a Git repository warns instead of failing on Git, in both formats", func(t *testing.T) {
			assertStreams(t, []string{"check", root, diff}, "", unjudgedWarning)
			assertStreams(t, []string{"check", root, diff, "--format=agent"}, unjudgedLine(root), "")
		})
	}

	failures := []struct {
		name      string
		config    string
		arguments []string
	}{
		{"TEST-23 an invalid configuration still exits 2", noAxiomEnabled("tests: maybe\n"), nil},
		{"TEST-23 an unknown axiom still exits 2", noAxiomEnabled(""), []string{"--only=calisthenics/no-such-axiom"}},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			assertAuditError(t, tt.config, tt.arguments)
		})
	}
}

// assertAuditError checks that the audit of a project under config, with the flags extra, exits
// 2 with an audit error.
func assertAuditError(t *testing.T, config string, extra []string) {
	t.Helper()
	arguments := append([]string{"check", disabledProject(t, config)}, extra...)
	if code, stdout, stderr := execute(arguments...); code != 2 || stdout != "" || !strings.HasPrefix(stderr, "audit error: ") {
		t.Errorf("got code %d, stdout %q, stderr %q; want code 2 and an audit error", code, stdout, stderr)
	}
}
