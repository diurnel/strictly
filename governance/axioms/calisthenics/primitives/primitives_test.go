package primitives_test

import (
	"slices"
	"testing"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/primitives"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// declaring returns an Artifact that declares the given behaviors.
func declaring(behaviors ...artifact.Behavior) *artifact.Artifact {
	return &artifact.Artifact{Contents: artifact.Contents{Behaviors: behaviors}}
}

// function returns an exported function named name that declares the given parameters.
func function(name string, inputs ...artifact.Input) artifact.Behavior {
	return artifact.Behavior{Name: name, Signature: artifact.Signature{IsExported: true, Inputs: inputs}}
}

// parameter returns a parameter written with a primitive, declared at the given line.
func parameter(name, primitive string, line int) artifact.Input {
	return artifact.Input{Name: name, Primitive: primitive, At: artifact.Location{Path: "bank/bank.go", Line: line}}
}

// method returns the behavior as a method of the given owner type.
func method(owner string, behavior artifact.Behavior) artifact.Behavior {
	signature := behavior.Signature
	signature.Receiver = artifact.Receiver{Type: owner}
	behavior.Signature = signature
	return behavior
}

// pointing returns the parameter with the given number of pointers before its written type.
func pointing(input artifact.Input, pointers int) artifact.Input {
	input.Pointers = pointers
	return input
}

// typed returns a parameter written with a type that is no primitive.
func typed(name string, written artifact.Reference) artifact.Input {
	return artifact.Input{Name: name, Type: written, At: artifact.Location{Path: "bank/bank.go", Line: 1}}
}

// importing returns an Artifact that imports the given packages and declares the given behaviors.
func importing(imports artifact.Imports, behaviors ...artifact.Behavior) *artifact.Artifact {
	return &artifact.Artifact{Contents: artifact.Contents{Imports: imports, Behaviors: behaviors}}
}

// guidance renders each breach as its guidance, in the order Detect reported them.
func guidance(found []primitives.Breach) []string {
	rendered := make([]string, 0, len(found))
	for _, breach := range found {
		rendered = append(rendered, breach.Guidance())
	}
	return rendered
}

func TestDetect(t *testing.T) {
	t.Run("WRAP-06 reports each parameter of a repeated primitive", func(t *testing.T) {
		transfer := function("Transfer",
			parameter("from", "string", 3), parameter("to", "string", 3),
			parameter("amount", "int", 4), parameter("fee", "int", 4),
		)
		found := primitives.Detect(declaring(transfer))
		want := []string{
			"primitive 'string' exposed by parameter 'from' of 'Transfer'; wrap it in a type that names the concept",
			"primitive 'string' exposed by parameter 'to' of 'Transfer'; wrap it in a type that names the concept",
			"primitive 'int' exposed by parameter 'amount' of 'Transfer'; wrap it in a type that names the concept",
			"primitive 'int' exposed by parameter 'fee' of 'Transfer'; wrap it in a type that names the concept",
		}
		if got := guidance(found); !slices.Equal(got, want) {
			t.Fatalf("got %q, want %q", got, want)
		}
		for i, line := range []int{3, 3, 4, 4} {
			assertLine(t, i, found[i], line)
		}

		move := method("ledger", function("Move", parameter("from", "string", 7), parameter("to", "string", 7)))
		want = []string{
			"primitive 'string' exposed by parameter 'from' of 'Move'; wrap it in a type that names the concept",
			"primitive 'string' exposed by parameter 'to' of 'Move'; wrap it in a type that names the concept",
		}
		if got := guidance(primitives.Detect(declaring(move))); !slices.Equal(got, want) {
			t.Errorf("exported method of an unexported owner: got %q, want %q", got, want)
		}
	})

	t.Run("WRAP-07 reports pointers to one primitive and tells *int from int", func(t *testing.T) {
		shared := function("F", pointing(parameter("a", "int", 3), 1), pointing(parameter("b", "int", 3), 1))
		want := []string{
			"primitive 'int' exposed by parameter 'a' of 'F'; wrap it in a type that names the concept",
			"primitive 'int' exposed by parameter 'b' of 'F'; wrap it in a type that names the concept",
		}
		if got := guidance(primitives.Detect(declaring(shared))); !slices.Equal(got, want) {
			t.Errorf("a, b *int: got %q, want %q", got, want)
		}

		mixed := function("G", pointing(parameter("x", "int", 5), 1), parameter("y", "int", 5))
		deeper := function("H", pointing(parameter("x", "int", 7), 2), pointing(parameter("y", "int", 7), 1))
		if found := primitives.Detect(declaring(mixed, deeper)); len(found) != 0 {
			t.Errorf("x *int, y int and x **int, y *int: got %q, want no report", guidance(found))
		}
	})

	t.Run("WRAP-08 tells widths apart and counts byte as uint8 and rune as int32", func(t *testing.T) {
		seek := function("Seek", parameter("offset", "int64", 3), parameter("whence", "int", 3))
		if found := primitives.Detect(declaring(seek)); len(found) != 0 {
			t.Errorf("offset int64, whence int: got %q, want no report", guidance(found))
		}

		bytes := function("F", parameter("b", "byte", 5), parameter("u", "uint8", 5))
		want := []string{
			"primitive 'byte' exposed by parameter 'b' of 'F'; wrap it in a type that names the concept",
			"primitive 'uint8' exposed by parameter 'u' of 'F'; wrap it in a type that names the concept",
		}
		if got := guidance(primitives.Detect(declaring(bytes))); !slices.Equal(got, want) {
			t.Errorf("b byte, u uint8: got %q, want %q", got, want)
		}

		runes := function("G", parameter("r", "rune", 7), parameter("i", "int32", 7))
		if found := primitives.Detect(declaring(runes)); len(found) != 2 {
			t.Errorf("r rune, i int32: got %q, want 2 reports", guidance(found))
		}
	})

	t.Run("WRAP-09 passes a lone primitive and ignores variadic parameters", func(t *testing.T) {
		pay := function("Pay", parameter("amount", "int", 3), artifact.Input{Name: "to"})
		find := function("Find", parameter("id", "string", 5))
		sum := function("Sum", parameter("base", "int", 7), artifact.Input{Name: "rest", Type: artifact.Reference{Shape: artifact.ShapeOpaque}})
		unexported := artifact.Behavior{Name: "pay", Signature: artifact.Signature{Inputs: artifact.Inputs{parameter("amount", "int", 9)}}}
		if found := primitives.Detect(declaring(pay, find, sum, unexported)); len(found) != 0 {
			t.Errorf("got %q, want no report", guidance(found))
		}
		if primitives.Detect(nil) != nil {
			t.Error("a nil artifact has no breach")
		}
	})

	t.Run("WRAP-12 accepts the standard-library signatures", func(t *testing.T) {
		color := artifact.Imports{{Path: "image/color"}}
		aliased := artifact.Imports{{Alias: "c", Path: "image/color"}}
		types := artifact.Imports{{Path: "go/types"}}
		pair := func(primitive string) []artifact.Input {
			return []artifact.Input{parameter("i", primitive, 3), parameter("j", primitive, 3)}
		}
		cases := map[string]*artifact.Artifact{
			"(byAge) Less(i, j int)":           declaring(method("byAge", function("Less", pair("int")...))),
			"(byAge) Swap(i, j int)":           declaring(method("byAge", function("Swap", pair("int")...))),
			"(*Canvas) At(x, y int)":           declaring(method("Canvas", function("At", pair("int")...))),
			"(*Canvas) RGBA64At(x, y int)":     declaring(method("Canvas", function("RGBA64At", pair("int")...))),
			"(*Canvas) ColorIndexAt(x, y int)": declaring(method("Canvas", function("ColorIndexAt", pair("int")...))),
			"(*Canvas) Set(x, y int, c color.Color)": importing(color,
				method("Canvas", function("Set", append(pair("int"), typed("c", artifact.Named("color", "Color")))...))),
			"(*Canvas) Set(x, y int, v c.Color) under import c \"image/color\"": importing(aliased,
				method("Canvas", function("Set", append(pair("int"), typed("v", artifact.Named("c", "Color")))...))),
			"(*Canvas) SetRGBA64(x, y int, v c.RGBA64) under import c \"image/color\"": importing(aliased,
				method("Canvas", function("SetRGBA64", append(pair("int"), typed("v", artifact.Named("c", "RGBA64")))...))),
			"(*Importer) ImportFrom(path, dir string, mode types.ImportMode)": importing(types,
				method("Importer", function("ImportFrom", append(pair("string"), typed("mode", artifact.Named("types", "ImportMode")))...))),
		}
		for name, target := range cases {
			assertNoReport(t, name, target)
		}
	})

	t.Run("WRAP-13 reports a function or a different signature with the same name", func(t *testing.T) {
		color := artifact.Imports{{Path: "image/color"}}
		fake := artifact.Imports{{Alias: "types", Path: "example.com/fake/types"}}
		pair := func(primitive string) []artifact.Input {
			return []artifact.Input{parameter("i", primitive, 3), parameter("j", primitive, 3)}
		}
		cases := map[string]struct {
			target *artifact.Artifact
			want   int
		}{
			"func Less(a, b int) without a receiver": {declaring(function("Less", pair("int")...)), 2},
			"(T) Swap(i, j int64)":                   {declaring(method("T", function("Swap", pair("int64")...))), 2},
			"(T) Set(x, y int)":                      {declaring(method("T", function("Set", pair("int")...))), 2},
			"(T) At(x, y, z int)": {declaring(method("T", function("At",
				append(pair("int"), parameter("z", "int", 3))...))), 3},
			"(T) Set(x, y int, c *color.Color)": {importing(color, method("T", function("Set",
				append(pair("int"), pointing(typed("c", artifact.Named("color", "Color")), 1))...))), 2},
			"(T) Set(x, y int, c color.Color) with no import of color": {declaring(method("T", function("Set",
				append(pair("int"), typed("c", artifact.Named("color", "Color")))...))), 2},
			"(T) ImportFrom(path, dir string, mode types.ImportMode) under import types \"example.com/fake/types\"": {importing(fake,
				method("T", function("ImportFrom", append(pair("string"), typed("mode", artifact.Named("types", "ImportMode")))...))), 2},
		}
		for name, tc := range cases {
			assertReports(t, name, tc.target, tc.want)
		}
	})

	t.Run("WRAP-13 reports a parameter type written through a dot import", func(t *testing.T) {
		// import . "image/color" writes Color unqualified; the import keeps its path and drops the dot.
		color := artifact.Imports{{Path: "image/color"}}
		pair := []artifact.Input{parameter("x", "int", 3), parameter("y", "int", 3)}
		dotted := importing(color, method("Canvas", function("Set", append(pair, typed("c", artifact.Named("", "Color")))...)))
		qualified := importing(color, method("Canvas", function("Set", append(pair, typed("c", artifact.Named("color", "Color")))...)))

		found := primitives.Detect(dotted)
		if got, want := guidance(found), []string{
			"primitive 'int' exposed by parameter 'x' of 'Set'; wrap it in a type that names the concept",
			"primitive 'int' exposed by parameter 'y' of 'Set'; wrap it in a type that names the concept",
		}; !slices.Equal(got, want) {
			t.Errorf("(*Canvas) Set(x, y int, c Color) under import . \"image/color\": got %q, want %q", got, want)
		}
		if found := primitives.Detect(qualified); len(found) != 0 {
			t.Errorf("(*Canvas) Set(x, y int, c color.Color): got %q, want no report", guidance(found))
		}
	})

	t.Run("WRAP-14 keeps the exceptions", func(t *testing.T) {
		strings := artifact.CollectionOf(artifact.Named("", "string"))
		email := artifact.Named("", "Email")
		cases := map[string]artifact.Behavior{
			"unexported move(a, b string)": {Name: "move", Signature: artifact.Signature{
				Inputs: artifact.Inputs{parameter("a", "string", 3), parameter("b", "string", 3)},
			}},
			"F(a, b []string)":       function("F", typed("a", strings), typed("b", strings)),
			"F(a, b map[string]int)": function("F", typed("a", artifact.CollectionOf(artifact.Named("", "int"))), typed("b", artifact.CollectionOf(artifact.Named("", "int")))),
			"F(a, b Email)":          function("F", typed("a", email), typed("b", email)),
			"F(a, b error)":          function("F", typed("a", artifact.Named("", "error")), typed("b", artifact.Named("", "error"))),
			"F(a, b any)":            function("F", typed("a", artifact.Named("", "any")), typed("b", artifact.Named("", "any"))),
			"F(a, b io.Reader)":      function("F", typed("a", artifact.Named("io", "Reader")), typed("b", artifact.Named("io", "Reader"))),
			"F() (string, string)":   {Name: "F", Signature: artifact.Signature{IsExported: true, Result: artifact.Named("", "string")}},
			"F(id string, tags []string, to Email, err error, value any)": function("F",
				parameter("id", "string", 3), typed("tags", strings), typed("to", email),
				typed("err", artifact.Named("", "error")), typed("value", artifact.Named("", "any"))),
		}
		for name, behavior := range cases {
			assertNoReport(t, name, declaring(behavior))
		}
	})

	t.Run("WRAP-15 keeps the guidance", func(t *testing.T) {
		found := primitives.Detect(declaring(function("Pay", parameter("amount", "int", 3), parameter("fee", "int", 3))))
		want := "primitive 'int' exposed by parameter 'amount' of 'Pay'; wrap it in a type that names the concept"
		if len(found) == 0 || found[0].Guidance() != want {
			t.Errorf("got %q, want the first report %q", guidance(found), want)
		}
	})

	t.Run("WRAP-20 reports no field", func(t *testing.T) {
		target := &artifact.Artifact{
			Contents: artifact.Contents{
				Types: artifact.Types{
					{
						Name:       "Order",
						IsExported: true,
						Definition: artifact.Definition{Fields: artifact.Fields{
							{Name: "Total", Kind: artifact.FieldExported, Type: artifact.Reference{Shape: artifact.ShapeNamed, Name: "int"}},
							{Name: "Buyer", Kind: artifact.FieldExported},
							{Name: "note", Type: artifact.Reference{Shape: artifact.ShapeNamed, Name: "string"}},
						}},
					},
					{Name: "ledger", Definition: artifact.Definition{Fields: artifact.Fields{{Name: "Total", Kind: artifact.FieldExported}}}},
				},
				Behaviors: artifact.Behaviors{
					{Name: "Close", Signature: artifact.Signature{IsExported: true, Receiver: artifact.Receiver{Type: "Order"}}},
				},
			},
		}
		if found := primitives.Detect(target); len(found) != 0 {
			t.Errorf("got %q, want no report for the fields of a struct with methods or of a record", guidance(found))
		}
	})
}

// assertLine checks that the breach at position is reported at line, the line of its parameter.
func assertLine(t *testing.T, position int, breach primitives.Breach, line int) {
	t.Helper()
	if breach.At.Line != line {
		t.Errorf("breach %d: reported at line %d, want the parameter's line %d", position, breach.At.Line, line)
	}
}

// assertNoReport checks that the audit of target, the case name, reports nothing.
func assertNoReport(t *testing.T, name string, target *artifact.Artifact) {
	t.Helper()
	if found := primitives.Detect(target); len(found) != 0 {
		t.Errorf("%s: got %q, want no report", name, guidance(found))
	}
}

// assertReports checks that the audit of target, the case name, reports want breaches.
func assertReports(t *testing.T, name string, target *artifact.Artifact, want int) {
	t.Helper()
	if found := primitives.Detect(target); len(found) != want {
		t.Errorf("%s: got %q, want %d reports", name, guidance(found), want)
	}
}
