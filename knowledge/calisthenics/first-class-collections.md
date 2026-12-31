---
id: calisthenics/first-class-collections
category: calisthenics
default_severity: error
ir_requirements:
  - TypeSpec
  - FieldSpec
  - Reference
  - Behavior
  - Handling
  - Project
references:
  - "Bay, J. (2008). Object Calisthenics. In The ThoughtWorks Anthology. Pragmatic Bookshelf."
  - "Fowler, M. (2018). Refactoring: Improving the Design of Existing Code (Encapsulate Collection)."
  - "Minetto, E. (2019). Object Calisthenics em Golang. https://eltonminetto.dev/post/2019-06-01-object-calisthenics-golang/"
---

# Object Calisthenics #4: First-Class Collections

## 1. Abstract & Theoretical Foundation
- **Core Concept:** A **Collection** (a slice, map or array of any element type, other than raw bytes or runes) gets a type of its own, a **First-Class Collection**, and every behavior over that Collection (adding, removing, sorting, filtering, totalling, walking each element) lives on that type. Nobody else reaches inside.
- **Mental Model (The Librarian):** In a library you do not walk into the stacks and reshelve books yourself. You ask the librarian, who knows the ordering rules, the lending limits and which shelf is full. A struct that appends to, sorts and loops over its own raw slice next to unrelated fields is a reading room where every visitor reshelves books: the rules of the Collection end up scattered across every caller.
- **Why it matters for AI-generated code:** AI assistants reach for a bare `[]Item` field and write the loop wherever the data is needed. Each new feature adds another `for _, item := range c.items` in another method, so invariants (no duplicates, a size limit, an ordering) have no single place to live and silently diverge.

## 2. Deterministic Heuristic (Algorithm)

### 2.1 Vocabulary
- **Direct Collection:** a field whose declared type is a slice, map or array literal, a pointer to one, or a type alias (`type Items = []Item`) that resolves to one. `[]byte`, `[]rune` and arrays of them are raw text, not Collections.
- **Defined Collection type:** a defined type over a Collection (`type Items []Item`). It is a First-Class Collection.
- **Dedicated struct:** a struct whose only field is a Direct Collection (recognized automatically), or a struct with auxiliary fields that the project declares in `dedicated`.
- **Home of a Collection field:** the one type allowed to handle it.
  - Field of a Defined Collection type: that type.
  - Direct Collection field of a Dedicated struct: that struct.
  - Direct Collection field of any other struct: none.
- **Package-level Collection:** a package-level variable that holds a Collection is judged like a field, whatever the type of its elements: `var names []string`, `var hooks []func()` and `var rows [][]byte` are all Package-level Collections, and `[]byte`, `[]rune` and arrays of them are raw text, as for a field. Its Home is its Defined Collection type when it has one; a Direct Collection held in a package-level variable has no Home.
- **Handling:** an operation that mutates, iterates or aggregates a field:
  - *Mutation:* `append(f, ...)`, `f[k] = v`, `f[k] += v`, `f[k]++`, `delete(f, k)`, `clear(f)`, `copy(f, src)`, `f = f[a:b]`, and passing `f` as the first argument of a mutating function of the Toolkit.
  - *Iteration:* `for ... range f`, `for ... range f[a:b]`, `for range len(f)`, and `for i := 0; i < len(f); i++`.
  - *Aggregation:* passing `f` to any other function of the Toolkit, or to a mutating one in another position (`maps.Copy(dst, f)` reads `f`).
- **Toolkit:** the functions of the standard library known to walk or change a Collection they receive. They are the only functions outside the Project whose effect on an argument is known:

  | Package | Mutate their first argument | Read the Collections they receive |
  |---|---|---|
  | `slices` | `Sort`, `SortFunc`, `SortStableFunc`, `Reverse`, `Insert`, `Delete`, `DeleteFunc`, `Compact`, `CompactFunc`, `Replace`, `Grow`, `Clip`, `AppendSeq` | every other function |
  | `maps` | `Copy`, `DeleteFunc`, `Insert`, `Clear` | every other function |
  | `sort` | `Sort`, `Stable`, `Slice`, `SliceStable`, `Strings`, `Ints`, `Float64s` | every other function |
  | `strings`, `bytes` | none | `Join` |
  | `errors`, `path`, `path/filepath` | none | `Join` |

  `golang.org/x/exp/slices` and `golang.org/x/exp/maps` are read as `slices` and `maps`. The wrappers of `sort` (`sort.IntSlice(f)`, `sort.StringSlice(f)`, `sort.Float64Slice(f)`, `sort.Reverse(...)`) are looked through and are not Handlings on their own: `sort.Sort(sort.Reverse(sort.IntSlice(f)))` mutates `f`. A package is recognized by its import path, under whatever name the file imports it.

