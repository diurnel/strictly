package audit_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diurnel/strictly/governance/compliance/auditing/audit"
	"github.com/diurnel/strictly/governance/compliance/auditing/verdict"
)

// git runs a Git command in the repository of a test and fails the test when it cannot.
func git(t *testing.T, root string, arguments ...string) {
	t.Helper()
	identity := []string{"-C", root, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}
	if out, err := exec.Command("git", append(identity, arguments...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", arguments, err, out)
	}
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConduct_JudgesOnlyWhatChangedSinceTheLastCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := project(t, map[string]string{
		"go.mod":            goMod,
		"cart/cart.go":      cartSource,
		"ledger/ledger.go":  ledgerSource,
		"vendor/lib/lib.go": "package lib\n",
	})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "start")
	changed := func(target string) ([]string, verdict.Verdict) {
		judgment, err := audit.Conduct(audit.Scope{TargetPath: filepath.Join(root, target), Diff: audit.Diff{ChangedOnly: true}})
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		rendered := make([]string, 0, judgment.ViolationCount())
		for _, v := range judgment.Violations() {
			rel, _ := filepath.Rel(root, v.At.Path)
			rendered = append(rendered, filepath.ToSlash(rel))
		}
		return rendered, judgment
	}

	t.Run("nothing changed is an approval of nothing", func(t *testing.T) {
		if found, judgment := changed(""); len(found) != 0 || !inspects(judgment, 0) {
			t.Errorf("got %v and %q, want nothing judged", found, judgment.Summary(0))
		}
	})

	write(t, root, "ledger/ledger.go", ledgerSource+"\nfunc (l *Ledger) Wipe() { clear(l.entries) }\n")
	write(t, root, "ledger/fresh.go", cartSource[:0]+"package ledger\n\ntype Pile struct {\n\tname string\n\trows []int\n}\n\nfunc (p *Pile) Add(n int) { p.rows = append(p.rows, n) }\n")
	write(t, root, "vendor/lib/lib.go", "package lib\n\ntype L struct {\n\ta string\n\tb []int\n}\n\nfunc (l *L) Add() { l.b = append(l.b, 1) }\n")
	write(t, root, "notes.md", "changed too\n")
	git(t, root, "add", "ledger/ledger.go")

	t.Run("staged and untracked files are judged, untouched and vendored ones are not", func(t *testing.T) {
		found, judgment := changed("")
		if strings.Join(found, " ") != "ledger/fresh.go ledger/ledger.go" || !inspects(judgment, 2) {
			t.Errorf("got %v and %q, want the two changed files of the project", found, judgment.Summary(0))
		}
	})

	t.Run("a target narrows the changed files", func(t *testing.T) {
		if found, judgment := changed("cart"); len(found) != 0 || !inspects(judgment, 0) {
			t.Errorf("cart: got %v and %q, want nothing", found, judgment.Summary(0))
		}
		if found, _ := changed("ledger/fresh.go"); strings.Join(found, " ") != "ledger/fresh.go" {
			t.Errorf("one file: got %v, want only that file", found)
		}
	})

	rendered := func(scope audit.Scope) string {
		scope.TargetPath = filepath.Join(root, scope.TargetPath)
		judgment, err := audit.Conduct(scope)
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		lines := make([]string, 0, judgment.ViolationCount())
		for _, v := range judgment.Violations() {
			rel, _ := filepath.Rel(root, v.At.Path)
			lines = append(lines, fmt.Sprintf("%s:%d", filepath.ToSlash(rel), v.At.Line))
		}
		return strings.Join(lines, " ")
	}
	const pile = "package ledger\n\ntype Pile struct {\n\tname string\n\trows []int\n}\n\nfunc (p *Pile) Add(n int) { p.rows = append(p.rows, n) }\n"

	t.Run("only the violations the change brought are reported, old ones are not", func(t *testing.T) {
		if got := rendered(audit.Scope{}); got != "cart/cart.go:11 ledger/fresh.go:8 ledger/ledger.go:14" {
			t.Errorf("everything: got %q", got)
		}
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "ledger/fresh.go:8 ledger/ledger.go:14" {
			t.Errorf("new only: got %q, want the old violation of cart left out", got)
		}
		if got := rendered(audit.Scope{TargetPath: "ledger/fresh.go", Diff: audit.Diff{NewOnly: true}}); got != "ledger/fresh.go:8" {
			t.Errorf("new only, one file: got %q", got)
		}
	})

	t.Run("a violation that only moved is old, and the same violation in another declaration is new", func(t *testing.T) {
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "more")
		moved := strings.Replace(pile, "func (p *Pile) Add", "func (p *Pile) Size() int { return len(p.rows) }\n\nfunc (p *Pile) Add", 1)
		write(t, root, "ledger/fresh.go", moved)
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "" {
			t.Errorf("code added above an old violation: got %q, want nothing new", got)
		}
		write(t, root, "ledger/fresh.go", moved+"\nfunc (p *Pile) Push(n int) { p.rows = append(p.rows, n) }\n")
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "ledger/fresh.go:12" {
			t.Errorf("another function does the same: got %q, want only the new one", got)
		}
	})

	t.Run("a violation is found in a file that did not change when its cause is in another", func(t *testing.T) {
		write(t, root, "ledger/fresh.go", pile+"\nfunc (p *Pile) Tidy() int { return arrange(p.rows) }\n")
		write(t, root, "ledger/arrange.go", "package ledger\n\nfunc arrange(rows []int) int { return len(rows) }\n")
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "tidy")
		write(t, root, "ledger/arrange.go", "package ledger\n\nfunc arrange(rows []int) int {\n\tclear(rows)\n\treturn 0\n}\n")
		if got := rendered(audit.Scope{Diff: audit.Diff{ChangedOnly: true}}); got != "" {
			t.Errorf("changed files only: got %q, want the unchanged caller left unjudged", got)
		}
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "ledger/fresh.go:10" {
			t.Errorf("new only: got %q, want the caller that now hands its collection to a function that changes it", got)
		}
	})

	t.Run("changes are counted from where the branch left another commit", func(t *testing.T) {
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "arranged")
		git(t, root, "branch", "trunk", "HEAD~2")
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "" {
			t.Errorf("since the last commit: got %q, want nothing", got)
		}
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true, Since: "trunk"}}); got != "ledger/fresh.go:10" {
			t.Errorf("new since trunk: got %q, want what the two commits brought", got)
		}
		if got := rendered(audit.Scope{Diff: audit.Diff{ChangedOnly: true, Since: "trunk"}}); got != "ledger/fresh.go:8 ledger/fresh.go:10" {
			t.Errorf("changed files since trunk: got %q, want the files the two commits changed, whole", got)
		}
		_, err := audit.Conduct(audit.Scope{TargetPath: root, Diff: audit.Diff{NewOnly: true, Since: "no-such-branch"}})
		if err == nil || !strings.Contains(err.Error(), "--diff needs a Git repository and a commit to compare with") {
			t.Errorf("got error %v, want the audit to refuse an unknown commit", err)
		}
	})

	t.Run("when one declaration has one more of the same violation, every one of them is reported", func(t *testing.T) {
		const label = "package ledger\n\nfunc label(n int) string {\n\tif n > 9 {\n\t\treturn \"big\"\n\t} else {\n\t\treturn \"small\"\n\t}\n}\n"
		write(t, root, "ledger/label.go", label)
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "label")
		guarded := strings.Replace(label, "\tif n > 9", "\tif n < 0 {\n\t\treturn \"refund\"\n\t} else {\n\t\tn = -n\n\t}\n\tif n > 9", 1)
		write(t, root, "ledger/label.go", guarded)
		if got := rendered(audit.Scope{Diff: audit.Diff{NewOnly: true}}); got != "ledger/label.go:6 ledger/label.go:11" {
			t.Errorf("got %q, want both else, since nothing tells the new one from the old", got)
		}
	})

	t.Run("outside a repository the audit cannot tell what changed", func(t *testing.T) {
		bare := project(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource})
		_, err := audit.Conduct(audit.Scope{TargetPath: bare, Diff: audit.Diff{ChangedOnly: true}})
		if err == nil || !strings.Contains(err.Error(), "--diff needs a Git repository") {
			t.Errorf("got error %v, want the audit to refuse", err)
		}
	})
}

