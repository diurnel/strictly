# BOOTSTRAP.md — Strictly Architectural & Implementation Guide

## 1. Project Identity & Mission
**Repository:** `github.com/diurnel/strictly`  
**Description:** Deterministic architectural & design guardrail for AI-generated code. Enforce your standards in milliseconds and prevent architectural drift before the PR.

### Core Non-Negotiable Constraints
1. **Zero CGO (`CGO_ENABLED=0`):** Static cross-platform compilation using Go standard library (`go/ast`, `go/parser`) for Go and `wazero` (pure Go WebAssembly) for future multi-language Tree-sitter grammars.
2. **Low Memory & Millisecond Execution:** Bounded worker pools (`runtime.NumCPU()`), streaming file discovery, and `O(N)` single-pass AST/IR evaluation.
3. **Token-Optimized Agent Output:** `--format=agent` outputs strictly `<path>:<line>|<severity>|<axiom-id>|<actionable-guidance>` (~15 tokens per violation).
4. **Spec-Driven Rule Engineering:** No axiom is implemented without a corresponding academic/technical Markdown spec in `knowledge/` embedded via `//go:embed`.
5. **Project Code Only:** An audit judges the code of the project and nothing else. External libraries (the standard library, dependencies, vendored trees) belong to another person, company or community: they are never read and never judged. Generated files are written by a program and are not judged either, and what a project is forced to write by their design (a field it must read, a chain of calls a builder demands) is not held against the project.

---

## 2. Architectural Style (DDD + Screaming Architecture + Vertical Slices)
- **Screaming Architecture:** Zero technical suffixes or layer names (`domain`, `application`, `infrastructure`, `service`, `repository`, `dto`, `parser`, `engine`). Every directory and type speaks the ubiquitous language of code governance.
- **Single-Word Go Packages:** Every package name MUST be a single lowercase word without underscores or camelCase (e.g., `artifact`, `trust`, `indentation`, `branching`, `collections`, `cohesion`, `verdict`, `catalog`, `audit`, `golang`).
- **Vertical Slices Hierarchy:**
  ```text
  DOMAIN (governance/)
  └── SUBDOMAIN (inspection/, axioms/, compliance/)
      └── BOUNDED CONTEXT (anatomy/, demeter/, calisthenics/, auditing/)
          ├── AGGREGATE (artifact/, trust/, indentation/, branching/, collections/, primitives/, naming/, size/, state/, encapsulation/, charter/, verdict/)
          │   ├── AGGREGATE ROOT
          │   ├── ENTITIES
          │   ├── VALUE OBJECTS
          │   └── ACTIONS (slices: inspect.go, detect.go, issue.go)
          ├── READ MODEL (catalog/)
          └── BUSINESS PROCESS (audit/: conduct.go, docket.go, reach.go)
  ```

---

## 3. Agreed Rule and Audit Behavior

