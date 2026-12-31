---
id: calisthenics/small-entities
category: calisthenics
default_severity: error
default_enabled: false
ir_requirements:
  - TypeSpec
  - Behavior
  - Project
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Martin, R. C. (2008). Clean Code: A Handbook of Agile Software Craftsmanship (Classes Should Be Small). Prentice Hall."
  - "Go Wiki: Go Code Review Comments. https://go.dev/wiki/CodeReviewComments"
  - "Google Go Style Guide: Best Practices (Package size; Util packages). https://google.github.io/styleguide/go/best-practices"
  - "Package names (2015). The Go Blog. https://go.dev/blog/package-names"
  - "SonarQube Server: Metrics definition (ncloc). https://docs.sonarsource.com/sonarqube-server/user-guide/code-metrics/metrics-definition/"
---

# Object Calisthenics #7: Keep All Entities Small

## 1. Abstract & Theoretical Foundation
- **Core Concept:** A type, with its methods, stays small enough to be read at once, and a package holds few enough files that its name can state its purpose. The axiom measures a type in lines of code and a package in files, against limits drawn from the Go tree.
- **The Exercise:** Jeff Bay proposed Object Calisthenics as training, not as a production law: write a small project under all nine rules, and the constraints retrain the design intuition that carries over to code written without them. Rule 7, written for Java, allows no class over 50 lines and no package over 10 files. It trains one question: *what is this for?* A type you can read at once has one responsibility; a package whose purpose fits its name has one reason to exist. When a type outgrows the screen, the constraint forces you to find the second responsibility hidden in it and give it a type of its own.
- **The Go Adaptation:** Go has no "one class, one file" shape, and its community sets no line limit. The axiom keeps Bay's question and holds it against the Go guidance below; its defaults are the 90th percentile of the Go tree, so they flag the outliers of Go code instead of ordinary Go.
  - **No line limit.** "There’s no rule “never have a function more than N lines long”", and for a function that is too long the solution is to "change where the function boundaries are, not to start counting lines" (https://go.dev/wiki/CodeReviewComments). The axiom counts lines only to point at a type worth splitting; the split itself is by responsibility.
  - **No one type per file; packages imported together belong together.** "Go style is flexible about file size"; "There is no “one type, one file” convention"; when packages are so closely coupled that a user must import them together, "combining them together is usually the right thing to do"; and "files should be focused enough that a maintainer can tell which file contains something" (https://google.github.io/styleguide/go/best-practices#package-size). A file is a unit of grouping, not a unit of type.
  - **No catch-all packages.** "Naming a package just util, helper, common or similar is usually a poor choice" (https://google.github.io/styleguide/go/best-practices#util-packages); "Packages named util, common, or misc provide clients with no sense of what the package contains." (https://go.dev/blog/package-names). Splitting a package to escape the file count never produces one.
- **Lines of Code:** a line counts as SonarQube's `ncloc` counts it: "The number of physical lines that contain at least one character which is neither a whitespace nor a tabulation nor part of a comment" (https://docs.sonarsource.com/sonarqube-server/user-guide/code-metrics/metrics-definition/). Blank lines and lines holding only a comment are left out, so documenting a type never pushes it toward the limit. A line with code and a trailing comment holds such a character, so it counts as one line of code.
- **The Measurement of the Go Tree:** measured on 2026-12-28 over Go 1.27 `GOROOT/src`, std and cmd, leaving out `vendor`, `testdata`, tests and generated files, counting code lines only.

  | Measure | Count | p50 | p75 | p90 | p95 | p99 | Above the default |
  |---|---|---|---|---|---|---|---|
  | Lines of code of a type with its methods | 5,750 types | 7 | 26 | 98 | 201 | 732 | 9.8% above 100 (16.5% above 50) |
  | Files per package | 642 packages | 2 | 4 | 10 | 15 | 60 | 9.5% above 10 |

  The defaults are the 90th percentile: `max_lines: 100` and `max_files: 10`. Bay's 50 lines would judge one Go type in six a violation; his 10 files already was the Go tree's 90th percentile, and the default keeps it.
- **Mental Model (The Toolbox):** A toolbox with a drawer for each kind of tool is used without thinking. A single deep chest holds the same tools, and every job starts by digging. Size is what forces the drawers to exist.
- **Why it matters for AI-generated code:** AI assistants add the next method to the type that is already open and the next file to the package that already exists. Nothing pushes back, so types and packages grow until no one can say what they are for.

## 2. Deterministic Heuristic (Algorithm)
1. **Type size:** for each `artifact.TypeSpec` of the audited `artifact.Artifact`, add the lines of code of its declaration to the lines of code of every method it declares, in any file of its package, each from its signature to the end of its body. A line of code is a line that holds a character which is neither whitespace nor part of a comment (`ncloc`). The methods are found through the `Project`. **Violation Condition:** the sum is greater than `max_lines` (default `100`). Report at the type declaration: `type '<name>' with its methods has <N> lines (max <M>)`, with N in lines of code.
2. **Package size:** count the files of the Artifact's package. **Violation Condition:** the count is greater than `max_files` (default `10`). Report once per package, at the first line of its first file in path order.
3. Test files and generated files are counted neither as files of the package nor for the methods they declare.
4. **Complexity:** $O(N)$ over the declarations of the package.

## 3. Known Exceptions & False Positives (Edge Cases)
- **Typical setups:** the Go gate, `max_lines: 100` and `max_files: 10` (the defaults) with `severity: error`, which rejects the outliers of Go code; and the Calisthenics training, `max_lines: 50` and `max_files: 10` with `severity: notice`, which reports every type Bay's exercise would split without rejecting the audit.

These **MUST NOT** trigger a violation:
- **Blank lines and comments** are not counted: neither between declarations nor inside a type declaration or a method body.
- **Package-level functions** belong to no type and do not count toward one.

Known blind spots:
- A long package-level function is not reported by this axiom: its length is not an entity size. `calisthenics/one-level-indentation` judges its shape.
- The package is reported in its first file among the audited ones only when that file is the first of the package; when an audit targets other files of a large package (`--diff`, a single file), the package size is not reported.
- The methods a type receives from an embedded type are not counted.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/small-entities:
    enabled: true
    max_lines: 100
    max_files: 10
```

- `enabled` (bool, default: `false`): the axiom is opt-in. It applies when the project sets `enabled: true`, or when the command line names it (`--axioms=calisthenics/small-entities`, `--axioms=calisthenics` or `--axioms=all`).
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `max_lines` (int, default: `100`): the most lines of code a type may have, its methods included. A value below `1` is rejected.
- `max_files` (int, default: `10`): the most files a package may have. A value below `1` is rejected.

## 5. Refactoring Guide (For AI Agents & Developers)
Split a long type by responsibility: group its methods by the question each answers and by the fields they touch, and give each group a type named after its answer.

The criterion: a new type takes at least one decision that used to live in the bigger type, or in its callers. A type that takes none is a folder, not a concept: undo it. Callers ask the root (`order.Total()`) and each level answers for its part; they do not walk the new types (`a.B.C.D`).

Never turn methods into package-level functions just to escape the count: the responsibility stays where it was, and only the measurement moves.

Split a package along the same lines: keep the code that changes together in one package, and split the files by grouping related code, so a maintainer can tell which file holds something. A new package has a name that says what it provides; never `util`, `common`, `helper` or `misc`.

### ❌ Violation Example
```go
// Violation: type 'Order' with its methods has 180 lines.
type Order struct { /* lines, customer, payment, shipping */ }

func (o *Order) AddLine(...)    { /* ... */ }
func (o *Order) Charge(...)     { /* ... */ }
func (o *Order) Refund(...)     { /* ... */ }
func (o *Order) ShippingLabel() { /* ... */ }
```

### ✅ Compliant Example
```go
type Order struct {
    lines    Lines
    payment  Payment
    shipment Shipment
}

func (o *Order) Total() Money { return o.lines.Total() } // callers ask the order

type Lines []Line            // decides the total and which lines merge

type Payment struct{ ... }   // decides whether a charge or a refund goes through

type Shipment struct{ ... }  // decides the label and the carrier
```