- **Handover:** passing a field as an argument to a function or method declared in the Project (`sortItems(c.items)`, `report.Add(c.items)`), or calling a method on the field converted to a type of the Project (`byPrice(c.items).Swap(0, 1)` hands `c.items` to `Swap` as its receiver). When the callee applies a Handling to the parameter, or the receiver, that receives the field, the Handover counts as that Handling, performed by the callee: by its receiver type when it is a method, by nobody when it is a package-level function. A callee that passes the parameter on to another function hands it over in turn, and whoever finally handles it is the performer.
- **Yield:** a function or method that returns a Collection field or a Package-level Collection as it is (`func (c *Cart) Items() []Item { return c.items }`), or converted to a type of the Project (`func (c *Cart) ByPrice() byPrice { return byPrice(c.items) }`), yields it. The result of the call stands for the Collection itself, so handling the result is handling the Collection: `for _, i := range c.Items()` iterates `Cart.items`, and `sort.Sort(c.ByPrice())` mutates it. Returning a copy (`slices.Clone(c.items)`) yields nothing.

- **Behavior:** a function, a method, or the initializer of a package-level variable, named after the variable. A variable initialized with a function literal (`var handle = func(c *Cart) { ... }`) is read as the function it holds, parameters and results included; any other initializer (a table of handlers) is a Behavior with no parameters. An initializer is not a method of any Home.

### 2.2 Default level (`level: default`)
1. For each `Behavior`, take its `Handling` list. Each Handling names a subject: where a value comes from (the type of a variable, a package-level variable, or the function that returned it) and a path of steps (`c.items`, `order.cart.items`, `c.Items()`). A step is a field name, an element of a Collection (`orders[i]`, a `range` variable), the result of a method (`repo.Cart()`) or the result of calling a value of a function type (`loaders["db"]()`, `s.load()`). The subject ends at a field, at a Package-level Collection or at a call that yields one of them.
2. Resolve the subject through the `Project`, one step at a time: a field must belong to the struct reached so far, an element must come from a Collection whose element type is declared in the Project, a method must be declared on the type reached so far, on a type it embeds or, for its result, on an interface of the Project, and a value called must be of a function type written in the code (section 2.4). A subject that cannot be resolved is skipped.
3. If the final field is not a Collection, skip it.
4. **Violation Condition:** the field is a Collection and the Behavior is not a method of the field's Home. Report at the Handling's location.
5. For each Handover of the `Behavior`, resolve the callee and the field through the `Project`, and follow the parameter through every function it is passed on to. **Violation Condition:** the field is a Collection, and some function along the way handles the parameter that receives it without being a method of the field's Home. Report once at the call, naming the callee, with the strongest such Handling (mutation, then iteration, then aggregation). `a.items.Merge(b.items)` is compliant when `Merge` is a method of the Home of `b.items`.

### 2.3 Restrictive level (`level: restrictive`)
Apply the default level, and additionally:
6. For each struct in the audited `Artifact`, **Violation Condition:** the struct has a Direct Collection field and more than one field. Report at the field's location, whether or not the Collection is handled anywhere. A struct declared in `dedicated` and a transport struct are not exempt.