func TestConduct_FollowsRenamesWhenJudgingNewViolations(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := project(t, map[string]string{
		"go.mod":           goMod,
		"cart/cart.go":     cartSource,
		"cart/labels.go":   "package cart\n\nfunc label(n int) string {\n\tif n > 0 {\n\t\treturn \"paid\"\n\t} else {\n\t\treturn \"free\"\n\t}\n}\n",
		"orders/README.md": "orders",
	})
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "start")
	git(t, root, "config", "diff.renames", "false")

	judge := func(target string) []verdict.Violation {
		t.Helper()
		judgment, err := audit.Conduct(audit.Scope{
			TargetPath: filepath.Join(root, target),
			Diff:       audit.Diff{NewOnly: true, Since: "HEAD~1"},
		})
		if err != nil {
			t.Fatalf("unexpected audit error: %v", err)
		}
		return judgment.Violations()
	}
	git(t, root, "mv", "cart/cart.go", "cart/basket.go")
	git(t, root, "commit", "-qm", "rename the file")
	if got := judge(""); len(got) != 0 {
		t.Errorf("file renamed: got %v, want nothing new", got)
	}

	git(t, root, "mv", "cart", "shop")
	git(t, root, "commit", "-qm", "rename the directory")
	for _, target := range []string{"", "shop"} {
		assertNothingNewIn(t, judge(target), target)
	}

	git(t, root, "mv", "shop/basket.go", "orders/shopping cart.go")
	git(t, root, "commit", "-qm", "move the file")
	if got := judge(""); len(got) != 0 {
		t.Errorf("file moved: got %v, want nothing new", got)
	}

	write(t, root, "orders/shopping cart.go", cartSource+"\nfunc (c *Cart) Clear() { clear(c.Items) }\n")
	if got := judge(""); len(got) != 1 || !strings.Contains(got[0].Guidance, "Clear") {
		t.Errorf("file moved and edited: got %v, want only the new violation in Clear", got)
	}
}

