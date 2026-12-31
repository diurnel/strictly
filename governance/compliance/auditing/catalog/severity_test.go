package catalog

import (
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

func TestSeverityDeclaredIn(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string // the severity, or "error: <fragment>"
	}{
		{"error", "---\nid: a/b\ndefault_severity: error\n---\n", "error"},
		{"warning with a comment", "---\nid: a/b\ndefault_severity: warning # error | warning | notice\n---\n", "warning"},
		{"notice", "---\ndefault_severity: notice\nid: a/b\n---\n", "notice"},
		{"a level that does not exist", "---\nid: a/b\ndefault_severity: info\n---\n", `error: unknown severity "info" (want error, warning or notice)`},
		{"no severity", "---\nid: a/b\n---\n", "error: no default_severity"},
		{"a severity outside the frontmatter", "---\nid: a/b\n---\ndefault_severity: error\n", "error: no default_severity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertSeverityDeclared(t, tt.doc, tt.want)
		})
	}
}

// assertSeverityDeclared checks that the severity doc declares, or its error, renders with the
// prefix want, and that an error comes with the strictest severity.
func assertSeverityDeclared(t *testing.T, doc, want string) {
	t.Helper()
	severity, err := severityDeclaredIn(doc)
	got := severity.String()
	if err != nil {
		got = "error: " + err.Error()
	}
	if !strings.HasPrefix(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if err != nil && severity != verdict.Error {
		t.Errorf("got %v with an error, want the strictest severity", severity)
	}
}
