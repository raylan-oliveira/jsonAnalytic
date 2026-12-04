# Architecture

> 🇧🇷 [Versão em português](ARCHITECTURE.pt-BR.md)

jsonAnalytic is a single Go package (`package main`) with no third-party dependencies. This document explains how it is organised and where the speed comes from.

## The big idea: no DOM

Most JSON tools decode the document into a tree of maps and slices and then walk that tree. Building the tree is the expensive part: millions of small allocations, string copies and hash-map inserts.

jsonAnalytic never builds that tree. A hand-written scanner walks the raw bytes **once** and reports what it sees to a `Handler`:

```go
type Handler interface {
    Begin(k Kind, key []byte, off int)          // '{' or '[' opened
    End(k Kind, key []byte, off, end, n int)    // container closed: raw bytes are d[off:end], n children
    Value(k Kind, key []byte, off, end int)     // scalar: raw bytes are d[off:end]
}
```

- `key` is a slice **into the input buffer** (the member name without quotes), or `nil` for array items and root values.
- Values are never copied or decoded; handlers receive offsets and look at the bytes only if they need to.

Every mode is just a different `Handler`. Listing keys needs a map of names; printing a tree needs a small stack; computing statistics needs a few counters. None of them needs the whole document in a decoded form.

```
            ┌──────────┐   events    ┌──────────────────────────┐
 bytes ───▶ │ scanner  │ ──────────▶ │ Handler (one per mode)   │ ───▶ buffered stdout
            │ scan.go  │             │ keys, tree, stats, ...   │
            └──────────┘             └──────────────────────────┘
```

## Files

| File | Responsibility |
|------|----------------|
| `main.go` | command-line parsing, help text, error reporting, the per-input loop (`run`) |
| `input.go` | inputs: files, globs, URLs (parallel download), stdin detection |
| `scan.go` | the scanner, `Handler` interface, string unescaping, compaction, path tracking (`pathT`) |
| `keys.go` | **keys** and **values** modes, key glob matcher, the cache file |
| `view.go` | **pretty / minify**, **tree**, **flat** |
| `search.go` | **query** (parser + matcher) and **find / grep** |
| `schema.go` | schema inference, **schema** listing, **TypeScript / Go** generation |
| `stats.go` | **stats** dashboard |
| `table.go` | **table** and **csv** |
| `diff.go` | **diff** |
| `style.go` | palette, gradients, bars, text width/truncation, number formatting, logo |
| `term_*.go` | per-OS terminal detection, ANSI/UTF-8 setup on Windows, terminal width |
| `scan_test.go`, `cli_test.go` | tests, fuzz target and benchmarks |

## The scanner (`scan.go`)

- **Recursive descent** over a `[]byte`, with a depth limit of 10 000.
- **Strings**: a tight byte loop handles the first 24 bytes (most keys and values end there); longer strings switch to `bytes.IndexByte`, which is SIMD-accelerated, and then count preceding backslashes to tell a real closing quote from an escaped one.
- **No allocation**: the scanner itself allocates nothing — the benchmark reports `0 B/op, 0 allocs/op`.
- **Multiple roots**: `Parse` keeps reading root values until the input ends, which gives JSON Lines and concatenated JSON for free.
- **Errors** carry a byte offset; `reportError` in `main.go` converts it to `line:column` and prints the offending line with a caret.

The scanner validates structure rigorously but does not validate number grammar or string escapes. That trade-off is intentional and documented in [USAGE.md](USAGE.md#parsing-rules).

## Avoiding allocation in handlers

A few Go idioms are used throughout:

- **Map lookups with `m[string(b)]`** – the compiler does not allocate for the conversion when it is used directly as a lookup key. A string is only materialised the first time a key is seen.
- **Memoisation by key** – documents repeat the same few dozen keys millions of times, so key-level decisions (does it match `-k 'user*'`? does it match the regex?) are computed once per distinct key.
- **Reused scratch buffers** – for de-duplication keys, compacted values and paths.
- **Empty colour strings** – when colours are off every palette entry is `""`, so the same code path writes plain or coloured output without branching.
- **One large `bufio.Writer`** (256 KB) in front of stdout.

## Path tracking (`pathT`)

Modes that need to know *where* a value is (flat, query, find, diff) embed a `pathT`. It maintains, incrementally:

- `buf` – the textual path, e.g. `.users[3].address.city`. Moving to a sibling truncates the buffer to the parent's length and appends the new selector, so cost is proportional to the selector, not the depth.
- `segs` – the same path as structured segments, used by the query matcher.

Protocol for a handler: call `sel(key)` first in `Begin`/`Value`, `push` after opening a container, `pop` in `End`, `adv` after a scalar.

## Queries

`parseQuery` compiles a path such as `.users[].name` into a list of segments (`key`, `index`, `any index`, `any child`, `recursive`). `qmatch` compares that list with the current `segs` on every value. Containers that match are remembered on a small stack and emitted in `End`, when their raw byte range is known; the selected bytes are then re-scanned by the pretty printer.

## Tree: two passes

To draw `├─` versus `└─`, and to print `users [4]` before the children, the tree needs to know how many children each container has *before* printing them. Rather than building a DOM, it scans twice: the first pass (`countH`) records one integer per container; the second pass prints. Two scans at ~1 GB/s are still far cheaper than one decode.

## Schema inference and code generation

`schemaH` folds the document into a small tree of `snode`s: one node per *structural position* (array items are merged into a single `elem` node). Each node records the set of types seen, how many times it appeared, how many times it was an object, a sample value and whether a number had a decimal part. A field is optional when it appeared fewer times than its parent was an object. The `--schema` listing, the TypeScript generator and the Go generator all read this one structure.

## Inputs and concurrency

`gather` creates one `source` per input and starts loading all of them immediately in goroutines; URL downloads are limited by a semaphore (`--jobs`). The main loop then waits for each source **in order**, so output is deterministic while downloads overlap. Files are read whole with `os.ReadFile`; the tool is designed for documents that fit in memory.

## Terminal handling

- **Windows** (`term_windows.go`): calls `SetConsoleOutputCP(65001)` for UTF-8 and enables `ENABLE_VIRTUAL_TERMINAL_PROCESSING` so ANSI colours work in classic consoles; `GetConsoleMode` doubles as the "is this a terminal?" test.
- **Unix** (`term_unix.go`): character-device check plus `TIOCGWINSZ` for the width.
- `run(args, stdin, stdout, stderr, tty)` receives all of this as parameters, which is what lets the tests drive the complete program in-process.

## Adding a mode

1. Write a `Handler` (embed `pathT` if you need paths).
2. Write `func modeX(cfg *config, src *source, w *bufio.Writer, cb *cacheBuf) (summary string, err error)`.
3. Register it in the `modes` map and add its flag in `parseArgs` and `helpText` (`main.go`).
4. Add an end-to-end test in `cli_test.go`, a line in the fuzz target and, if it is hot, a benchmark.
5. Document it in `docs/USAGE.md` and `docs/USAGE.pt-BR.md`.
