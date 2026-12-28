# public-first: put the public half of a Go file above the private one

## Goals

- Someone who opens a Go file sees first what other packages can use, and below it how that works. The developer reads
  code that way, and tried this order by hand in `internal/order/order.go`.
- `jig sort`, `jig fix`, `jig check` and the commit hook hold this order, in place of the one of today.
- jig's own files are in this order.

## The order

Within each line, names sort as they do today, unless it says otherwise.

```text
public
  constants and variables     as written; a block is public if any of its names is
  enums                       a type with a const block of its own, which goes right below it
  other types
  tests                       in a test file, the functions that go test runs
  methods                     by type: its constructors, then its public methods
  functions
main package
  init as written, then main
private
  constants and variables     as written
  enums                       as above
  other types
  methods                     by type: of a public type its private methods, of a private type all
  functions                   with init, outside of a main package
```

An enum is public if its type is, or any of its constants, since other packages can use those. The methods of a private
type stay in the private half even then. A type with a single constant is an enum too.

## Acceptance tests

### 1. The file that the developer tried

- **Given**: `internal/order/order.go` as it is at `59788b1`.
- **When**: someone runs `jig sort` on it.
- **Then**: its declarations stand in this order: `Problem`, `Sort`, the constants `outOfOrder` and `standsAlone`,
  `part` with its constants, `section` with its constants, `declaration`, `file`, `place`, the methods of `file` by
  name, and the private functions by name.

### 2. Each kind

- **Given**: files that hold each kind of declaration above, public and private: a library, a main package and a test
  file.
- **When**: someone runs `jig sort`.
- **Then**: each is in the order above. A second run changes nothing.

### 3. Types with both sides

- **Given**: a public type with public and private methods, a private type with a public method such as `String`, and a
  public constructor of a private type.
- **When**: someone runs `jig sort`.
- **Then**: the private methods of the public type are in the private half. The method of the private type stands with
  its type's others, in the private half. The constructor of the private type stands with the public functions, since
  other packages can call it.

### 4. Comments

- **Given**: files with comments at, in and between declarations, and one where a comment stands alone.
- **When**: someone runs `jig sort`.
- **Then**: comments move with their declarations, and the one that stands alone stops the fix, both as today.

### 5. jig itself

- **Given**: the finished work.
- **When**: someone reads its commits and runs `jig check`.
- **Then**: the check passes. The files that only the new order moved are in a commit of their own that holds nothing
  else. `go doc -all` of each package shows what it did before, apart from the text on the order.

### 6. A project that upgrades

- **Given**: a clone of kiln in a scratch directory, with this jig.
- **When**: someone runs `jig sort` there.
- **Then**: kiln builds, and its tests pass. The report says how many files changed, and how many a lone comment
  stopped.

## Constraints

- **What the developer decided** on 2026-12-28: public before private, enums before other types, all by name, and the
  private methods of a public type in the private half. They know that such a type then has its methods in two places.
- **A type's constants stay right below it**, also where some of them are private.
- **There is no switch for the old order.** jig holds projects to one.
- **To move a variable can change when it is set.** Go sets package variables that do not depend on each other in the
  order in which they are written. Today's order keeps that order, and this one puts public variables ahead of private
  ones. It matters only where setting one has an effect that another sees. Say so where jig's doc states the order, and
  look for such variables in jig and in the clone of kiln.
- Update each place that states the order: the doc of the command, the README, and comments.
- Change nothing in kiln's own checkout. Do not release jig, which its coordinator does.
- Ask before you change anything else. File what else you find wrong with `/kiln:bug`.
