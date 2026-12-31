package verdict_test

import (
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

func TestParseSeverity(t *testing.T) {
	for written, want := range map[string]verdict.Severity{"error": verdict.Error, "warning": verdict.Warning, "notice": verdict.Notice} {
		assertParsesSeverity(t, written, want)
	}
	for _, written := range []string{"", "info", "Error", "fatal"} {
		assertRefusesSeverity(t, written)
	}
}

// assertParsesSeverity checks that written parses as want, and that want prints as written.
func assertParsesSeverity(t *testing.T, written string, want verdict.Severity) {
	t.Helper()
	got, err := verdict.ParseSeverity(written)
	if err != nil || got != want || got.String() != written {
		t.Errorf("%q: got %v (%q), %v; want %v", written, got, got.String(), err, want)
	}
}

// assertRefusesSeverity checks that written is refused with an error that names the valid
// severities.
func assertRefusesSeverity(t *testing.T, written string) {
	t.Helper()
	_, err := verdict.ParseSeverity(written)
	if err == nil || !strings.Contains(err.Error(), "error, warning or notice") {
		t.Errorf("%q: got error %v, want one that names the valid severities", written, err)
	}
}

func TestSeverity_ZeroIsError(t *testing.T) {
	var unset verdict.Severity
	if unset != verdict.Error {
		t.Errorf("got %v, want a Violation or threshold left unset to be an error", unset)
	}
}

func at(severity verdict.Severity) verdict.Violation {
	return verdict.Violation{Axiom: "calisthenics/no-else", Severity: severity, At: verdict.Location{Path: "a.go", Line: 1, Column: 1}}
}

func TestVerdict_RejectsAtOrAboveTheThreshold(t *testing.T) {
	tests := []struct {
		name      string
		found     []verdict.Violation
		threshold verdict.Severity
		rejected  bool
	}{
		{"nothing found", nil, verdict.Error, false},
		{"an error", []verdict.Violation{at(verdict.Error)}, verdict.Error, true},
		{"a warning under the default threshold", []verdict.Violation{at(verdict.Warning)}, verdict.Error, false},
		{"a warning when warnings fail", []verdict.Violation{at(verdict.Warning)}, verdict.Warning, true},
		{"an error when warnings fail", []verdict.Violation{at(verdict.Error)}, verdict.Warning, true},
		{"a notice when warnings fail", []verdict.Violation{at(verdict.Notice)}, verdict.Warning, false},
		{"a notice and a warning", []verdict.Violation{at(verdict.Notice), at(verdict.Warning)}, verdict.Error, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertJudgment(t, tt.found, tt.threshold, tt.rejected)
		})
	}
}

// assertJudgment checks that what was found, failing at threshold, is rejected exactly when
// rejected is true, and that every violation is counted.
func assertJudgment(t *testing.T, found []verdict.Violation, threshold verdict.Severity, rejected bool) {
	t.Helper()
	judgment := verdict.Issue(1, found, nil).FailingAt(threshold)
	if judgment.IsRejected() != rejected || judgment.IsApproved() == rejected {
		t.Errorf("got rejected %v, approved %v; want rejected %v", judgment.IsRejected(), judgment.IsApproved(), rejected)
	}
	if judgment.ViolationCount() != len(found) {
		t.Errorf("got %d violations, want every one reported whatever its severity", judgment.ViolationCount())
	}
}

func TestVerdict_RetainingKeepsTheThreshold(t *testing.T) {
	judgment := verdict.Issue(1, nil, nil).FailingAt(verdict.Warning).Retaining([]verdict.Violation{at(verdict.Warning)})
	if !judgment.IsRejected() {
		t.Error("a narrower question asked of the same audit must fail at the same threshold")
	}
}

func TestVerdict_Summary(t *testing.T) {
	omitted := []verdict.Omission{{Path: "broken.go", Reason: "syntax"}}
	tests := []struct {
		name      string
		found     []verdict.Violation
		omitted   []verdict.Omission
		threshold verdict.Severity
		want      string
	}{
		{"nothing at all", nil, nil, verdict.Error, "APPROVED: 3 artifacts inspected in 2ms with 0 violations."},
		{
			"approved with findings",
			[]verdict.Violation{at(verdict.Warning), at(verdict.Notice), at(verdict.Notice)},
			nil, verdict.Error,
			"APPROVED: 3 artifacts inspected in 2ms with 0 error(s), 1 warning(s), 2 notice(s).",
		},
		{
			"rejected",
			[]verdict.Violation{at(verdict.Error), at(verdict.Error), at(verdict.Warning)},
			nil, verdict.Error,
			"\nREJECTED: 2 error(s), 1 warning(s), 0 notice(s) across 3 artifact(s) in 2ms.",
		},
		{
			"rejected by a warning",
			[]verdict.Violation{at(verdict.Warning)},
			nil, verdict.Warning,
			"\nREJECTED: 0 error(s), 1 warning(s), 0 notice(s) across 3 artifact(s) in 2ms.",
		},
		{
			"rejected and incomplete",
			[]verdict.Violation{at(verdict.Error)},
			omitted, verdict.Error,
			"\nREJECTED: 1 error(s), 0 warning(s), 0 notice(s) across 3 artifact(s) in 2ms. 1 file(s) could not be inspected.",
		},
		{
			"incomplete with nothing found", nil, omitted, verdict.Error,
			"INCOMPLETE: 0 violations across 3 artifact(s) in 2ms. 1 file(s) could not be inspected.",
		},
		{
			"incomplete with findings that do not reject",
			[]verdict.Violation{at(verdict.Notice)},
			omitted, verdict.Error,
			"INCOMPLETE: 0 error(s), 0 warning(s), 1 notice(s) across 3 artifact(s) in 2ms. 1 file(s) could not be inspected.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertSummary(t, verdict.Issue(3, tt.found, tt.omitted).FailingAt(tt.threshold), tt.want)
		})
	}
}

// assertSummary checks that the summary of judgment, over 2ms, reads want.
func assertSummary(t *testing.T, judgment verdict.Verdict, want string) {
	t.Helper()
	if got := judgment.Summary(2_000_000); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