// newSince audits a target of a repository and reports only the Violations brought since a commit.
// assertNothingNewIn checks that the audit of target, after the directory was renamed, found
// nothing new.
func assertNothingNewIn(t *testing.T, got []verdict.Violation, target string) {
	t.Helper()
	if len(got) != 0 {
		t.Errorf("directory renamed, target %q: got %v, want nothing new", target, got)
	}
}

func newSince(t *testing.T, root, target, since string) []verdict.Violation {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{
		TargetPath: filepath.Join(root, target),
		Diff:       audit.Diff{NewOnly: true, Since: since},
	})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	return judgment.Violations()
}

// committed starts a repository with the files of a project in one commit. Git is told not to
// detect renames by default, so the audit must ask for them itself.
func committed(t *testing.T, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := project(t, files)
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "start")
	git(t, root, "config", "diff.renames", "false")
	return root
}

// committedCart starts a repository with the cart package in one commit.
func committedCart(t *testing.T) string {
	t.Helper()
	return committed(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "README.md": "shop"})
}

// cleared is the cart with one more Violation, in a Clear method.
const cleared = cartSource + "\nfunc (c *Cart) Clear() { clear(c.Items) }\n"

// labels holds an old Violation, an else, in a package named cart.
const labels = "package cart\n\nfunc label(n int) string {\n\tif n > 0 {\n\t\treturn \"paid\"\n\t} else {\n\t\treturn \"free\"\n\t}\n}\n"

// onlyClear reports whether the Violations are the one a Clear method brings to the cart.
func onlyClear(found []verdict.Violation) bool {
	return len(found) == 1 && strings.Contains(found[0].Guidance, "Clear")
}

// mkdir creates a directory of a repository, with its parents.
func mkdir(t *testing.T, root, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(name)), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestConduct_FollowsASingleFileTargetThatWasRenamed(t *testing.T) {
	root := committedCart(t)
	git(t, root, "mv", "cart/cart.go", "cart/basket.go")
	git(t, root, "commit", "-qm", "rename the file")

	if got := newSince(t, root, "cart/basket.go", "HEAD~1"); len(got) != 0 {
		t.Errorf("renamed file as the target: got %v, want nothing new", got)
	}
	write(t, root, "cart/basket.go", cleared)
	if got := newSince(t, root, "cart/basket.go", "HEAD~1"); !onlyClear(got) {
		t.Errorf("renamed file as the target, edited: got %v, want only the new violation in Clear", got)
	}
}

