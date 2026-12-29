## Agent skills

### Issue tracker

Issues are tracked in GitHub Issues. See `docs/agents/issue-tracker.md`.

### Triage labels

Unlabelled issues need triage; other states use the configured GitHub labels. See `docs/agents/triage-labels.md`.

### Domain docs

Use the single-context layout. See `docs/agents/domain.md`.

### Code rules

- **English.** Code, comments, documentation and commit messages are written in English. Issue #12 translates the old Portuguese comments.
- **Tests.** Every acceptance criterion of the linked issue has a test. So does every new branch of behaviour the change adds, such as a fallback or a widening of what is audited.
- **Errors.** An error is returned or reported. It is discarded only when the failure itself means something, and a comment beside the discard says what, as `auditedAt` does for a target that did not exist then. A change that widens or narrows what is audited fails or reports; it never loses information silently.
- **Owner types.** A value changes through the type that owns it. Git runs through `worktree`. A value of another type is not written two levels deep: write `count(root, path, found)`, not `found.At.Path = ...`.

### Commit messages

Write commit messages in this format:

- Subject: imperative, capitalized, no trailing period, about 50 characters and never over 60. It completes "If applied, this commit will …".
- A blank line, then a body when needed: why and what, not how. Wrap at 72 characters, with blank lines between paragraphs.
- Bullets start with `- `; continuation lines indent two spaces and keep the 72-character margin.

```
Track pending work in GitHub issues

HANDOFF.md repeated what README.md, BOOTSTRAP.md and GLOSSARY.md
already say, and listed pending work that now lives in issues, where
it has status, dependencies and a close.

- Remove HANDOFF.md
- Point AGENTS.md, README.md and BOOTSTRAP.md to the GitHub issues for
  the work left, with #2 mapping the self-audit
```

### Pull requests

Work reaches `main` through a pull request:

- It links its issue with `Closes #N` and fills in `.github/pull_request_template.md`.
- It is merged by squash, so its commits need not be tidy.
- Update a branch by rebasing it onto `main`, never by merging `main` into it.

### Before committing

Run both checks and commit only when both pass:

- `make lint` — the linters and formatters in `.golangci.yml`: complexity budget (10 cyclomatic, 10 cognitive), dependency direction between packages, correctness, idiom, doc comments and the formatting check. `make fmt` fixes formatting; `make help` lists every target.
- `make dogfood` — Strictly auditing its own code; it must print `APPROVED`.

`make check` runs these two plus `go vet` and the tests with the race detector.

Fix what they report instead of raising a limit or disabling a linter or an axiom. If a check cannot run, say so and do not commit.

### The lint gate

The linters in `.golangci.yml` are a gate: a rule of the project that every line of code passes, not advice a line may opt out of.

- A linter MUST NOT be disabled by a comment in the code. No `//nolint`, in any form, with or without a reason. `make lint` fails when it finds one.
- When a finding appears, reshape the code until the linter has nothing to report. The finding usually points at something that can be expressed better.
- When a linter is wrong for the code base as a whole, change its settings in `.golangci.yml` and write the reason next to the setting. That is a decision about the gate, made once and visible to everyone, never an exception for one line.

The `pre-commit` hook in `.githooks` runs the same two checks. Git does not enable versioned hooks on clone, so run `make install-githooks` once after cloning.

The `check` workflow in `.github/workflows/check.yml` runs `make check` on every push to `main` and on every pull request.

### Documentation review

Every change ends with a review of the documentation, before the commit. Read each document the change could have made false and update it in the same commit; when nothing needs to change, say so in your final report instead of skipping the review.

| If the change touches | Review |
|---|---|
| What an axiom detects, ignores or accepts as configuration | Its specification in `knowledge/<category>/`, including the blind spots and the parameters the audit actually reads |
| A domain term: added, renamed or given a new meaning | `GLOSSARY.md` |
| The CLI, the exit codes, `.strictly.yaml` or how an audit behaves | `BOOTSTRAP.md` (section 3), `README.md` and the usage text in `cmd/strictly/main.go` |
| Packages, their layout or their dependencies | `.junie/guidelines.md`, `BOOTSTRAP.md` (section 2) and `.agents/skills/` |
| What is done and what is left | The matching GitHub issue and its map (#2 for the self-audit), updated or closed, and `BOOTSTRAP.md` (section 4) |
| The checks, the linters, the hooks, the CI workflow or the Makefile | This file, `README.md` (Development), `.junie/guidelines.md` (section 5) and `.agents/skills/strictly-dogfood/SKILL.md` |

A specification states only what the audit does. A behavior that is planned but not implemented is written as not implemented, never as a rule or a parameter.
