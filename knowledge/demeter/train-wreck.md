---
id: demeter/train-wreck
category: demeter
default_severity: error
ir_requirements:
  - Behavior
  - Chain
  - TypeSpec
  - Project
references:
  - "Lieberherr, K., & Holland, I. (1989). Assuring good style for object-oriented programs. IEEE Software, 6(5), 38-48."
  - "Bock, D. (2003). The Paperboy, the Wallet, and the Law of Demeter."
  - "Fowler, M., & Evans, E. (2005). FluentInterface."
  - "Hunt, A., & Thomas, D. (1999). The Pragmatic Programmer (Chapter 5: Decoupling and the Law of Demeter)."
  - "Martin, R. C. (2008). Clean Code (Chapter 6: Objects and Data Structures)."
---

# Law of Demeter: Don't Talk to Strangers (No Train Wrecks)

## 1. Abstract & Theoretical Foundation
The **Law of Demeter (LoD)**, famously summarized as **"Don't talk to strangers"** (or *"Only talk to your immediate friends"*), states that a unit of code should have minimal knowledge of the internal structure of other objects.

- **The Mental Model (The Cashier & The Wallet):**
  Imagine paying for groceries at a checkout counter. When the cashier tells you the total, you do **not** hand your entire wallet (`customer.GetWallet()`) over to a stranger so they can open it, rummage through your cards and bills, and take the money out themselves (`wallet.TakeMoney(amount)`). Nobody would ever feel comfortable handing their open wallet to a stranger—it violates personal boundaries, exposes private contents, and makes you vulnerable if you ever change how you carry money (e.g., switching from a leather wallet to a digital payment app).
  Instead, the cashier simply asks you to pay (`customer.Pay(amount)`), and **you** manage your own wallet privately.

- **Formal Object Definition:** For any class or type `C`, a method `M` attached to `C` may only invoke methods or access properties belonging to:
  1. `C` itself (`this` / `self` / receiver);
  2. Arguments passed directly into `M`;
  3. Objects instantiated locally within `M`;
  4. Direct fields/properties of `C`;
  5. Global/package-level constants or functions.

- **Why it matters for AI-generated code:** LLMs optimize for the shortest path to fetch data, frequently generating "wallet-handing" code (`cashier` reaching into `customer.GetWallet().GetBills()`). These "train wrecks" expose internal object graphs, couple callers to transitive dependencies, and turn unit testing into a nightmare of nested mocks.

## 2. Deterministic Heuristic (Algorithm)

### 2.1 Vocabulary
- **Chain:** an Initiator followed by Hops (`customer.GetWallet().GetBalance()`, `order.customer.wallet.balance`). A Chain with a call is recorded whatever its length; a Chain made only of reads is recorded when it has two Hops or more.
- **Hop:** one step of a Chain. It is a **call** (`.GetWallet()`) or a **read** of a field (`.wallet`).
- **Asked type:** the type a Hop is asked of. It is resolved through the `Project`, starting at the type of the Initiator and following each field and each method result, as written in their declarations.
- **Data Structure:** a struct declared in the Project that declares no method and embeds no type that has one. It exposes data and has no behavior to ask.
- **Outside type:** a type of a package the Project does not hold: the standard library or an external library. Its design belongs to somebody else, so what is asked of it is not judged.

### 2.2 Counting strangers
1. Traverse all `artifact.Behavior` nodes inside an `artifact.Artifact` and inspect every `artifact.Chain` of the behavior.
2. **Package Scope Exclusion:** if `Chain.IsPackageCall == true` (e.g., `fmt.Println`, `http.DefaultClient.Timeout`), the depth is `0`: a package is a namespace, not an object.
3. Count the Hops, from the first to the last:
   - a **call** counts `1`;
   - a **read** counts `1` when its Asked type is declared in the Project and is not a Data Structure;
   - a **read** asked of a Data Structure does not count (`config.Server.Port`);
   - a **read** whose Asked type cannot be resolved does not count: a variable whose type is not written in the function.
4. **Project boundary:** counting stops at the first Hop whose Asked type is an Outside type. That Hop and every Hop after it do not count, call or read: `resp.Request.URL.Query().Get("id")` is `0` deep. The Hops that lead to the Outside type are asked of the Project and still count: `o.customer.query.Where(...).Limit(1)` is `2` deep when `query` is a builder of an external library.
5. **Direct Owned Field Normalization:** if `Chain.Initiator` is the behavior's own receiver and the first Hop is a direct field owned by the behavior's receiver type (`Behavior.OwnerType()`, e.g., `c.wallet.Deduct()`), that Hop does not count. The fields of that type are resolved through the `Project`, within the Artifact's own package: in languages such as Go a type and its methods may be declared in different files.
6. **Fluent Interface Exclusion:** if every Hop before the last one is a call to a method that returns the type it is asked of, the depth is `0`: the caller keeps talking to the same immediate friend. The method is the one declared on the Asked type, resolved through the `Project`. When the Asked type cannot be resolved, the Hop is accepted by name instead: when a method of that name returns the type of its own receiver in the Artifact's package, in any file, or in a Project package it imports.
7. **Violation Condition:** if the depth is greater than `max_depth` (default `1`), emit a violation at `Chain.At`.

