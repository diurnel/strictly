package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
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
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func execute(args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = run(args, &out, &errs)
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
			asked, err := parseCheck(tt.args)
			scope := asked.scope
			got := fmt.Sprintf("%s %v %s %v %s %s %s", scope.TargetPath, scope.Axioms.Enabled, asked.format, scope.Axioms.Only, modeOf(scope.Diff), scope.Diff.Since, scope.FailOn)
			if err != nil {
				got = "error: " + err.Error()
			}
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("got %q, want prefix %q", got, tt.want)
			}
		})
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
			if code, stdout, stderr := execute(args...); code != 2 || stderr == "" || stdout != "" {
				t.Errorf("%v: got code %d, stdout %q, stderr %q", args, code, stdout, stderr)
			}
		}
	})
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
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout lacks %q:\n%s", want, stdout)
			}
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
			code, stdout, _ := execute(append([]string{"check", lenient}, args...)...)
			if code != 1 || !strings.Contains(stdout, "REJECTED: 0 error(s), 1 warning(s), 1 notice(s) across 2 artifact(s)") {
				t.Errorf("%v: got code %d, stdout %q", args, code, stdout)
			}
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
			root := workspace(t, map[string]string{"clean/clean.go": "package clean\n\nfunc Clean() {}\n", ".strictly.yaml": tt.charter})
			code, stdout, stderr := execute("check", root)
			if code != 2 || stdout != "" || !strings.Contains(stderr, "must be at least 1, got 0") {
				t.Errorf("got code %d, stdout %q, stderr %q", code, stdout, stderr)
			}
		})
	}
}
