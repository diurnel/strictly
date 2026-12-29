# Project Guidelines — strictly

## 1. Core Identity & Mission
**Module:** `github.com/diurnel/strictly`  
**Purpose:** Deterministic architectural & design guardrail for AI-generated code. Enforce software engineering standards in milliseconds and prevent architectural drift before the PR.

---

## 2. Hard Technical Constraints
1. **Zero CGO (`CGO_ENABLED=0`):** The binary MUST compile statically across Linux, macOS, and Windows with `CGO_ENABLED=0`. Use Go's standard library (`go/ast`, `go/parser`) for Go and pure-Go runtimes (such as `wazero` for Tree-sitter WASM grammars) for other languages. Never introduce C compiler dependencies.
2. **Millisecond Speed & Low RAM:** Process files in streaming fashion using bounded worker pools (`runtime.NumCPU()`). All axiom evaluations MUST run in O(N) relative to AST/IR nodes.
3. **Token-Optimized Agent Output:** `--format=agent` MUST emit strictly one line per violation (`<path>:<line>|<severity>|<axiom-id>|<concise-guidance>`) with zero decorative prose to minimize LLM context usage.

---

## 3. Architecture & Naming Rules (Mandatory)
This codebase strictly enforces **Domain-Driven Design (DDD)**, **Screaming Architecture**, and **Vertical Slices**:

1. **Single-Word Go Packages Only:**
   - Every Go package name and directory leaf MUST be a **single lowercase word** (no underscores, hyphens, or camelCase).
   - Good: `artifact`, `trust`, `indentation`, `branching`, `collections`, `cohesion`, `verdict`, `catalog`, `audit`, `golang`.
   - Forbidden: `stranger_trust`, `codeAnatomy`, `train_wreck`.

2. **Screaming Architecture (Zero Technical Suffixes):**
   - Never use technical pattern names in directories, files, or struct names: `domain`, `application`, `infrastructure`, `service`, `repository`, `manager`, `processor`, `handler`, `helper`, `util`, `dto`, `vo`, `parser`, `driver`, `engine`.
   - Always use the project's **Ubiquitous Language**: `Artifact`, `Behavior`, `Chain`, `Block`, `FieldSpec`, `TypeSpec`, `Dialect`, `Axiom`, `Boundary`, `Ceiling`, `Policy`, `Custody`, `Exposure`, `Breach`, `Handling`, `Project`, `Verdict`, `Omission`, `Charter`, `Catalog`, `Audit`. `GLOSSARY.md` defines them.

3. **Vertical Slice Structure:**
   ```text
   governance/                             # DOMAIN
   ├── inspection/                         # SUBDOMAIN
   │   └── anatomy/                        # BOUNDED CONTEXT
   │       └── artifact/                   # AGGREGATE (artifact.go, behavior.go, chain.go, block.go,
   │                                       #            handling.go, reference.go, project.go)
   ├── axioms/                             # SUBDOMAIN
   │   ├── demeter/                        # BOUNDED CONTEXT
   │   │   └── trust/                      # AGGREGATE + SLICE (boundary.go, exposure.go, detect.go)
   │   └── calisthenics/                   # BOUNDED CONTEXT
   │       ├── indentation/                # AGGREGATE + SLICE (ceiling.go, breach.go, detect.go)
   │       ├── branching/                  # AGGREGATE + SLICE (policy.go, breach.go, detect.go)
   │       └── collections/                # AGGREGATE + SLICE (custody.go, breach.go, detect.go)
   └── compliance/                         # SUBDOMAIN
       └── auditing/                       # BOUNDED CONTEXT
           ├── verdict/                    # AGGREGATE (verdict.go)
           ├── charter/                    # AGGREGATE (charter.go, reads .strictly.yaml; provisions.go, the terms of each axiom)
           ├── catalog/                    # READ MODEL (catalog.go)
           └── audit/                      # BUSINESS PROCESS (conduct.go, docket.go, reach.go)
   dialects/                               # Language translators -> artifact.Artifact
   knowledge/                              # Embedded Markdown specs (//go:embed)
   cmd/strictly/                           # The command line
   ```

4. **Strict Dependency Boundaries:**
   - `governance/inspection/anatomy/artifact` imports Go standard library ONLY.
   - `governance/axioms/...` imports `artifact` and Go standard library ONLY.
   - `dialects/...` imports `artifact` and parsing libraries ONLY (NEVER `governance/axioms`).
   - `governance/compliance/auditing/audit` orchestrates `dialects`, `axioms`, `charter`, and `verdict`.

---

## 4. Spec-Driven Rule Engineering
- **Project Code Only:** An axiom judges code of the project. External libraries are never read and never judged, and a value whose type lives outside the project is not held to the axiom: what is asked of it follows a design the project does not govern.
- **No Axiom Without Knowledge:** Never implement an axiom in `governance/axioms/` without first creating its corresponding academic/technical specification in `knowledge/<category>/<axiom-slug>.md` following `knowledge/_template.md`.
- **Structural Definitions Over Heuristics:**
  - *Fluent Interfaces* are identified structurally when a method returns its own receiver type (the `Result` of a `Behavior`'s `Signature` names the type of its `Receiver`), NEVER via hardcoded method name prefixes.
  - *Law of Demeter* allows direct field delegation on the receiver (`c.wallet.Deduct()`), flagging only deeper chains (`c.wallet.GetPocket().Deduct()`) or stranger traversals (`customer.GetWallet().Deduct()`).

---

## 5. Verification Checklist (Run Before Completing Any Task)
Before finishing any task, Junie MUST run and pass all checks:
1. `go test -race ./...` — All unit tests must pass without race conditions.
2. `make build` — Compiles static binary `bin/strictly` with `CGO_ENABLED=0`.
3. `make dogfood` — Strictly auditing itself; it must print `APPROVED`. Refactor any reported design violations before finishing.
4. `make lint` — The linters and formatters in `.golangci.yml`: complexity budget (cyclomatic and cognitive, 10 each), the dependency boundaries above (`depguard`), doc comments on exported names and formatting. `make fmt` fixes formatting; `make check` runs every check. The linters are a gate: never disable one with a `//nolint` comment (see "The lint gate" in `AGENTS.md`).
5. Review the documentation as described in `AGENTS.md` ("Documentation review").