### 2.3 Where chains are found
- **In every behavior**, functions, methods and the initializers of package-level variables (`var handle = func() { ... }`, `var total = order.Customer().Wallet().Balance()`), which are behaviors named after the variable.
- **Everywhere in the behavior**, including the arguments of another call (`log.Print(customer.GetWallet().GetBalance())`), the target of an assignment (`order.customer.address.city = c`) and the bodies of function literals (closures).
- **A chain starts** at the name its first Hop is taken from. Slicing, dereferencing and parentheses are transparent, and indexing stands for an element, wherever it is written: `orders[0].Customer().Wallet()` starts at `orders` and is two Hops deep, and in `book.Orders()[0].Total()` the last Hop is asked of the element type. A type assertion keeps the name the chain starts at and gives it the asserted type: `v.(Order).Customer().Wallet()` starts at `v`, as an `Order`. A chain that starts at the result of a function (`load().Customer().Wallet()`) starts at that function, one that starts at a composite literal (`Cart{}.Items().First()`) starts at its type, and one that starts at a called function literal starts at `func`.
- **The type of the Initiator** is inferred syntactically within one function, as in `calisthenics/first-class-collections`: the receiver, parameters, named results, `var x T`, `x := T{}`, `x := load()`, the variable of a `range`, a type assertion (`x := v.(T)`), a receive from a channel (`x := <-queue`), a call through a variable declared with a function type (`load func() *Order`), simple local aliases and package-level variables.

## 3. Known Exceptions & False Positives (Edge Cases)
To keep analysis deterministic and free of brittle naming heuristics across languages, the dialect inspector and rule enforce these structural boundaries:
- **Fluent Interfaces & Builders (Structural Self-Return):** When each chained method returns the receiver's own type (`ReceiverType == ReturnType`, e.g., `func (b *QueryBuilder) Where(...) *QueryBuilder`), the caller never traverses to a stranger: every call interacts with the exact same instance.
- **Types outside the Project:** nothing asked of an Outside type counts. `resp.Body.Close()`, `req.URL.Path` and `query.Where(...).OrderBy(...).Limit(10)` are never reported when `resp`, `req` and `query` are values of the standard library or of an external library: the project cannot add a method to them, so "ask the immediate friend" has no answer there. A value is known to be of an Outside type by its declared type (`q squirrel.SelectBuilder`), by the function that produced it (`made := sq.Select("id")`) or by the declared type of the field or method result that leads to it.
- **Direct Field Delegation on `this`/`self`:** Calling `c.wallet.Deduct(10)` inside a `Customer` method accesses a direct possession of the current object (`wallet`), which is permitted by Law of Demeter Rule #4. Reaching deeper (`c.wallet.GetPocket().Deduct(10)`) is two Hops deep and triggers a violation.
- **Package / Namespace Qualifiers:** In languages like Go (`http.DefaultClient.Do(req)`) or Python (`os.path.join()`), the package name is a namespace rather than an object instance. The dialect inspector marks package roots (`IsPackageCall = true`) before evaluating depth.
- **Pure Data Structures (DTOs):** Reading nested fields of passive data structures (e.g., deserialized JSON config structs) is permitted under Clean Code's distinction between *Objects* (hide data, expose behavior) and *Data Structures* (expose data, no behavior). `config.Server.Port` is never reported while `Config` and `Server` declare no method. A struct that gains a method, or embeds a type that has one, becomes an Object, and reading through it starts to count.

Known blind spots:
- A read whose Asked type cannot be resolved does not count, so a chain of reads through a variable of unknown type is not reported. The type is unknown when it is written nowhere in the function: a value taken from a function of an external library, or from a function held in a variable that was not declared with its type (`load := repo.Load`).
- When the Asked type cannot be resolved, the Fluent Interface Exclusion compares method names: such a chain is accepted when its intermediate Hops have the names of fluent methods the Artifact can see.
- A call whose Asked type cannot be resolved counts, because nothing says the type is outside the Project. Without a Go module, packages are not identified by import path and every imported package is read as outside.
- A type assertion in the middle of a chain (`a.b.(T).c()`) starts the count again at `T`: the Hops written before it are not counted.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  demeter/train-wreck:
    enabled: true
    max_depth: 1
```

- `enabled` (bool, default: `true`)
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `max_depth` (int, default: `1`): how many strangers a chain may cross. A value below `1` is rejected.

The Fluent Interface Exclusion is always applied; it is not read from the configuration, and a key the audit does not know is rejected.

## 5. Language-Agnostic Fixtures & Refactoring Guide
Apply **"Tell, Don't Ask"** or **"Hide Delegate"**: never ask a collaborator for its internal possessions; tell the collaborator what outcome you need.

### ❌ Violation Example (Handing the Wallet to the Cashier)
```go
// Cashier reaches inside the customer's private wallet to extract money
func Checkout(customer *Customer, amount float64) error {
    // Violation: demeter/train-wreck (talking to a stranger: Wallet)
    if customer.GetWallet().GetBalance() < amount {
        return ErrInsufficientFunds
    }
    return customer.GetWallet().TakeMoney(amount)
}
```

### ✅ Compliant Example (Asking the Customer to Pay)
```go
// Cashier only talks to its immediate friend (Customer); Customer manages their own wallet
func Checkout(customer *Customer, amount float64) error {
    return customer.Pay(amount)
}
```

### ✅ Compliant Example (True Fluent Interface: ReceiverType == ReturnType)
```go
// Every method returns *QueryBuilder, keeping the caller on the exact same friend
query := NewQueryBuilder().Where("active = true").OrderBy("created_at")
```
