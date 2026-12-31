---
id: calisthenics/max-instance-variables
category: calisthenics
default_severity: error
default_enabled: false
ir_requirements:
  - TypeSpec
  - FieldSpec
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Martin, R. C. (2008). Clean Code: A Handbook of Agile Software Craftsmanship (Cohesion). Prentice Hall."
---

# Object Calisthenics #8: No Classes With More Than Two Instance Variables

## 1. Abstract & Theoretical Foundation
- **Core Concept:** A type holds at most two instance variables. Every further field is a sign that the type gathers more than one concept, and that some of its fields change together and deserve a type of their own.
- **The Exercise:** Jeff Bay proposed Object Calisthenics as training, not as a production law: write a small project under all nine rules, and the constraints retrain the design intuition that carries over to code written without them. Rule 8 trains one question: *which of these fields answer the same question and change together?* With two fields a type has only two shapes: (1) one value and the behavior around it, or (2) the coordination of two collaborators. A large type fits neither, so the constraint forces you to find the concepts hidden in it and name them.
- **Mental Model (The Glove Compartment):** A glove compartment that holds the manual and the registration is easy to use. One that also holds receipts, cables, sunglasses and a flashlight makes every search a rummage. Small containers, each named after what they hold, are found by name instead.
- **Why it matters for AI-generated code:** AI assistants grow a struct one field at a time, feature after feature. No single addition looks wrong, and the type ends as a bag of loosely related data that every method touches a different half of.

## 2. Deterministic Heuristic (Algorithm)
1. Traverse every `artifact.TypeSpec` of the audited `artifact.Artifact` whose underlying type is a struct.
2. Count its declared fields. A declaration with several names (`a, b int`) counts one field per name, and an embedded field counts as one.
3. **Violation Condition:** if the count is greater than `max_fields` (default `2`), emit a violation at the type declaration.
4. **Complexity:** $O(N)$ over the fields declared in the file.

## 3. Known Exceptions & False Positives (Edge Cases)
The axiom judges every inspected struct alike: it does not tell a record from an object, so transport structs, configuration structs and options structs are counted like any other.

- **Records versus objects:** a struct that only carries data, such as an API payload or a database row, has no decision to carry. Splitting it to satisfy the count produces types that take no decision, the exaggeration the rule is criticized for. Keep such a struct flat, and configure the axiom for the code it judges: grade it with `severity: notice`, so the violations are reported and never reject, or set `max_fields` to the number the project accepts.
- **Typical setups:** a gate, `max_fields: 5` with `severity: error`, as Strictly configures it for its own code; and the training, `max_fields: 2` with `severity: notice`, which reports every type the exercise would split without rejecting the audit.

These **MUST NOT** trigger a violation:
- **Types that are not structs:** defined types over a collection, a function, an interface or a primitive declare no field.
- **Anonymous structs** written inside a function or as the type of a field are not type declarations and are not inspected.

Known blind spots:
- The fields a struct receives from an embedded type are not counted; the embedded type counts as one field.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/max-instance-variables:
    enabled: true
    max_fields: 2
```

- `enabled` (bool, default: `false`): the axiom is opt-in. It applies when the project sets `enabled: true`, or when the command line names it (`--axioms=calisthenics/max-instance-variables`, `--axioms=calisthenics` or `--axioms=all`).
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `max_fields` (int, default: `2`): the most fields a struct may declare. A value below `1` is rejected.

## 5. Refactoring Guide (For AI Agents & Developers)
Group the fields by the question each set answers, and give each group a type named after its answer. Move onto that type the behavior that only touches its fields.

The criterion: a new type takes at least one decision that used to live in the bigger type, or in its callers. A type that takes none is a folder, not a concept: undo it. A tree of types is fine when callers ask the root (`address.Label()`) and each level answers for its part; it is wrong when callers walk it (`a.B.C.D`).

### ❌ Violation Example
```go
type Address struct { // Violation: 8 instance variables, and no decision of its own
    Street, Number, Complement, District, City, State, PostalCode, Country string
}
```

### ✅ Compliant Example
```go
type Address struct{ premises Premises; locality Locality }     // which lines, in which order
type Premises struct{ street string; door Door }               // line 1: "Av. Paulista, 1578, apto 42"
type Door struct{ number, complement string }                  // an absent number reads "s/n"
type Locality struct{ district District; postal PostalCode }   // line 2: "Bela Vista, São Paulo/SP, 01310-100"
type District struct{ name string; city City }
type City struct{ name string; state State }                   // "São Paulo/SP"; State is one of the 27 UFs
type PostalCode struct{ country Country; code string }         // the country decides the format

func (a Address) Label() []string { return []string{a.premises.Line(), a.locality.Line()} }
func (p Premises) Line() string   { return p.street + ", " + p.door.String() }
```

When the system starts to carry coordinates (latitude, longitude, altitude, datum, accuracy, source), they answer new questions instead of becoming more fields of the root: where the point lies (`Point` validates the ranges and measures `DistanceTo`), in which reference system (`Datum` compares SIRGAS 2000 with WGS 84 and refuses SAD 69), and how far it can be trusted (`Trust` weighs the accuracy against its `Source`). The old root becomes `PostalAddress`, and the new root `Address{postal PostalAddress; position Position}` coordinates the two.

The full worked example, a Brazilian address as a flat record and grouped for `max_fields: 5` and for `max_fields: 2`, each with and without coordinates, with a method for every decision, is in `governance/compliance/auditing/audit/testdata/address/`; `address_example_test.go` in the same package holds each version to its limit and to the criterion above.
