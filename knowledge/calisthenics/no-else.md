---
id: calisthenics/no-else
category: calisthenics
default_severity: error
ir_requirements:
  - Behavior
  - ControlBlock
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Fowler, M. (2018). Refactoring: Improving the Design of Existing Code (Replace Nested Conditional with Guard Clauses)."
---

# Object Calisthenics #2: Don't Use the ELSE Keyword

## 1. Abstract & Theoretical Foundation
- **Core Concept:** Avoid `else` branches in conditional logic. Handle abnormal, invalid, or early-exit conditions upfront using **Guard Clauses** (`return`), leaving the main happy path unindented at the bottom of the routine.
- **Mental Model (Bouncer at the Door):** A club bouncer checks IDs at the entrance and turns away anyone underage immediately (`if age < 18 { return ErrDenied }`). Once past the door, everyone inside enjoys the party without constantly re-checking if they belong there. `else` forces the reader to mentally track both branches simultaneously.
- **Why it matters for AI-generated code:** AI assistants default to symmetric `if { ... } else { ... }` blocks, doubling branching paths and burying the primary business outcome inside nested scopes.

## 2. Deterministic Heuristic (Algorithm)
1. Traverse all `ControlBlock` nodes inside each `artifact.Behavior`.
2. **Violation Condition:** Whenever a conditional node has a non-nil `ElseBranch`, `else if` included, report a violation where the branch after the `else` keyword starts.
3. **`else if` chains:** every `else` of a chain is a violation of its own. `if a {} else if b {} else {}` reports two.
4. **Where conditionals are looked for:** everywhere in the behavior, including the clauses of a `switch` or `select`, bare blocks, labeled statements and the bodies of function literals (closures). The initializer of a package-level variable (`var handle = func() { ... }`, a table of handlers) is a `Behavior` named after the variable, so the literals written there are inspected too.

## 3. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

- `enabled` (bool, default: `true`)
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.

There is no option to allow `else if`.

## 4. Refactoring Guide (For AI Agents & Developers)
Use **Guard Clauses** (early return) for validation/edge cases, or **Polymorphism / Strategy** when branching on object types or states.

### ❌ Violation Example
```go
func Discount(user User) float64 {
    if user.IsVIP() {
        return 0.20
    } else { // Violation!
        return 0.05
    }
}
```

### ✅ Compliant Example
```go
func Discount(user User) float64 {
    if user.IsVIP() {
        return 0.20
    }
    return 0.05
}
```