### 2.4 Resolution
- Type declarations are resolved across files and packages of the Project by import path and type name. Packages outside the audit target are read when the target depends on them. External libraries are never read: a type that lives outside the Project is unresolved and is not treated as a Collection.
- Variable types are inferred syntactically within one function: the receiver, parameters, named results, `var x T`, `x := T{}`, `x := &T{}`, `x := new(T)`, `x := make(T, n)`, a type assertion (`x := v.(T)`), a receive from a channel (`x := <-queue`, or the variable of a `range` over it), a call through a value of a function type written in the code (see **Function types** below), and package-level variables declared in the same file.
- **Method and function values:** a variable given a method value or a function of the Project (`load := repo.Load`, `build := buildCart`, `build := shop.Build`, also through another variable that holds one) is called like that method or function: `load().items` and `cart := load()` take the result from the declaration in the Project, the receiver's type being known as for any other variable, and a field passed to `load(...)` is a Handover to that method or function. A method value of a type outside the Project resolves to nothing.
- **Function types:** a call through a value whose type is a function type written in the code stands for the first value that type returns, whichever function the value holds at run time: the type is written in the code and checked by the compiler, so what the call returns is known even when the function it runs is not. The value may be a variable declared with that type (`load func() *Cart`, `load := func() *Cart { ... }`), an element of a map, slice or array whose element type is a function type (`loaders map[string]func() *Cart`: `load := loaders["db"]; load().items` and `loaders["db"]().items`), the result of a call whose declared result is a function type (`func makeLoader(r *Repo) func() *Cart`: `load := makeLoader(r); load().items` and `makeLoader(r)().items`), or a struct field of a function type (`type Shop struct{ load func() *Cart }`: `s.load().items`). A defined function type of the Project (`type Loader func() *Cart`) is read the same way. A function type is followed when it returns a named type or a Collection of one; in a map, slice or array, when it returns a named type. A function type that lives outside the Project (`http.HandlerFunc`, `loading.Loader`) is unresolved. This is only about what the call returns: what the function does with a Collection handed to it is not known (section 3).
- Simple local aliases are followed: after `items := c.items`, `p := &c.items` or `cart := o.cart`, operations on `items`, `*p` or `cart.items` count as operations on the original field. An alias ends when the variable is assigned something else.
- **Elements:** the value variable of a `range`, an indexed element (`orders[i]`) and a map lookup (`v, ok := byName[k]`) stand for an element of the Collection, whether it is a field, a variable or a parameter. `for _, o := range orders { o.lines = append(o.lines, l) }` handles `Order.lines`. A Collection of Collections is followed level by level (`[][]Order`, `map[string][]Order`).
- **Iterators:** a `range` over a function that returns `iter.Seq[T]` gives its variable the type `T`, and over `iter.Seq2[K, V]` gives its second variable the type `V`. An iterator written without the names of package `iter` is read the same way: `func(yield func(T) bool)` delivers `T`, and `func(yield func(K, V) bool)` delivers pairs of `V`. A channel (`chan T`) delivers `T` to the variable of a `range` and to a receive.
- **Type parameters:** in a value of a generic type written with its arguments (`Stack[Order]`, `Pair[string, Order]`), a field or a method result declared as a type parameter stands for the argument: `Pop() T` returns an `Order`, and `items []T` holds `Order`s. A method may name the parameters differently from the type (`func (s *Stack[E]) Pop() E`). The first two arguments are followed, when they are named types.
- **Generic functions:** a call to a generic function of the Project gives its result with the type parameters replaced. When the type arguments are written, they replace the parameters (`First[Cart](carts)` returns a `Cart`, `Map[Cart, Order](carts, f)` returns `[]Order`); the first two are followed, when they are named types. When none is written, each type parameter is inferred from the first two arguments of the call: from an argument received by a parameter declared as `T`, `*T`, `[]T` or `map[K]V` (`V` only), whose type is written in the function (a parameter, a variable declared with its type, or a value built with `T{}`, `&T{}`, `new` or `make`) and has the same form: a named type for `T` and `*T`, a Collection of a named type, nested to the same depth, for `[]T` and `map[K]V`. `First(carts)` with `carts []Cart` returns a `Cart`, so `clear(First(carts).items)` mutates `Cart.items`. Nothing else is inferred: a field or the result of a call passed as the argument, a type that is not named for `T` (`Same([]Cart{})`), a parameter declared another way (`func(T) U`, `...T`, the `K` of `map[K]V`, `Stack[T]`), and the parameters left out when only some type arguments are written (`Map[Cart](carts, f)`). A result written as another generic type over the function's own parameters (`func New[T any]() *Stack[T]`) is that type, without its arguments.
- **Results:** a call stands for what it returns, taken from the declaration of the function or method in the Project: `repo.Cart().items`, `cart := load()`, `cart, err := repo.Find()` (the first result). A conversion (`Cart(x)`) stands for the type it converts to.
- **Conversions:** a conversion `T(x)` to a type `T` declared in the Project, where `x` is a field, a Package-level Collection, an alias of one or an element, stands for `x` when it is handled or handed over: `sort.Sort(byPrice(c.items))` mutates `c.items`, a Handling performed by the Behavior that calls the Toolkit; `report.Add(byPrice(c.items))` hands `c.items` to `Add`; and `byPrice(c.items).Swap(0, 1)` hands it to `Swap` as its receiver, so a method that handles its receiver (`b[i], b[j] = b[j], b[i]`) performs that Handling, by its own type. Only a Handling counts: reading the converted value (`byPrice(c.items).Len()`, `byPrice(c.items)[0]`, `len(byPrice(c.items))`) is not one. A variable given the conversion is an alias of `x`, under the same rules as `items := c.items`, until it is assigned something else: after `sorted := byPrice(c.items)`, `sort.Sort(sorted)`, `for range sorted`, `sorted[0] = v` and `sorted.Swap(0, 1)` handle `c.items` like the conversion written in their place, and `sorted.Len()` or `sorted[0]` do not. A conversion returned is a Yield (section 2.1). Inside the callee of a Handover, a parameter or the receiver converted the same way, or a variable given such a conversion, is followed like the parameter (`sort.Sort(byPrice(items))`, `byPrice(items).Swap(0, 1)`, `sortAll(byPrice(items))`, `sorted := byPrice(items); sort.Sort(sorted)`). A conversion is written like a call: `T(x)` is a call, followed as such, when the package of `T` declares a function `T`. A conversion to a type outside the Project, to a generic type (`Stack[Order](x)`) or to a type written in parentheses (`(*T)(x)`) is not looked through.
- **Scopes:** a name declared inside a block, a statement header or a function literal shadows the outer name only until that scope ends. An assignment (`=`) inside a block or a closure changes the outer variable.
- **Parameters:** inside the callee of a Handover, the parameter is followed like a field: through slicing, pointers and local aliases (`xs := items`), within lexical scope. A parameter passed on to another function of the Project is followed there too, up to 8 calls deep.
- **Complexity:** $O(N)$ over the nodes of each audited file, plus one read of each Project package the target depends on.