Use [Object Calisthenics em Golang](https://eltonminetto.dev/post/2019-06-01-object-calisthenics-golang/#first-class-collections) as a reference, subject to the project-specific decisions below. In particular, the article does not recommend a two-field limit for Go; this project retains it as an opt-in rule.

### First-Class Collections

Implemented as `calisthenics/first-class-collections`. Its specification, `knowledge/calisthenics/first-class-collections.md`, is the source of truth; the decisions behind it are:

1. **Default:** A collection field may coexist with other fields. Initialization, replacement, `len` and `cap`, nil comparison, reads by index or key and delegation to the field are allowed. Mutations, aggregations and iteration belong to the dedicated collection type, not to an enclosing type or other caller, including operations through local aliases.
2. **Restrictive:** Apply the default-level checks and additionally require a direct collection field to be the struct's only field, even when it is not manipulated. This also applies to configured dedicated structs with auxiliary fields and to transport structs. A pointer to a direct slice is subject to the same isolation rule.

A defined collection type such as `type Items []Item` can serve as a dedicated collection type with its own methods. A type alias such as `type Items = []Item` does not create a dedicated type and counts as a direct collection for isolation. A struct whose only field is a collection is recognized automatically as dedicated; a dedicated struct with additional fields must be declared in project configuration. Configured structs are identified by Go import path and type name, and a configured type that does not exist in the project is rejected.

Collection declarations are resolved across files and packages within the project, including packages outside the audit target; external libraries are never read. Within a function, the analysis follows local aliases, range variables, indexed elements and the results of functions and methods declared in the project, respecting lexical scope. A field passed as an argument to a function or method of the project is followed through every function it is passed on to: what any of them does to that parameter counts at the call. A function that returns a collection field as it is yields it, so handling the result is handling the field. Package-level variables that hold a collection are judged like fields.

### Opt-in Axioms

The other rules of Object Calisthenics are opt-in: they stay off until the project sets `enabled: true` for them, or the command line names them. Each has its specification in `knowledge/calisthenics/`.

| # | Axiom | What it reports | Parameters |
|---|---|---|---|
| 3 | `calisthenics/wrap-primitives` | Two or more parameters of an exported function or method that share one primitive type, pointers included (`*int` with `*int`, not with `int`; `byte` counts as `uint8`, `rune` as `int32`). Variadic parameters, fields and 8 standard-library interface methods (`sort.Interface`, `image`, `image/draw`, `go/types`) are not judged; aliases are not resolved. | none |
| 6 | `calisthenics/no-abbreviations` | A declared name (type, field, function, method, parameter) that is too short or holds a known abbreviation. Receivers and local variables are not judged. | `min_length` (`3`), `allowed`, `forbidden` |
| 7 | `calisthenics/small-entities` | A type that, with its methods, has more lines of code than the limit (comments and blank lines left out), and a package with more files than the limit. | `max_lines` (`100`, in lines of code), `max_files` (`10`) |
| 8 | `calisthenics/max-instance-variables` | A struct with more fields than the limit, applied to every inspected struct without exceptions. | `max_fields` (`2`) |
| 9 | `calisthenics/no-getters-setters` | A method whose whole body returns one field of its receiver or stores one parameter in it, whatever its name. | none |

Rule 5 (one dot per line) is covered by `demeter/train-wreck`.

### Configuration and Selection

- `.strictly.yaml` lives at the Git repository root. Outside a Git repository, it is looked up in the target directory, or the target file's directory.
- Without a configuration file, the built-in defaults apply. Configuration is written per axiom, under `axioms.<id>`: `enabled` (default `true`, and `false` for the opt-in axioms), `severity` (see Severities below) and `tests` (see below) for every axiom, plus `level` (`default` | `restrictive`) and `dedicated` (list of `<import path>.<TypeName>`) for first-class collections, `max_depth` (default `1`) for the train wreck and for one level of indentation, and the parameters of the opt-in axioms listed above.
- `tests` (bool, default `false`) at the top of the file is the default for every axiom: whether it judges `_test.go` files. `tests` under an axiom overrides it for that axiom; an axiom that sets none follows the top. A violation in a test file has the severity of its axiom, as in production code. Test files are read when at least one enforced axiom judges them, and left out otherwise. `--only` and `--axioms` choose which axioms are enforced and keep each axiom's `tests`. A value that is not a boolean, at the top or under an axiom, is an error. An external test package (`package cart_test`) is a package of its own: it may declare the same names as the package it tests.
- Decoding is strict: an unknown key, axiom, parameter, level or severity, and a dedicated type that does not exist, are errors. Nothing is silently replaced by a default.
- An explicit `--axioms` selection adds to the configured one and never takes an axiom away: it switches on an opt-in axiom and brings back one the configuration disables. A category (`calisthenics`) names every axiom under it, and `--axioms=all` names every axiom, the opt-in ones included. A selection that names no axiom is an error.
- `--only=id1,id2` enforces the axioms it names and no other, whatever the configuration says, opt-in axioms included. It takes ids and categories, and cannot be combined with `--axioms`.

### Severities

Every violation carries the severity of its axiom: `error`, `warning` or `notice`. The default is the `default_severity` in the frontmatter of the axiom's specification, read by `catalog`; it is `error` for every axiom today. A project sets another under the axiom in `.strictly.yaml` (`severity: warning`). A spec whose `default_severity` is not one of the three fails the tests of the catalog.

| Severity | Reported | Rejects (exit `1`) |
|---|---|---|
| `error` | yes | yes |
| `warning` | yes | only with `--fail-on=warning` |
| `notice` | yes | never |

- `--fail-on` takes `error` (the default) and `warning`. Any other value is a usage error and exits `2`.
- `--fail-on-warning` is the same as `--fail-on=warning`, written as a plain flag. It can be combined with `--fail-on=warning`; with `--fail-on=error` it is a usage error that names both flags and exits `2`. `--fail-on-warning=false` counts as not given.
- A violation that does not reject is still reported, in both formats, and counted in the summary line.
- The human format writes each violation as `[<severity>] [<axiom-id>] <path>:<line>:<column> — <guidance>`; the agent format as `<path>:<line>|<severity>|<axiom-id>|<guidance>`.
- The summary line keeps `APPROVED: N artifacts inspected in T with 0 violations.` when nothing was found. Otherwise it counts each severity: `APPROVED: N artifacts inspected in T with 0 error(s), 2 warning(s), 5 notice(s).`, `REJECTED: 3 error(s), 1 warning(s), 0 notice(s) across N artifact(s) in T.`, and `INCOMPLETE: ...` in the same form.
- The severity applies the same way to what `--diff`, `--diff=new`, `--since`, `--only` and `--axioms` report.

### Incomplete Audits

A file that cannot be read or parsed does not stop the audit. It becomes an Omission of the Verdict, with the file and the cause, and the remaining files are inspected. The same holds for a file read only to resolve types.

- An audit with omissions never reports `APPROVED`. With no violation that rejects it prints `INCOMPLETE` and exits `2`; with one it prints `REJECTED`, exits `1`, and still lists the omissions.
- The count of inspected files excludes the omitted ones.
- A generated file, one that carries the line `// Code generated ... DO NOT EDIT.` before its package clause, is not judged and is not counted: nobody in the project wrote it. The types it declares are still read to resolve the code that uses them.
- A target with nothing to inspect (a path that holds no Go file, or only files the audit leaves out) is an error and exits `2`: an audit that judged nothing is never an approval. When no axiom is enabled, once `.strictly.yaml` has been read and `--only` and `--axioms` applied, no file is read and there is no verdict: the human format writes `warning: no axiom is enabled: nothing can be judged` to stderr, the agent format the line below, and the exit code is `0`. An invalid configuration or an unknown axiom still exits `2`.
- The human format writes omissions to stderr. The agent format writes them to stdout as `<path>:1|error|audit/incomplete|not inspected: <cause>`: `error` because an incomplete audit is never an approval. With no axiom enabled, the agent format writes only `<target>:1|warning|audit/unjudged|no axiom is enabled: nothing can be judged` to stdout, where `<target>` is the path as written on the command line, or `.` when none is given.
- Like the Go tool, the audit does not walk `vendor`, `node_modules`, `bin`, `testdata`, nor directories whose name starts with a dot or an underscore. The directory given as the target is always walked.

### Exit Codes

| Code | Meaning |
|---|---|
| `0` | Approved: everything was inspected and no violation reaches the `--fail-on` threshold (`error` by default). Also when no axiom is enabled: no file is read, and the warning above is shown instead of a verdict |
| `1` | Rejected: at least one violation reaches the threshold |
| `2` | Bad usage, an audit that could not run (a target with nothing to inspect included, unless no axiom is enabled), or an incomplete audit with no violation that reaches the threshold |

Flags of `check` may come before or after the path.

### Changed Files Only

`strictly check --diff [path]` judges only the files under the path that changed since the last commit: modified, staged or not yet tracked, as Git reports them. It is meant for a pre-commit hook and for the loop of an AI agent.

- `--diff` (or `--diff=files`) judges each changed file whole and nothing else. It is the fastest, and it reports the violations those files already had.
- `--diff=new` reports only the violations the change brought. It audits the whole target as it is now and as it was at the commit the changes are counted from, under the configuration of today, and drops every violation that was already there. A violation is the same when it has the same file, axiom and guidance; its line may have moved. Because both audits judge everything, a violation is found in a file that did not change when its cause is in another.
- `--diff=new` follows file and directory moves that Git detects as renames. A file renamed and changed so much that it falls below Git's similarity threshold (50% by default) is not recognized, and its violations count as new.
- When a file has more violations with the same axiom and the same guidance than before, nothing tells the new ones from the old ones, so every one of them is reported, old ones included. The guidance names the function or type, so this happens only within one declaration: a second `else` added to a function that already had one reports both. A target that did not exist at that commit has every violation new, except in the files Git recognizes as moved into it.
- `--since=<commit>` counts the changes from where the current branch left that commit (a branch, a tag or a hash) instead of from the last commit, so that `--diff=new --since=origin/main` reports what a pull request brings. Alone, it implies `--diff`.
- The same files are left out as in a full audit: test files (unless at least one enforced axiom judges test files), generated files and the directories that are never walked. With no axiom enabled, `--diff`, `--diff=files` and `--diff=new` compare nothing: the warning above is shown and the exit code is `0`.
- When nothing changed, the audit approves with `0 artifacts` and exits `0`; with no axiom enabled it shows the warning above instead of a verdict, also exiting `0`.
- Outside a Git repository, or in one without a commit, it is an error and exits `2`; with no axiom enabled Git is not consulted, and the warning above is shown with exit code `0`.

### Known Gaps

- Each specification lists the blind spots of its own axiom.

---

## 4. Work Status

Done:

- The inspection model carries types, fields, imports, call chains, control blocks, collection handlings and function results; the `Project` resolves types across files and packages.
- Axioms enabled by default: `demeter/train-wreck`, `calisthenics/one-level-indentation`, `calisthenics/no-else`, `calisthenics/first-class-collections`. Opt-in axioms: `calisthenics/wrap-primitives`, `calisthenics/no-abbreviations`, `calisthenics/small-entities`, `calisthenics/max-instance-variables`, `calisthenics/no-getters-setters`.
- The knowledge base is embedded and served by `catalog`; a test enforces 1:1 parity between specifications and implemented axioms.
- `.strictly.yaml`, severities per axiom with `--fail-on`, incomplete audits and the exit codes above.
- Strictly passes its own audit (`make dogfood`) and golangci-lint (`make lint`: complexity budget, dependency direction between packages, correctness, idiom and doc comments); a `pre-commit` hook runs both. The `check` workflow in `.github/workflows` runs `make check` on every push to `main` and on every pull request.

All nine rules of Object Calisthenics are covered. Strictly holds its own code to every axiom: its `.strictly.yaml` writes each of the nine with `enabled: true`, the four default axioms at their defaults, and the opt-in `calisthenics/no-getters-setters`, `calisthenics/no-abbreviations`, `calisthenics/max-instance-variables` (with `max_fields: 5`, as an `error`), `calisthenics/small-entities` (with its default limits of 100 lines of code and 10 files, as an `error`) and `calisthenics/wrap-primitives` (as an `error`). Its `.strictly.yaml` sets `tests: true` at the top and no `tests` under any axiom, so Strictly audits its test files with every axiom it enables, at the production severity.

What is left, and the decisions still open, lives in the GitHub issues of `diurnel/strictly`. Issue #2 records the decisions that brought Strictly to every axiom, its test files included.
