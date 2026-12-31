---
id: calisthenics/no-abbreviations
category: calisthenics
default_severity: error
default_enabled: false
ir_requirements:
  - TypeSpec
  - FieldSpec
  - Behavior
  - Input
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Martin, R. C. (2008). Clean Code: A Handbook of Agile Software Craftsmanship (Meaningful Names). Prentice Hall."
---

# Object Calisthenics #6: Don't Abbreviate

## 1. Abstract & Theoretical Foundation
- **Core Concept:** A name is written in full. An abbreviation saves typing once and costs a translation at every reading; the urge to abbreviate usually means the name is long because the thing does too much, or is used so often that the code is duplicated.
- **Mental Model (The Doctor's Handwriting):** A prescription written in the doctor's own shorthand is clear to the doctor. The pharmacist guesses. Code is read by pharmacists far more often than it is written by doctors.
- **Why it matters for AI-generated code:** AI assistants reproduce the abbreviations of the code they were trained on (`cfg`, `mgr`, `tmp`, `usrSvc`), mixed with full words for the same concepts. A reader, human or model, then has to learn that `cfg`, `conf` and `configuration` are one thing.

## 2. Deterministic Heuristic (Algorithm)
1. **Names judged:** the names an `artifact.Artifact` declares: types, struct fields, functions, methods, the variables of package-level initializers that hold code, and the parameters of functions and methods.
2. **Words:** a name is split into words at each capital letter that starts one and at each underscore, and the words are compared in lower case: `orderID` is `order`, `id`; `HTTPServer` is `http`, `server`; `max_len` is `max`, `len`.
3. A name that, as a whole and in lower case, is in the **allowed** words is accepted.
4. **Violation Condition (too short):** the name has fewer than `min_length` characters (default `3`).
5. **Violation Condition (abbreviation):** one of its words is a known abbreviation or one the project forbids, and is not allowed. Report the first such word.
6. Report at the declaration of the name.
7. **Known abbreviations:** `acc`, `addr`, `args`, `arr`, `attr`, `attrs`, `btn`, `buf`, `calc`, `cfg`, `cnt`, `conf`, `ctrl`, `cur`, `curr`, `desc`, `dst`, `elem`, `fn`, `idx`, `impl`, `mgr`, `msg`, `num`, `obj`, `param`, `params`, `pkg`, `prev`, `proc`, `ptr`, `pwd`, `req`, `resp`, `ret`, `src`, `srv`, `str`, `svc`, `tmp`, `usr`, `util`, `utils`, `val`.
8. **Allowed short names:** `as`, `at`, `by`, `db`, `do`, `go`, `id`, `in`, `io`, `ip`, `is`, `no`, `of`, `ok`, `on`, `or`, `os`, `to`, `up`.
9. **Complexity:** $O(N)$ over the characters of the declared names.

## 3. Known Exceptions & False Positives (Edge Cases)
These **MUST NOT** trigger a violation:
- **The names Go gives some types:** a parameter named as the community of the language names it for its type of the standard library is accepted, also behind a pointer and under an import alias: `t` for `testing.T`, `b` for `testing.B`, `f` for `testing.F`, `m` for `testing.M`, `tb` for `testing.TB`, `r` for `net/http.Request` and `io.Reader`, `w` for `net/http.ResponseWriter` and `io.Writer`. The same name for any other type (`r io.Writer`, `t string`) is judged like any other.
- **Receivers:** a one-letter receiver (`func (c *Cart)`) is the idiom of the language and is not inspected.
- **Local variables, named results and the variables of loops** are not inspected: a short name in a short scope is read next to its declaration.
- **Unnamed and blank parameters** (`_`) name nothing.
- **Embedded fields** carry the name of their type, judged where the type is declared.
- **Widely used short words** that are not in the list of known abbreviations: `ctx`, `err`, `env`, `dir`, `doc`, `max`, `min`, `len`.

Known blind spots:
- The axiom knows lists, not language: an abbreviation that is on no list (`cust`, `qty`) is accepted, unless the project forbids it.
- The second half of the original rule, that a name of more than two words hides a misplaced responsibility, is not judged.
- The names Go gives types are a fixed list: a convention of another package (`w` for a `bufio.Writer`) is not known, and the list is not configurable; `allowed` accepts a name for every type.
- Package names, constants, package-level variables that hold data, type parameters and the methods an interface declares are not inspected.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/no-abbreviations:
    enabled: true
    min_length: 3
    allowed:
      - tx
    forbidden:
      - qty
```

- `enabled` (bool, default: `false`): the axiom is opt-in. It applies when the project sets `enabled: true`, or when the command line names it (`--axioms=calisthenics/no-abbreviations`, `--axioms=calisthenics` or `--axioms=all`).
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `min_length` (int, default: `3`): the fewest characters a name may have without being allowed. A value below `1` is rejected.
- `allowed` (list of words, default: empty): words the project accepts, added to the allowed short names. An allowed word is accepted as a whole name and as a word inside one, whatever the other lists say.
- `forbidden` (list of words, default: empty): abbreviations the project rejects, added to the known ones.

## 5. Refactoring Guide (For AI Agents & Developers)
Write the word in full. When the full name is uncomfortably long, look at what it names: it is doing two things, or it is repeating the name of its package or of its type.

### ❌ Violation Example
```go
type UsrMgr struct{ cfg Config } // Violation: 'usr', then field 'cfg'

func (m *UsrMgr) Send(msg string, n int) {} // Violation: 'msg', then 'n'
```

### ✅ Compliant Example
```go
type Users struct{ settings Settings }

func (u *Users) Notify(message Message, attempts Attempts) {}
```