## 3. Known Exceptions & False Positives (Edge Cases)
These **MUST NOT** trigger a violation:
- **Size and emptiness reads:** `len(f)`, `cap(f)`, `f == nil`.
- **Point reads:** `f[i]`, `f[key]`, `v, ok := f[key]` and slicing reads such as `f[1:]` that are not assigned back to `f`.
- **Initialization and replacement:** composite literals (`Cart{items: xs}`), `f = nil`, `f = make(...)`, `f = []T{}` and `f = other`.
- **Delegation:** calling a method on the field (`c.items.Add(x)`) is the intended design.
- **Raw text:** `[]byte`, `[]rune` and arrays of them.
- **Handing the field over whole:** returning `f`, or passing it to a function that does not handle it: one that only stores it, measures it, reads it by index or passes it on.

Known blind spots, by design of the syntactic analysis:
- A Collection reached through a value whose type is not written in the code is not resolved: the result of a call through a function value whose type is not a function type of the Project or written in the code (`loaders map[string]loading.Loader`, `apply := registry.Get(kind)` when `Get` returns `any`), or whose function type returns something other than a named type or a Collection of one (`func() (*Cart, error)` is followed by its first result; `[]func() []Cart` is not followed), or the variable of a `range` over an iterator that is not written as `iter.Seq` or `iter.Seq2`. An index by a name on a package-level variable declared in another file (`loaders[kind]()`) is read as a generic function written with its type argument, and is not resolved.
- Type parameters of a generic type are followed only as section 2.4 describes. A third type argument, an argument that is not a named type (`Stack[[]Order]`) and a field promoted from an embedded generic type are not resolved.
- **Inference of type parameters, a known gap:** a type parameter of a generic function is inferred only in the forms of section 2.4: from one of the first two arguments, received by a parameter declared as `T`, `*T`, `[]T` or `map[K]V`, whose type is written in the function and has the same form. Anything the compiler infers in another way leaves the result unresolved, and a Collection reached through it is not judged. Among the forms not inferred:
  - a field or the result of a call passed as the argument: `First(s.carts)`, `First(repo.Carts())`;
  - a variadic parameter: `func Last[T any](xs ...T) T` called as `Last(a, b)` or `Last(carts...)`;
  - a parameter of a function type: `func Map[T, U any](xs []T, f func(T) U) []U` infers `T` from `xs` but never `U` from `f`, so `Map(carts, toOrder)` does not give `[]Order`;
  - type arguments partially written: `Map[Cart](carts, f)` takes `Cart` for `T` and leaves `U` unresolved;
  - an argument beyond the second, the `K` of `map[K]V`, a generic type as the parameter (`func Top[T any](s Stack[T]) T`), and a type that is not named for `T` (`Same([]Cart{})`).