func TestConduct_FollowsAFileMovedIntoADirectoryTargetFromASibling(t *testing.T) {
	root := committed(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "shop/labels.go": labels})
	git(t, root, "mv", "cart/cart.go", "shop/cart.go")
	git(t, root, "commit", "-qm", "move the file")

	if got := newSince(t, root, "shop", "HEAD~1"); len(got) != 0 {
		t.Errorf("file moved in from a sibling: got %v, want nothing new", got)
	}
	write(t, root, "shop/cart.go", cleared)
	if got := newSince(t, root, "shop", "HEAD~1"); !onlyClear(got) {
		t.Errorf("file moved in from a sibling, edited: got %v, want only the new violation in Clear", got)
	}
}

func TestConduct_KeepsTheBaselineOfATargetInASkippedDirectory(t *testing.T) {
	root := committed(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "_tools/gen/labels.go": labels})
	git(t, root, "mv", "cart/cart.go", "_tools/gen/cart.go")
	git(t, root, "commit", "-qm", "move the file")

	// An audit of the repository skips _tools: the target keeps the old else of its own file
	// only when it is audited itself.
	if got := newSince(t, root, "_tools/gen", "HEAD~1"); len(got) != 0 {
		t.Errorf("file moved into a skipped directory: got %v, want nothing new", got)
	}
	write(t, root, "_tools/gen/cart.go", cleared)
	if got := newSince(t, root, "_tools/gen", "HEAD~1"); !onlyClear(got) {
		t.Errorf("file moved into a skipped directory, edited: got %v, want only the new violation in Clear", got)
	}
}

func TestConduct_FollowsAFileRenamedTwiceSinceAnOlderCommit(t *testing.T) {
	root := committedCart(t)
	git(t, root, "mv", "cart/cart.go", "cart/basket.go")
	git(t, root, "commit", "-qm", "rename the file")
	write(t, root, "README.md", "the shop")
	git(t, root, "commit", "-qam", "describe the shop")
	mkdir(t, root, "shop")
	git(t, root, "mv", "cart/basket.go", "shop/basket.go")
	git(t, root, "commit", "-qm", "move the file")

	for _, target := range []string{"", "shop"} {
		assertNothingNewSince(t, root, target, "HEAD~3", "renamed twice")
	}
	write(t, root, "shop/basket.go", cleared)
	for _, target := range []string{"", "shop"} {
		assertOnlyClearSince(t, root, target, "HEAD~3", "renamed twice and edited")
	}
}

// assertNothingNewSince checks that the audit of target finds nothing new since a commit, after
// the change done.
func assertNothingNewSince(t *testing.T, root, target, since, done string) {
	t.Helper()
	if got := newSince(t, root, target, since); len(got) != 0 {
		t.Errorf("%s, target %q: got %v, want nothing new", done, target, got)
	}
}

// assertOnlyClearSince checks that the audit of target finds only the new violation in Clear since
// a commit, after the change done.
func assertOnlyClearSince(t *testing.T, root, target, since, done string) {
	t.Helper()
	if got := newSince(t, root, target, since); !onlyClear(got) {
		t.Errorf("%s, target %q: got %v, want only the new violation in Clear", done, target, got)
	}
}

// keepsNames reports whether the file system lists a file by the name it was written with. HFS+
// stores non-ASCII names decomposed, while Git prints them composed.
func keepsNames(t *testing.T, name string) bool {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, name, "")
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) == 1 && entries[0].Name() == name
}

func TestConduct_FollowsARenameToANonASCIIName(t *testing.T) {
	if !keepsNames(t, "café.go") {
		t.Skip("the file system rewrites non-ASCII names, so they differ from the ones Git prints")
	}
	root := committedCart(t)
	mkdir(t, root, "shop")
	git(t, root, "mv", "cart/cart.go", "shop/café.go")
	git(t, root, "commit", "-qm", "rename the file")

	for _, target := range []string{"", "shop", "shop/café.go"} {
		assertNothingNewSince(t, root, target, "HEAD~1", "renamed to a non-ASCII name")
	}
	write(t, root, "shop/café.go", cleared)
	for _, target := range []string{"", "shop", "shop/café.go"} {
		assertOnlyClearSince(t, root, target, "HEAD~1", "renamed to a non-ASCII name and edited")
	}
}

