---
id: calisthenics/no-getters-setters
category: calisthenics
default_severity: error
default_enabled: false
ir_requirements:
  - Behavior
  - Accessor
  - Project
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Hunt, A., & Thomas, D. (1998). Tell, Don't Ask. IEEE Software column, The Pragmatic Programmers."
  - "Holub, A. (2003). Why getter and setter methods are evil. JavaWorld."
---

# Object Calisthenics #9: No Getters, Setters or Properties

## 1. Abstract & Theoretical Foundation
- **Core Concept:** An object is told what to do; it is not asked for its data so that someone else can decide. A method that only hands a field out, or only stores a value in it, exposes the field as surely as making it public, and moves the behavior that belongs to the object into its callers.
- **Mental Model (The Vending Machine):** You do not open a vending machine, count its stock and take a can. You ask for a drink, and the machine checks the stock, takes the money and gives the change. A machine with a door that anyone opens has no rules left.
- **Why it matters for AI-generated code:** AI assistants generate a getter and a setter for every field by reflex. The struct becomes a record with ceremony, and its invariants are enforced, differently, by each caller.

## 2. Deterministic Heuristic (Algorithm)
The axiom looks at what a method does, never at its name.
1. Traverse every method (a `artifact.Behavior` with a named receiver) of the audited `artifact.Artifact`.
2. A method is a **getter** when it takes no parameter and its whole body is one statement that returns one field of its receiver: `return c.owner`, also written `return &c.owner`, `return *c.owner` or in parentheses.
3. A method is a **setter** when its whole body is one statement that assigns one of its parameters to one field of its receiver: `c.owner = owner`.
4. The field must be declared by the receiver's type. The fields of the type are resolved through the `Project`, within the Artifact's own package: a type and its methods may be declared in different files.
5. **Violation Condition:** the method is a getter or a setter. Report at the method declaration.
6. **Complexity:** $O(N)$ over the methods declared in the file.

## 3. Known Exceptions & False Positives (Edge Cases)
These **MUST NOT** trigger a violation:
- **A method that does anything else:** one that validates before it stores, computes what it returns (`return c.price * c.quantity`), returns a copy (`return slices.Clone(c.items)`) or calls another method.
- **A method value or a promoted field:** `return c.Inner.name` and the fields of embedded types are not fields declared by the receiver's type.
- **Functions without a receiver**, constructors included.
- **Methods with an unnamed receiver** (`func (Cart) Kind() string`): they cannot read a field.

Known blind spots, by design of the syntactic analysis:
- A method that an interface requires cannot be told apart from one written by habit: a getter that exists to satisfy `fmt.Stringer`-like interfaces of the project is reported.
- An accessor written in more than one statement (`v := c.owner; return v`) is not recognized.
- Exported fields are not reported: the axiom judges methods.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/no-getters-setters:
    enabled: true
```

- `enabled` (bool, default: `false`): the axiom is opt-in. It applies when the project sets `enabled: true`, or when the command line names it (`--axioms=calisthenics/no-getters-setters`, `--axioms=calisthenics` or `--axioms=all`).
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.

## 5. Refactoring Guide (For AI Agents & Developers)
Find the callers of the getter, see what they do with the value, and move that behavior into the type. Replace a setter with a method that names the change and keeps the rules.

### ❌ Violation Example
```go
func (a *Account) Balance() int { return a.balance }       // Violation: getter
func (a *Account) SetBalance(balance int) { a.balance = balance } // Violation: setter

// The caller decides for the account.
if account.Balance() >= price {
    account.SetBalance(account.Balance() - price)
}
```

### ✅ Compliant Example
```go
func (a *Account) Pay(price int) error {
    if a.balance < price {
        return ErrInsufficientFunds
    }
    a.balance -= price
    return nil
}
```