- A Handover is followed only into the Project and the Toolkit: any other function of the standard library or of an external library (`json.Marshal(c.items)`, `fmt.Println(c.items)`) and a method of an interface are not followed, because what they do to the parameter is not known. Nor is a call through a function value held in a parameter, a field, an element or a local variable that was not given a method value or a function of the Project (`apply := handlers[kind]; apply(c.items)`, `handlers[kind](c.items)`, `s.apply(c.items)`), even when its function type is written in the code: the signature says what the function receives, not what it does with it, and which function runs is decided only at run time. A package-level variable initialized with a function literal (`var wipe = func(xs []Item) { ... }`) is followed like the function it holds, and a later assignment to the variable is not seen. A conversion to a type outside the Project (`sort.Sort(sorting.ByName(c.items))`), and a variable given one (`named := sorting.ByName(c.items); sort.Sort(named)`), are not looked through. A field handed over inside a struct (`process(c)`) is judged where the callee handles `c.items`, not at the call.
- A Yield is recognized when the function returns the field or the variable directly, through a local alias or converted to a type of the Project. A conversion to a type outside the Project (`return sorting.ByName(c.items)`) yields nothing. A Collection sent on a channel or captured by a returned closure is not followed. One stored in a struct that is returned (`View{items: c.items}`) is judged as the field of that struct, not as the field it came from. The result of a call that yields a conversion is handled like the Collection (`sort.Sort(c.ByPrice())`), but a method called on it (`c.ByPrice().Swap(0, 1)`) is not followed as a Handover to its receiver; only a conversion written in place or held in a variable is.
- Package-level functions, including constructors, are not methods of the Home: a constructor builds the Collection with a composite literal or through the Home's own methods (section 5).
- Collections held in local variables and parameters are out of scope; the axiom judges fields and package-level variables.

## 4. Configuration Parameters
Configured in `.strictly.yaml` under `axioms`:

```yaml
axioms:
  calisthenics/first-class-collections:
    enabled: true
    level: restrictive
    dedicated:
      - github.com/acme/shop/cart.Cart
```

- `enabled` (bool, default: `true`)
- `severity` (`error` | `warning` | `notice`, default: `error`, the `default_severity` of the frontmatter): how much a violation weighs in the verdict. An `error` rejects the audit, a `warning` rejects it only with `--fail-on=warning`, and a `notice` is reported and never rejects.
- `tests` (bool, default: the top `tests` of `.strictly.yaml`, `false` when absent): whether the axiom judges `_test.go` files. An axiom that sets none follows the top `tests`; a value that is not a boolean is rejected.
- `level` (`default` | `restrictive`, default: `default`): an unknown level is rejected.
- `dedicated` (list of `<import path>.<TypeName>`, default: empty): structs with auxiliary fields that the project accepts as the Home of their Direct Collection fields. An entry that does not name a type declared in the Project is rejected. Requires a Go module, since types are identified by import path.

## 5. Refactoring Guide (For AI Agents & Developers)
Move the Collection into a type of its own and move every loop, append and lookup rule onto that type. The former owner asks the Collection instead of walking it.

### ❌ Violation Example
```go
type Cart struct {
    owner string
    items []Item
}

func (c *Cart) Add(item Item) {
    c.items = append(c.items, item) // Violation: mutation outside a First-Class Collection
}

func (c *Cart) Total() int {
    total := 0
    for _, item := range c.items { // Violation: iteration outside a First-Class Collection
        total += item.Price
    }
    return total
}
```

### ✅ Compliant Example
```go
type Items []Item

func (i Items) With(item Item) Items { return append(i, item) }

func (i Items) Total() int {
    total := 0
    for _, item := range i {
        total += item.Price
    }
    return total
}

type Cart struct {
    owner string
    items Items
}

func (c *Cart) Add(item Item) { c.items = c.items.With(item) }
func (c *Cart) Total() int    { return c.items.Total() }
```

### Constructors
A constructor is a package-level function, not a method of the Home. It builds the Collection through the Home's own methods, so the rules of entry (no duplicates, a size limit, an ordering) stay in one place. A constructor that only places a ready Collection in a literal (`&Items{list: list}`) is accepted as it is.

```go
type Items struct{ list []Item }

func (i *Items) Add(item Item) { i.list = append(i.list, item) }

// ❌ Violation: mutated in 'NewItems' outside its dedicated type 'Items'
func NewItems(prices ...int) *Items {
    built := &Items{}
    for _, p := range prices {
        built.list = append(built.list, Item{price: p})
    }
    return built
}

// ✅ Compliant: the loop walks prices; the Collection is touched only by its Home
func NewItems(prices ...int) *Items {
    built := &Items{}
    for _, p := range prices {
        built.Add(Item{price: p})
    }
    return built
}
```
