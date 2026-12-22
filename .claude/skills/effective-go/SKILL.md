---
name: effective-go
description: Write idiomatic Go following Effective Go (https://go.dev/doc/effective_go). Use whenever writing, porting or reviewing Go code — especially when translating the TypeScript of the Electron version (src/ at dd8fe36feb) into Go, so the result reads as Go and not as TypeScript in Go syntax.
---

# Effective Go

Source: https://go.dev/doc/effective_go (read the section concerned when in doubt). It dates from Go's first
years: it says nothing of generics, modules or `context`, which are used here as the standard library uses them.

## Formatting and comments
- `gofmt` decides the layout (`make fmt`, checked by `make vet`). Tabs, no alignment by hand.
- Every exported name has a doc comment, a full sentence starting with the name: `// AgentOf returns …`.
  A package has one package comment (`// Package shared …`) in one of its files.

## Names
- Package names: short, lower case, one word, no underscores or mixedCaps (`shared`, `git`, `hosting`); the
  package name is part of what callers read, so no stutter: `hosting.Provider`, not `hosting.HostingProvider`.
- MixedCaps, never underscores; acronyms keep one case (`URL`, `ID`, `HTTP`, `ServeHTTP`, `urlOf`).
- Getters carry no `Get`: a field `owner` → `Owner()`, setter `SetOwner()`.
- One-method interfaces are named by the method plus -er: `Reader`, `Notifier`. Keep the standard names
  (`String`, `Read`, `Close`, `Error`) for the standard meanings only.

## Control structures
- Return early: the happy path runs down the left margin, errors are handled and `return` at once, no `else`
  after a branch that returns.
- `if err := f(); err != nil {` keeps a variable in the scope that needs it. `:=` may reassign `err`
  when one new variable is declared beside it.
- One `for`; `for i, v := range xs`, `for k := range m`, `for range n`. A `switch` with no expression
  replaces if-else chains; cases do not fall through; a comma lists several values. Type switches
  (`switch v := x.(type)`) for interfaces holding several types.

## Functions and errors
- Multiple results instead of out-parameters or sentinel values: `(T, error)`, `(v, ok)`.
- Errors are values: return them, wrap with context (`fmt.Errorf("reading %s: %w", path, err)`), test with
  `errors.Is` / `errors.As`. Error strings start lower case, without a final period. A TS `throw` becomes a
  returned error; `panic` only for what cannot happen (a programming mistake), never across package APIs.
  `recover` only inside a package to turn its own panics back into errors.
- `defer` releases what was just acquired, right after acquiring it (`f.Close()`, `mu.Unlock()`).
- Named results only when they document the results or a deferred function must change them.

## Data
- Make the zero value useful (a `sync.Mutex`, a `bytes.Buffer` need no constructor). `NewX` only when
  something must be set up; composite literals with field names.
- `new` allocates zeroed memory; `make` makes slices, maps and channels ready to use.
- Slices over arrays; `append` returns the slice to keep. Maps: `v, ok := m[k]` tells a missing key from a zero.
- A nil slice is an empty list for `len`, `range` and `append` (but JSON writes `null`: use `[]T{}` where
  the TS side wrote `[]` to a stored file).
- `String() string` makes a type printable; never call `Sprintf("%s", x)` on the receiver inside it.

## Initialization
- Constants with `iota` for enumerations; typed constants (`type Kind string`) for TS string unions.
- `init` only for what cannot be a declaration; never for work an app might not need (MyGo: "apps pay only
  for what they use").

## Methods and interfaces
- Pointer receivers when the method changes the receiver or the struct is large; one receiver kind per type.
- Interfaces are small and defined where they are used (by the consumer), not beside the implementation.
  Accept interfaces, return concrete types. A compile-time check when it matters:
  `var _ Provider = (*gitlab)(nil)`.
- Embedding to reuse behavior, not to fake inheritance; a TS class hierarchy becomes small structs and interfaces.

## Concurrency
- Share memory by communicating: channels pass ownership. Use a mutex for a small piece of state, a channel to
  hand work or results over.
- Every goroutine has a known end (a closed channel, a `context.Context` cancelled). In native UI, results
  reach signals only through `c.Post` (see the MyGo guides: `go tool mygo skills get maintenance`).
- A buffered channel as a semaphore limits parallel work (`sem := make(chan struct{}, n)`).

## The blank identifier
- `_` discards a result on purpose; never discard an error without a comment saying why.
- `import _ "pkg"` only for a side effect the program needs.
