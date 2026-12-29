package golang_test

import (
	"testing"

	"github.com/diurnel/strictly/dialects/golang"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// measuredSource declares a type, its methods, a function held by a variable and a table of
// handlers. The comment after each line says whether it is a line of code.
const measuredSource = `package store

// Cart holds what a customer picked.
type Cart struct { // code
	// items is what the cart holds.
	items []string // code

	/* total is
	   kept in cents */
	total int // code
} // code

// Add puts an item in the cart.
func (c *Cart) Add(item string) { // code
	// Comment-only line.

	c.items = append(c.items, item) // code
	/*
	   A block comment.
	*/
} // code

func (c *Cart) Total() int { return c.total } // code, one line

func (c *Cart) Count() int { // code
	count := len(c.items) /* a block comment after code */
	return count          // code
} // code

func (c *Cart) Banner() string { // code
	return ` + "`" + `
total

  // inside a raw string, not a comment
cart` + "`" + `
} // code

var handle = func(c *Cart) { // code

	// Comment-only line.
	c.items = nil // code
} // code

var pick = map[string]func(int) int{ // code
	// abs drops the sign.
	"abs": func(x int) int { // code
		if x < 0 { // code
			return -x // code
		} // code

		return x // code
	}, // code
} // code
`

func inspectedMeasures(t *testing.T) *artifact.Artifact {
	t.Helper()
	art, err := golang.Inspect("store.go", []byte(measuredSource))
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	return art
}

func TestInspect_CountsLinesOfCode(t *testing.T) {
	art := inspectedMeasures(t)
	linesOf := func(name string) int { return findBehavior(t, art, name).Body.Lines }

	t.Run("SIZE-01 comment-only and blank lines inside a type are left out, field doc comments included", func(t *testing.T) {
		if got := art.Contents.Types[0].LineCount; got != 4 {
			t.Errorf("got %d lines for Cart, want 4", got)
		}
	})
	t.Run("SIZE-01 comment-only and blank lines inside a method are left out, // and /* */ alike", func(t *testing.T) {
		if got := linesOf("Add"); got != 3 {
			t.Errorf("got %d lines for Add, want 3", got)
		}
	})
	t.Run("SIZE-01 comment-only and blank lines inside a function held by a variable are left out", func(t *testing.T) {
		if got := linesOf("handle"); got != 3 {
			t.Errorf("got %d lines for handle, want 3", got)
		}
	})
	t.Run("SIZE-01 comment-only and blank lines inside a package variable initializer are left out", func(t *testing.T) {
		if got := linesOf("pick"); got != 8 {
			t.Errorf("got %d lines for pick, want 8", got)
		}
	})
	t.Run("SIZE-02 a line of code followed by a comment counts as one line", func(t *testing.T) {
		if got := linesOf("Total"); got != 1 {
			t.Errorf("got %d lines for Total, want 1", got)
		}
		if got := linesOf("Count"); got != 4 {
			t.Errorf("got %d lines for Count, want 4", got)
		}
	})
	t.Run("a raw string spanning lines counts each of its lines that holds a character other than whitespace", func(t *testing.T) {
		if got := linesOf("Banner"); got != 6 {
			t.Errorf("got %d lines for Banner, want 6", got)
		}
	})
}
