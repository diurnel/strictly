---
id: calisthenics/wrap-primitives
category: calisthenics
default_severity: error
default_enabled: false
ir_requirements:
  - Behavior
  - Input
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Fowler, M. (2018). Refactoring: Improving the Design of Existing Code (Replace Primitive with Object)."
  - "Minetto, E. (2019). Object Calisthenics em Golang. https://eltonminetto.dev/post/2019-06-01-object-calisthenics-golang/"
  - "The Go Programming Language Specification (Assignability; Type identity; Calls; Interface types: Basic interfaces, Implementing an interface; Method sets). https://go.dev/ref/spec"
  - "Package builtin (byte, rune). GOROOT/src/builtin/builtin.go"
  - "Go 1 and the Future of Go Programs. https://go.dev/doc/go1compat"
  - "go vet composites analyzer. golang.org/x/tools/go/analysis/passes/composite"
  - "Google Go Style Guide: Best Practices (Function argument lists; Option structure). https://google.github.io/styleguide/go/best-practices#function-argument-lists"
---

# Object Calisthenics #3: Wrap All Primitives and Strings

## 1. Abstract & Theoretical Foundation
- **Core Concept:** A primitive value that has a meaning in the domain (an amount, an email, an identifier) gets a type of its own. The type names the concept, holds its rules and stops one meaning from being passed where another is expected. In Go the axiom reports a primitive where that mistake compiles quietly: two or more parameters of an exported function or method that share one primitive type.
- **The Exercise:** Jeff Bay proposed Object Calisthenics as training, not as a production law: write a small project under all nine rules, and the constraints retrain the design intuition that carries over to code written without them. Rule 3, written for Java, wraps every primitive and every string. It trains one question: *what is this value?* A value that has a name of its own cannot be mistaken for another, and its rules find a home in its type instead of being repeated at every use.
- **The Go Adaptation:** Applied as written, the rule reports ordinary Go: a single `string` parameter that cannot be swapped with anything, the fields of every struct, and the methods whose signature a standard-library interface fixes. The axiom keeps Bay's question and asks it where Go lets a mistake compile quietly, held against the sources below.
  - **A swapped argument compiles only between identical types.** "A value `x` of type `V` is _assignable_ to a variable of type `T` ... if one of the following conditions applies:" ... "`V` and `T` are identical." (https://go.dev/ref/spec#Assignability); "A named type is always different from any other type." (https://go.dev/ref/spec#Type_identity); "Except for one special case, arguments must be single-valued expressions assignable to the parameter types of `F` and are evaluated before the function is called." (https://go.dev/ref/spec#Calls). Two parameters written with the same primitive take each other's argument without a compiler error; a parameter whose primitive no other parameter shares cannot be swapped, and `int` with `int64`, or `*int` with `int`, does not compile. `byte` and `rune` are the exception, being the same type as another primitive: "byte is an alias for uint8 and is equivalent to uint8 in all ways."; "rune is an alias for int32 and is equivalent to int32 in all ways." (package `builtin`, `GOROOT/src/builtin/builtin.go`).
  - **Keyed literals name every field.** "code that uses keyed literals (pkg.T{A: 3, B: "x"}) will continue to compile after such a change."; "We therefore recommend that composite literals whose type is defined in a separate package should use the keyed notation." (https://go.dev/doc/go1compat). `go vet` enforces it: "This analyzer reports a diagnostic for composite literals of struct types imported from another package that do not use the field-keyed syntax." (`go vet` composites, `golang.org/x/tools/go/analysis/passes/composite`). A field is named wherever a value is written into it, so it cannot be swapped quietly; the axiom judges no field.
  - **Adjacent parameters of one type are the hazard.** "As more parameters are added to a function, the role of individual parameters becomes less clear," ... "adjacent parameters of the same type become easier to confuse."; of an option structure: "The struct literal includes both fields and values for each argument, which makes them self-documenting and harder to swap." (https://google.github.io/styleguide/go/best-practices#function-argument-lists).
  - **A standard-library interface fixes the signature of its implementations.** "The type set defined by such an interface is the set of types which implement all of those methods, and the corresponding method set consists exactly of the methods specified by the interface." (https://go.dev/ref/spec#Basic_interfaces); "A type `T` implements an interface `I` if" ... "`T` is not an interface and is an element of the type set of `I`" (https://go.dev/ref/spec#Implementing_an_interface); "The method set of a defined type `T` consists of all methods declared with receiver type `T`." (https://go.dev/ref/spec#Method_sets); "Two function types are identical if they have the same number of parameters and result values, corresponding parameter and result types are identical, and either both functions are variadic or neither is. Parameter and result names are not required to match." (https://go.dev/ref/spec#Type_identity). A type that implements `sort.Interface` must declare `Less(i, j int) bool` as it is; wrapping its parameters would stop it from implementing the interface.
- **The Measurement of the Standard Library:** measured on 2026-12-29 over Go 1.27 `GOROOT/src`, std and cmd, 3,530 files, leaving out `vendor`, `testdata`, directories starting with `.` or `_`, tests and generated files, every file whatever its build constraints. The population is 14,411 exported functions and methods (a method counts by its own name) and 1,844 exported structs.

  | Reading | Reports | Share reported |
  |---|---|---|
  | Rule as written, parameters | 7,900 parameters in 4,923 functions and methods | 34.2% of the exported functions and methods |
  | Rule as written, fields | 3,367 fields in 837 structs | 45.4% of the exported structs |
  | Fields of structs with methods only | 1,161 fields in 368 structs | 20.0% of the exported structs |
  | Adapted rule, without the standard-library list | 3,275 parameters in 1,231 functions and methods | 8.5% |
  | Adapted rule | 3,059 parameters in 1,123 functions and methods | 7.8% |

  The standard-library list excuses 216 parameters: `Less` 58, `Swap` 54, `At` 28, `RGBA64At` 28, `Set` 20, `SetRGBA64` 20, `ImportFrom` 6, `ColorIndexAt` 2. Readings not taken: `*T` counted as `T` reports 3,699 parameters in 1,408 functions (9.8%), and every integer width counted as one reports 3,420 in 1,262 (8.8%). Counting `byte` as `uint8` and `rune` as `int32` changes no count.
- **Mental Model (The Labelled Jar):** Flour, sugar and salt are all white powder. In unlabelled jars side by side you find out which one you used when the cake is served. A label costs nothing and makes the mistake impossible to make quietly. A jar standing alone on the shelf cannot be mixed up with anything.
- **Why it matters for AI-generated code:** AI assistants reach for `string` and `int` everywhere, so a function ends as `Transfer(from, to string, amount, fee int)`. Arguments swapped at a call still compile, and the rules of each value are re-validated, or forgotten, at every use.

## 2. Deterministic Heuristic (Algorithm)
The axiom judges the public surface of a package, where a swappable argument leaks to every caller.
1. A **primitive** is a predeclared type written directly: `string`, `bool`, `byte`, `rune`, the integer types, `uintptr`, the floating-point types and the complex types. A pointer to one (`*int`) is still a primitive.
2. For each exported function and each exported method of the audited `artifact.Artifact`, inspect its parameters. A method is judged by its own name: an exported method of an unexported type is inspected.
3. Group the parameters written with a primitive by their primitive type: the primitive's name and the number of pointers before it. `byte` counts as `uint8` and `rune` as `int32`; every other primitive is its own type, so `int` and `int64` differ, and `*int` and `int` differ. A variadic parameter (`...int`) belongs to no group. An unnamed parameter counts like a named one.
4. **Violation Condition:** a group holds two or more parameters. Report at each parameter of the group: `primitive '<primitive>' exposed by parameter '<name>' of '<function>'; wrap it in a type that names the concept`, with the primitive as written and an empty name for an unnamed parameter. `Transfer(from, to string, amount, fee int)` yields four reports.
5. **Standard-library signatures:** a method (it has a receiver) whose name and ordered parameter types equal one of these entries is not reported. Parameter names and results are not compared, and a parameter type matches only without a pointer before it. A qualified type matches by the import path its qualifier names in the file's imports and by its type name, so `c.Color` under an import of `image/color` as `c` matches.

   | Method | Interface it implements |
   |---|---|
   | `Less(int, int)` | `sort.Interface`, embedded by `container/heap.Interface` |
   | `Swap(int, int)` | `sort.Interface`, embedded by `container/heap.Interface` |
   | `At(int, int)` | `image.Image` |
   | `RGBA64At(int, int)` | `image.RGBA64Image` |
   | `ColorIndexAt(int, int)` | `image.PalettedImage` |
   | `Set(int, int, image/color.Color)` | `image/draw.Image`, embedded by `image/draw.RGBA64Image` |
   | `SetRGBA64(int, int, image/color.RGBA64)` | `image/draw.RGBA64Image` |
   | `ImportFrom(string, string, go/types.ImportMode)` | `go/types.ImporterFrom` |

   The rule that built the list: every exported interface of a public standard-library package (no `internal`, no `cmd`) whose method repeats a primitive, and which code outside the standard library can implement, measured over Go 1.27. `testing.TB.Attr` and `testing.TB.Setenv` repeat a primitive but are left out: `testing.TB` has an unexported method, so only package `testing` implements it. A function without a receiver, or a method with a listed name and other parameter types (`Swap(i, j int64)`, `Set(x, y int)`), is judged like any other.
6. **Complexity:** $O(N)$ over the parameters declared in the file, times the 8 entries of the list.

## 3. Known Exceptions & False Positives (Edge Cases)
- **Typical setups:** the gate, `enabled: true` with `severity: error`, as Strictly configures it for its own code, which rejects every repeated primitive parameter; and the transition, `enabled: true` with `severity: warning`, which reports the repeated primitives left without rejecting the audit unless `--fail-on=warning` is set.

These **MUST NOT** trigger a violation:
- **A primitive parameter that no other parameter shares:** `Find(id string)` cannot be swapped with anything.
- **Different primitives:** `Seek(offset int64, whence int)` passes; so does `*int` beside `int`.
- **Variadic parameters** (`...string`): no argument of the primitive type alone takes their place, so they are neither reported nor counted toward a group.
- **Parameters of unexported functions and methods.**
- **Results:** what a function returns is not inspected.
- **Named types:** `type Email string` is the wrap the axiom asks for, wherever it is used, and does not count toward a group.
- **Collections of primitives** (`[]string`, `map[string]int`) are not a primitive written directly.
- **`error`, `any` and interfaces** are not primitives.
- **The standard-library methods** of section 2.
- **Fields:** no field of any struct is judged, exported or not, with or without methods. Go names every field at a keyed literal, which the Go 1 compatibility promise recommends and `go vet` composites enforces, so a field cannot be swapped quietly. A collection as a field is the business of `calisthenics/first-class-collections`, and the number of fields the business of `calisthenics/max-instance-variables`.

Known blind spots, by design of the syntactic analysis:
- An alias is not resolved: `type Text = string` hides the primitive from the axiom, and two parameters of one alias are not seen as a repeated primitive.
- A standard-library method is matched by its written signature only: a method named `Less(i, j int)` is accepted whether or not its type implements `sort.Interface`.
- The parameters of function literals written inside a body or passed as an argument, and of the methods an interface declares, are not inspected. A package-level `var Name = func(...)` is judged as the function it declares, with no receiver.
- The axiom does not know which primitives carry a meaning. Two parameters that really are just numbers (`Clamp(value, low, high int)`) are reported like any other.

Reported by decision:
- A type written through a dot import (`import . "image/color"`) does not match a qualified entry, so `func (m *Img) Set(x, y int, c Color)` is reported; the fix is to import the package with its name and write `color.Color` (section 6).

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/wrap-primitives:
    enabled: true
    severity: error
```

- `enabled` (bool, default: `false`): the axiom is opt-in. It applies when the project sets `enabled: true`, or when the command line names it (`--axioms=calisthenics/wrap-primitives`, `--axioms=calisthenics` or `--axioms=all`).
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.

## 5. Refactoring Guide (For AI Agents & Developers)
Declare a type for each concept, move its validation into the function that builds it, and take that type in the signature. When the parameters are many, or are mostly literals at the call sites, take an option struct instead: its keyed literal names every argument. When a caller already holds a value of an existing type that carries the primitive, take that value.

### ❌ Violation Example
```go
// Violation: four reports, 'from' and 'to' share string, 'amount' and 'fee' share int.
func Transfer(from, to string, amount, fee int) error {
    return nil
}
```

### ✅ Compliant Example
```go
type AccountID string

type Money struct{ cents int }

// Defined types: a swapped amount and account no longer compile.
func Transfer(from, to AccountID, amount, fee Money) error {
    return nil
}
```

`from` and `to` still share `AccountID`, which is no primitive; when the two ends must not be confused either, an option struct names them at every call:

```go
type Transfer struct {
    From, To    AccountID
    Amount, Fee Money
}

func Execute(transfer Transfer) error {
    return nil
}

// Execute(Transfer{From: payer, To: payee, Amount: price, Fee: charge})
```

## 6. Decisions (2026-12-29)
The adaptation was decided on 2026-12-29; each item names the answer that decided it, recorded in the Answers section of the approved specification in issue #4 (https://github.com/diurnel/strictly/issues/4).

What the axiom validates:
- **Two or more parameters of an exported function or method that share one primitive** (Q10, 2026-12-29): a swapped argument compiles only between identical types, so a repeated primitive is where Go lets the mistake pass quietly.
- **Pointers, when the written types are identical:** `*int` with `*int` (Q15, 2026-12-29): a pointer to a primitive is still a primitive, and two identical pointer types swap as quietly as two values.
- **`byte` counted as `uint8` and `rune` as `int32`** (Q16, 2026-12-29): package `builtin` states "byte is an alias for uint8 and is equivalent to uint8 in all ways." and "rune is an alias for int32 and is equivalent to int32 in all ways.", so `f(b byte, u uint8)` swaps quietly.
- **One report per parameter**, with the wording the axiom had before (Q17, 2026-12-29): `--diff=new` matches a violation by path, axiom and guidance, and a report per parameter keeps its key when another parameter is added, renamed or moved.
- **The 8 standard-library methods of section 2 are accepted, matched by name and ordered parameter types** (Q12, Q19, Q20, 2026-12-29): the interface fixes the signature of its implementations, so wrapping their parameters would break the implementation; matching stays syntactic, and a qualifier resolves through the file's imports.

What was left out:
- **Fields of any struct** (Q14, superseding Q11, 2026-12-29): Go names every field at a keyed literal, a struct with methods that exposes fields is idiomatic Go, and the "structs with methods" reading still reported 20.0% of the standard library's exported structs (1,161 fields in 368 structs).
- **A primitive parameter that no other parameter shares** (Q10, 2026-12-29): it cannot be swapped with anything.
- **Variadic parameters** (Q18, 2026-12-29): `...int` is `[]int`, which no `int` argument can take.
- **`*int` with `int`** (Q15, 2026-12-29): one does not go where the other is expected, so the swap does not compile; counting them alike would add 640 parameters on the standard library.
- **Different integer widths** (Q16, 2026-12-29): `int` and `int64` are distinct types, so the swap does not compile.
- **`testing.TB`** (Q19, 2026-12-29): its `Attr` and `Setenv` repeat a primitive, but an unexported method seals the interface, so only package `testing` can implement it.
- **Results, function literals and interface methods** (2026-12-29): blind spots of the axiom, unchanged by the adaptation.
- **Aliases** (Q12, 2026-12-29): the axiom stays syntactic and resolves no type, so `type Text = string` keeps hiding the primitive.
- **A type written through a dot import** (Q24, 2026-12-30): the community discourages dot imports. Go Code Review Comments (https://go.dev/wiki/CodeReviewComments#import-dot) allows them only in external tests that circular dependencies keep out of the package and otherwise says "do not use import . in your programs. It makes the programs much harder to read"; Staticcheck ST1001 (https://staticcheck.dev/docs/checks/#ST1001) states "Dot imports are discouraged"; revive `dot-imports` (https://github.com/mgechev/revive/blob/master/RULES_DESCRIPTIONS.md#dot-imports) adds "it is unclear whether names belong to the current package or to an imported package." So `Set(x, y int, c Color)` under `import . "image/color"` does not match its entry and is reported; the fix is to import the package with its name and write `color.Color`.