func TestConduct_LeavesOutAGeneratedFileMovedIntoTheTarget(t *testing.T) {
	const generated = "// Code generated by stringer; DO NOT EDIT.\n\npackage cart\n\nfunc tag(n int) string {\n\tif n > 0 {\n\t\treturn \"paid\"\n\t} else {\n\t\treturn \"free\"\n\t}\n}\n"
	root := committed(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, "gen/tags.go": generated})
	git(t, root, "mv", "gen/tags.go", "cart/tags.go")
	git(t, root, "commit", "-qm", "move the generated file")

	if got := newSince(t, root, "cart", "HEAD~1"); len(got) != 0 {
		t.Errorf("generated file moved in: got %v, want nothing new", got)
	}
	write(t, root, "cart/cart.go", cleared)
	if got := newSince(t, root, "cart", "HEAD~1"); !onlyClear(got) {
		t.Errorf("generated file moved in, cart edited: got %v, want only the new violation in Clear", got)
	}
}

// splitTests has no-else judge test files and train-wreck leave them out.
const splitTests = "axioms:\n  calisthenics/no-else:\n    tests: true\n  demeter/train-wreck:\n    tests: false\n"

// changedIn renders each Violation of an audit of the files changed since the last commit as
// "file:line axiom", and returns the Verdict.
func changedIn(t *testing.T, root string) ([]string, verdict.Verdict) {
	t.Helper()
	judgment, err := audit.Conduct(audit.Scope{TargetPath: root, Diff: audit.Diff{ChangedOnly: true}})
	if err != nil {
		t.Fatalf("unexpected audit error: %v", err)
	}
	rendered := make([]string, 0, judgment.ViolationCount())
	for v := range judgment.AllViolations() {
		rel, _ := filepath.Rel(root, v.At.Path)
		rendered = append(rendered, fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), v.At.Line, v.Axiom))
	}
	return rendered, judgment
}

func TestConduct_JudgesAChangedTestFileWithTheAxiomsThatJudgeTests(t *testing.T) {
	t.Run("TEST-15 --diff judges a changed test file with no-else, which judges tests, and not train-wreck", func(t *testing.T) {
		root := committed(t, map[string]string{"go.mod": goMod, "cart/walker.go": walkerSource, ".strictly.yaml": splitTests})
		write(t, root, "cart/cart_test.go", chainedLabelTestSource)
		got, judgment := changedIn(t, root)
		if strings.Join(got, " ") != "cart/cart_test.go:7 calisthenics/no-else" || !inspects(judgment, 1) {
			t.Errorf("got %v and %q, want only the else of the changed test file", got, judgment.Summary(0))
		}
	})

	t.Run("TEST-15 --diff leaves a changed test file out when no enforced axiom judges tests", func(t *testing.T) {
		root := committed(t, map[string]string{"go.mod": goMod, "cart/walker.go": walkerSource, ".strictly.yaml": defaultsLeaveTestsOut})
		write(t, root, "cart/cart_test.go", chainedLabelTestSource)
		if got, judgment := changedIn(t, root); len(got) != 0 || !inspects(judgment, 0) {
			t.Errorf("got %v and %q, want the test file left out", got, judgment.Summary(0))
		}
	})
}

// relabeled is chainedLabelTestSource with one more else and one more chain, in relabel.
const relabeled = chainedLabelTestSource + `
func relabel(a Walker, size int) string {
	a.B().C().D()
	if size > 0 {
		return "paid"
	} else {
		return "free"
	}
}
`

// rendered writes each Violation as "file:line axiom", the file relative to root.
func rendered(root string, found []verdict.Violation) string {
	lines := make([]string, 0, len(found))
	for _, v := range found {
		rel, _ := filepath.Rel(root, v.At.Path)
		lines = append(lines, fmt.Sprintf("%s:%d %s", filepath.ToSlash(rel), v.At.Line, v.Axiom))
	}
	return strings.Join(lines, " ")
}

