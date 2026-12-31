---
name: add-dialect
description: Add support for a new programming language dialect (e.g., TypeScript, Python, Rust, Java) while preserving CGO_ENABLED=0 and pure Go portability.
---

# Skill: Add a Programming Language Dialect

Use this skill when adding support for parsing and inspecting a new programming language.

## Technical Constraints
1. **Zero CGO (`CGO_ENABLED=0`):** Never import C-based Tree-sitter bindings (`go-tree-sitter`). All dialects MUST compile cleanly with `CGO_ENABLED=0` across Linux, macOS, and Windows.
2. **Pure Go Execution:** Use native Go AST libraries (for Go) or `wazero` (pure Go WebAssembly runtime) executing Tree-sitter `.wasm` grammars for external languages.
3. **Single-Word Package:** Place the dialect under `dialects/<language>/` using a single lowercase word (e.g., `dialects/typescript`, `dialects/python`, `dialects/rust`).

## Implementation Steps
1. **Translate Syntax to `artifact.Artifact`:**
   Implement `Inspect(path string, src []byte) (*artifact.Artifact, error)` mapping language constructs to:
   - `TypeSpec` (name, visibility, size and location, with what the type is in its `Definition`: underlying shape, alias, type parameters, fields and the methods of an interface) and `FieldSpec` (its `Type` as a `Reference` and its `Kind`: exported, unexported or embedded). Sizes are lines of code, as SonarQube's `ncloc` counts them: the `LineCount` of a `TypeSpec` and the `Lines` of a `Body` leave out blank lines and lines that hold only a comment, and a line with code and a trailing comment counts. See `knowledge/calisthenics/small-entities.md`.
   - `Behavior` (functions/methods and the initializers of package-level variables, named after the variable). Its `Signature` holds the `Receiver` (type, alias and type parameters), the visibility, the `Inputs` and the `Result`, so structural fluent interfaces (a method whose `Result` names its `Receiver` type) work automatically; each of the `Inputs` carries the written `Primitive` (also behind a pointer; empty for a variadic parameter or a type that is no primitive) and the `Pointers` that stand before its type (1 for `*int`, 0 for `int`); its `Body` holds the line count, the `Blocks`, the `Chains` and the `Accessor`; its `Traffic` holds what it does with collections (see below).
   - `Block` (`BlockIf`, `BlockLoop`, `BlockSwitch`, `BlockSelect`, and the `ElseBranch`, located where the statement after the `else` keyword starts) for Object Calisthenics and complexity metrics. The clauses of a switch and the bodies of closures are not levels of their own; see `knowledge/calisthenics/one-level-indentation.md`.
   - `Chain` (`Initiator`, `IsPackageCall`, `Steps`, `Route`, `At`) for Law of Demeter: chains with a call, chains of two or more field reads, and the ones inside call arguments and closures. `Route` is the chain as an `Access`: the type it starts at and each hop written as a read (`wallet`) or a call (`Wallet()`).
   - The `Traffic` of each `Behavior`: `Handling` (`Kind`, `Subject`, `At`), `Intake` (what a behavior does to its own parameters), `Handover` (fields passed as arguments), `Forward` (parameters passed on) and `Yields` (the field or variable returned as it is); with the `Variables` of the `Artifact`'s `Contents`, the `Methods` of interfaces and the `Result` of each `Signature`, they serve First-Class Collections. Fill the `Imports` of the `Contents` and the `PackageName` so the `Project` can resolve types across files, and the `Role` (`Generated`, `Test`) so generated files are left unjudged and tests do not count toward sizes. The functions of the language's standard library that walk or change a Collection they receive are the dialect's Toolkit (`dialects/golang/toolkit.go`): record a `Handling` for each Collection passed to one of them.
2. **Normalize Module/Package Imports:**
   Mark standard library or imported module prefixes with `IsPackageCall = true` so namespace calls (e.g., `os.path.join`, `Math.max`) do not trigger false Law of Demeter violations.
3. **Unit Tests (`<language>_test.go`):**
   Test type extraction, fluent method detection (`self`/`this` return), nested control blocks, `else` branches, and method call chains.
4. **Register Extension:**
   Wire the file extension(s) into `governance/compliance/auditing/audit` (`conduct.go` discovers the files, `docket.go` inspects them, `reach.go` reads the rest of the Project).
