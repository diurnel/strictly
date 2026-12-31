---
id: calisthenics/one-level-indentation
category: calisthenics
default_severity: error
ir_requirements:
  - Behavior
  - ControlBlock
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology: Essays on Software Technology and Innovation. Pragmatic Bookshelf."
---

# Object Calisthenics #1: Only One Level of Indentation Per Method

## 1. Abstract & Theoretical Foundation
- **Core Concept:** Every method or function should contain at most one level of control-flow indentation (a single `if`, `for`, `while`, or `switch` block).
- **Mental Model (The Arrow Anti-Pattern):** Deeply nested blocks form an "arrowhead" (`>>>`) pointing to the right. Each indentation level forces the human reader—or LLM—to hold another active boolean condition in working memory, exponentially increasing cognitive load and hiding multiple responsibilities inside a single routine.
- **Why it matters for AI-generated code:** LLMs frequently solve edge cases by wrapping existing logic in another `if` or `for` block instead of extracting cohesive, well-named helper methods.

## 2. Deterministic Heuristic (Algorithm)
1. Inspect every `artifact.Behavior` (function or method) in an `artifact.Artifact`.
2. Traverse its `ControlBlock` tree starting at depth `0` (the behavior body itself).
3. Each nested control structure (`if`, `for`, `switch`, `select`) increments `depth` by `1`.
4. **Violation Condition:** If `depth > max_depth` (default `1`), emit a violation at the offending block's location. The blocks nested inside an offending block are not reported again.
5. **Note on `else if`:** Chained `else if` and `else` branches stay at the same logical decision level as the parent `if`; a block nested inside any of them is one level deeper.

### 2.1 What opens a level
- **`if`, `for`, `range`, `switch`, type `switch` and `select`** open a level.
- **The clauses of a `switch` or `select`** (`case`, `default`) are not levels of their own: a statement inside a clause is one level below the `switch`. An `if` inside a `case` is therefore at depth `2`.
- **A function literal (closure)** does not open a level and does not reset the count: its body continues at the depth where the literal is written. An `if` inside a closure passed to a call inside a `for` is at depth `2`. This holds wherever the literal appears: an argument, an assignment, a `return`, a `go` or a `defer`.
- **A bare block (`{ ... }`) and a labeled statement** are transparent: they neither open a level nor hide what is inside them.
- **The header of a statement** (the init, condition or range expression) belongs to the level of the statement itself, not to its body.
- **The initializer of a package-level variable (`var handle = func() { ... }`, a table of handlers)** is a `Behavior` named after the variable: a function literal written there starts at depth `0`, like the body of a function.

## 3. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

- `enabled` (bool, default: `true`)
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `max_depth` (int, default: `1`): the deepest level a block may sit at. A value below `1` is rejected.

## 4. Refactoring Guide (For AI Agents & Developers)
Apply **Extract Method** (Composing Methods): give each nested loop or conditional block a descriptive name that reveals *what* it does rather than *how* it iterates.

### ❌ Violation Example
```go
func ProcessOrders(orders []Order) {
    for _, o := range orders {          // depth 1
        if o.IsPaid() {                 // depth 2 -> Violation!
            o.Ship()
        }
    }
}
```

### ❌ Violation Example (nesting inside a closure)
```go
func ShipAll(orders Orders) {
    orders.Each(func(o Order) {
        for _, line := range o.Lines() { // depth 1
            if line.InStock() {           // depth 2 -> Violation!
                line.Ship()
            }
        }
    })
}
```

### ✅ Compliant Example
```go
func ProcessOrders(orders []Order) {
    for _, o := range orders {          // depth 1
        shipIfPaid(o)
    }
}

func shipIfPaid(o Order) {
    if o.IsPaid() {                     // depth 1
        o.Ship()
    }
}
```
