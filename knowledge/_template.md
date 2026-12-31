---
id: <category>/<rule-name>
category: <category>
default_severity: error # error | warning | notice
# default_enabled: false # only for an opt-in axiom; remove the line otherwise
ir_requirements:
  - <Required artifact struct/field, e.g., Chain, Block, TypeSpec>
references:
  - "<Author(s) (Year). Title. Publication/Publisher.>"
---

# <Rule Human-Readable Name>

## 1. Theoretical Foundation & Motivation
- **Core Concept:** Formal definition of the principle or metric.
- **Why it matters (especially for AI-generated code):** Explain the structural failure mode this prevents (e.g., tight coupling, high cognitive load, hidden dependencies).

## 2. Deterministic Heuristic (Algorithm)
Step-by-step specification of how the rule evaluates the language-agnostic `artifact` model. State where the rule looks, so that nothing is silently left out.
1. Target nodes inspected (e.g., `artifact.Behavior` -> `artifact.Block` -> `artifact.Chain`).
2. Exact mathematical or structural condition that triggers a violation.
3. Complexity target (must be $O(N)$ relative to AST/IR nodes).

## 3. Known Exceptions & False Positives (Edge Cases)
Explicitly list patterns that look similar syntactically but **MUST NOT** trigger a violation (or require configurable flags):
- **Exception 1:** Description and rationale.
- **Exception 2:** Description and rationale.

Also list the known blind spots: code the rule cannot judge because of how it analyses the source.

## 4. Configuration Parameters
List configurable thresholds exposed in `.strictly.yaml`, under `axioms.<id>`. List only parameters the audit actually reads:
- `enabled` (bool, default: `true`; `false` for an opt-in axiom)
- `severity` (`error` | `warning` | `notice`, default: the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `<param_name>` (<type>, default: `<value>`): Description.

## 5. Refactoring Guide (For AI Agents & Developers)
Concise, actionable pattern showing how to resolve the violation without altering behavior.

### ❌ Violation Example
```<lang>
// Minimal snippet demonstrating the anti-pattern
```

### ✅ Compliant Example
```<lang>
// Minimal snippet demonstrating the refactored design
```