func TestConduct_JudgesTheBaselineOfTestFilesPerAxiom(t *testing.T) {
	t.Run("TEST-16 --diff=new reports only the new else of a test file, never a chain train-wreck leaves out", func(t *testing.T) {
		root := committed(t, map[string]string{"go.mod": goMod, "shop/walker.go": walkerSource, "shop/labels_test.go": chainedLabelTestSource, ".strictly.yaml": splitTests})
		if got := newSince(t, root, "shop", "HEAD"); len(got) != 0 {
			t.Errorf("unchanged: got %s, want nothing new", rendered(root, got))
		}
		write(t, root, "shop/labels_test.go", relabeled)
		if got := rendered(root, newSince(t, root, "shop", "HEAD")); got != "shop/labels_test.go:16 calisthenics/no-else" {
			t.Errorf("edited: got %q, want only the new else", got)
		}
	})

	t.Run("TEST-16 a test file moved into the target keeps its baseline per axiom", func(t *testing.T) {
		root := committed(t, map[string]string{
			"go.mod": goMod, "shop/walker.go": walkerSource, "cart/walker.go": walkerSource,
			"cart/labels_test.go": chainedLabelTestSource, ".strictly.yaml": splitTests,
		})
		git(t, root, "mv", "cart/labels_test.go", "shop/labels_test.go")
		git(t, root, "commit", "-qm", "move the test file")
		if got := newSince(t, root, "shop", "HEAD~1"); len(got) != 0 {
			t.Errorf("moved in: got %s, want nothing new", rendered(root, got))
		}
		write(t, root, "shop/labels_test.go", relabeled)
		if got := rendered(root, newSince(t, root, "shop", "HEAD~1")); got != "shop/labels_test.go:16 calisthenics/no-else" {
			t.Errorf("moved in and edited: got %q, want only the new else", got)
		}
	})
}

// assertComparesNothing checks that the audit of scope finds nothing to judge.
func assertComparesNothing(t *testing.T, scope audit.Scope) {
	t.Helper()
	if _, err := audit.Conduct(scope); !errors.Is(err, audit.ErrNothingEnforced) {
		t.Errorf("got %v, want %v", err, audit.ErrNothingEnforced)
	}
}

func TestConduct_ComparesNothingWhenNoAxiomIsEnforced(t *testing.T) {
	diffs := []struct {
		name string
		diff audit.Diff
	}{
		{"--diff", audit.Diff{ChangedOnly: true}},
		{"--diff=new", audit.Diff{NewOnly: true}},
		{"--diff --since=no-such-commit", audit.Diff{ChangedOnly: true, Since: "no-such-commit"}},
		{"--diff=new --since=no-such-commit", audit.Diff{NewOnly: true, Since: "no-such-commit"}},
	}
	repository := committed(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, ".strictly.yaml": noneEnabled("")})
	outside := project(t, map[string]string{"go.mod": goMod, "cart/cart.go": cartSource, ".strictly.yaml": noneEnabled("")})
	for _, tt := range diffs {
		t.Run("TEST-26 "+tt.name+" outside a Git repository consults no Git", func(t *testing.T) {
			assertComparesNothing(t, audit.Scope{TargetPath: outside, Diff: tt.diff})
		})
		t.Run("TEST-26 "+tt.name+" in a repository asks Git for no commit", func(t *testing.T) {
			assertComparesNothing(t, audit.Scope{TargetPath: repository, Diff: tt.diff})
		})
	}

	t.Run("TEST-26 with one axiom enforced, --diff=new --since=no-such-commit does ask Git and fails", func(t *testing.T) {
		scope := audit.Scope{TargetPath: repository, Diff: audit.Diff{NewOnly: true, Since: "no-such-commit"}, Axioms: audit.Axioms{Enabled: audit.Selection{"calisthenics/no-else"}}}
		if _, err := audit.Conduct(scope); err == nil || errors.Is(err, audit.ErrNothingEnforced) {
			t.Errorf("got %v, want the error of Git", err)
		}
	})
}
