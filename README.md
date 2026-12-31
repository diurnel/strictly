<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo-light.png">
    <img src="docs/assets/logo-light.png" alt="diurnel/strictly: strict by design, opinionated by principle" width="640">
  </picture>
</p>

<h3 align="center">Stop design drift before it reaches your main branch.</h3>

Your design rules live in review comments and style guides. Reviewers miss some of them, and AI coding agents now write code faster than anyone can review it, so the drift lands.

Strictly turns those rules into a check for Go code. It runs in milliseconds and says where each violation is and how to fix it.

## See it

Two functions of the kind that slip through review:

```go
package cart

type Wallet struct{ balance int }

func (w *Wallet) Balance() int { return w.balance }

type Customer struct{ wallet *Wallet }

func (c *Customer) Wallet() *Wallet { return c.wallet }

func CanPay(customer *Customer, total int) bool {
	return customer.Wallet().Balance() >= total
}

func Total(prices []int, member bool) int {
	total := 0
	for _, price := range prices {
		if member {
			total += price * 9 / 10
		}
	}
	return total
}
```

Strictly rejects both, with the place and the fix, and exits with `1`:

```console
$ strictly check
[error] [demeter/train-wreck] cart/cart.go:12:9 — don't hand your wallet to strangers: 'customer.Wallet.Balance' reaches 2 hops deep (max 1); ask the immediate friend instead
[error] [calisthenics/one-level-indentation] cart/cart.go:18:3 — arrow code detected in 'Total': indentation depth 2 exceeds limit of 1; extract nested block into a cohesive helper

REJECTED: 2 error(s), 0 warning(s), 0 notice(s) across 1 artifact(s) in 483µs.
```

An AI agent gets the same verdict as one line per violation, `<path>:<line>|<severity>|<axiom-id>|<guidance>`:

```console
$ strictly check --format=agent
cart/cart.go:12|error|demeter/train-wreck|don't hand your wallet to strangers: 'customer.Wallet.Balance' reaches 2 hops deep (max 1); ask the immediate friend instead
cart/cart.go:18|error|calisthenics/one-level-indentation|arrow code detected in 'Total': indentation depth 2 exceeds limit of 1; extract nested block into a cohesive helper
```

## Where it fits

**Before every commit.** A commit that brings a new violation is refused. Save this as `.git/hooks/pre-commit` and make it executable:

```sh
#!/bin/sh
strictly check --diff=new
```

Only errors stop the commit; add `--fail-on=warning` for warnings to stop it too. On a code base with no violations yet, `--diff` is stricter: it judges each changed file whole, old violations included.

**In CI on pull requests.** A pull request that brings a new violation fails, whatever the code base already had. Exit `0` approves, `1` rejects, `2` means bad usage, nothing to inspect, or files it could not inspect; with no axiom enabled it exits `0` with a warning instead of a verdict:

```yaml
- uses: actions/checkout@v4
  with:
    fetch-depth: 0   # --since needs the history of origin/main
- uses: actions/setup-go@v5
  with:
    go-version: stable   # Strictly needs Go 1.27 or newer
- run: go run github.com/diurnel/strictly/cmd/strictly@latest check --diff=new --since=origin/main
```

**In an AI agent loop.** The agent fixes its own drift before you see the code. Paste this line into `AGENTS.md` or `CLAUDE.md`:

```markdown
After each edit, run `strictly check --diff=new --format=agent` and fix every line it prints before going on.
```

## Why you can trust the verdict

- **Deterministic.** It reads only syntax, with no model, no type checker and no build: the same code always gets the same verdict.
- **Fast.** Strictly audits its own 50-odd source files in under 40 ms on an Apple M1.
- **Your code only.** External libraries, vendored trees and generated files are never judged, and a chain that reaches into the standard library or an external package is not counted against you.
- **Adoptable gradually.** `--diff=new` ignores the violations already there, and each axiom can be turned off, tuned or made a warning in `.strictly.yaml`; five of the nine axioms are off until you enable them.
- **Every rule explained.** `strictly explain <axiom-id>` prints what an axiom detects, what it accepts and how to fix a violation.

## Install

Strictly needs Go 1.27 or newer and has no CGO.

```sh
go install github.com/diurnel/strictly/cmd/strictly@latest
```

Or from a clone:

```sh
git clone git@github.com:diurnel/strictly.git
cd strictly
make build        # writes bin/strictly
```

## Quick start

```sh
strictly check                          # audit the current directory
strictly check --diff=new               # on an existing code base: only what your change brings
strictly explain demeter/train-wreck    # read why a rule exists and how to comply
```

## Use

```sh
strictly check                      # audit the current directory
strictly check ./internal/billing   # audit one directory or one file
strictly check --diff               # only the files that changed since the last commit
strictly check --diff=new           # only the violations your change brought
strictly check --diff=new --since=origin/main   # the same, for a whole branch or pull request
strictly check --format=agent       # one compact line per violation, for an AI agent
strictly check --fail-on=warning    # warnings reject too, not only errors
strictly check --fail-on-warning    # the same, as a plain flag
strictly axioms                     # list the axioms
strictly explain demeter/train-wreck   # print the specification of an axiom
```

A violation names its severity, the axiom, the file, the line and what to do; [See it](#see-it) shows both formats.

Each axiom has a severity, `error` unless your configuration says otherwise:

| Severity | Reported | Rejects |
|---|---|---|
| `error` | yes | yes |
| `warning` | yes | only with `--fail-on=warning` |
| `notice` | yes | never |

| Exit code | Meaning |
|---|---|
| `0` | Approved: everything was inspected and no violation rejects. Also when no axiom is enabled: no file is read, and a warning replaces the verdict |
| `1` | Rejected: at least one error, or one warning with `--fail-on=warning` |
| `2` | Bad usage, nothing to inspect, or files that could not be inspected. With no axiom enabled, nothing is inspected and the exit code is `0` |

## Axioms

Enabled by default:

| Axiom | Principle |
|---|---|
| `demeter/train-wreck` | Law of Demeter: do not reach through an object into its collaborators |
| `calisthenics/one-level-indentation` | One level of control block per function |
| `calisthenics/no-else` | Guard clauses instead of `else` |
| `calisthenics/first-class-collections` | A collection gets a type of its own, which holds its behavior |

Opt-in, off until you enable them:

| Axiom | Principle |
|---|---|
| `calisthenics/wrap-primitives` | Two or more parameters of an exported function or method that share one primitive |
| `calisthenics/no-abbreviations` | Declared names written in full |
| `calisthenics/small-entities` | Small types and small packages |
| `calisthenics/max-instance-variables` | Few fields per struct |
| `calisthenics/no-getters-setters` | No method that only returns or stores a field |

## Choosing axioms

```sh
strictly check --axioms=calisthenics/wrap-primitives   # add an axiom to the configured ones
strictly check --axioms=all                            # add every axiom, the opt-in ones included
strictly check --only=demeter/train-wreck              # enforce this axiom and no other
```

`--axioms` and `--only` take ids and categories (`calisthenics`, `demeter`), separated by commas. They cannot be combined.

## Configuration

Strictly reads `.strictly.yaml` at the root of the Git repository. Without the file, the defaults apply. An unknown key is an error. Every axiom takes `enabled`, `severity` (`error`, `warning` or `notice`) and `tests` besides its own parameters. `tests` at the top of the file is the default for every axiom; under an axiom, it decides for that axiom alone. With no axiom enabled, `strictly check` reads no file and prints a warning instead of a verdict.

```yaml
tests: true    # every axiom also judges _test.go files, unless it sets tests itself

axioms:
  demeter/train-wreck:
    max_depth: 1
    tests: false              # this axiom does not judge _test.go files
  calisthenics/one-level-indentation:
    max_depth: 1
  calisthenics/no-else:
    enabled: false
  calisthenics/first-class-collections:
    severity: warning         # reported; rejects only with --fail-on=warning
    level: default            # or restrictive
    dedicated:
      - github.com/acme/shop/cart.Cart
  calisthenics/max-instance-variables:
    enabled: true
    max_fields: 2
  calisthenics/small-entities:
    enabled: true
    max_lines: 100            # lines of code; 50 is the Calisthenics training setup
    max_files: 10
  calisthenics/no-abbreviations:
    enabled: true
    min_length: 3
    allowed: [tx]
    forbidden: [qty]
```

## Development

```sh
make install-githooks   # once per clone: run the checks before each commit
make check              # go vet, the lint gate, the tests with the race detector and the self-audit
make fmt                # rewrite the formatting
make help               # list every target
```

Every change must pass `make lint` and `make dogfood`, which audits Strictly with Strictly and must print `APPROVED`. A linter is never disabled by a comment in the code. The same checks run in CI on every push to `main` and on every pull request.

More detail:

- `BOOTSTRAP.md`: architecture and the agreed behavior of the audit.
- `GLOSSARY.md`: the vocabulary of the project.
- [GitHub issues](https://github.com/diurnel/strictly/issues): the work left and the decisions still open.
- `AGENTS.md`: the rules for whoever changes the code, human or agent.
- `knowledge/`: the specification of each axiom.

## License

See `LICENSE`.
