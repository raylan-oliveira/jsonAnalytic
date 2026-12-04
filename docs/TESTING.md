# Testing

> 🇧🇷 [Versão em português](TESTING.pt-BR.md)

The whole suite uses only Go's standard `testing` package.

## Running

Everything:

```bash
go test .
```

With the race detector (needs a C compiler):

```bash
go test -race .
```

Coverage report:

```bash
go test -cover .
```

Fuzzing (runs until you stop it, or for the given time):

```bash
go test -run "^$" -fuzz FuzzParse -fuzztime 60s .
```

Benchmarks:

```bash
go test -run "^$" -bench . .
```

## Last recorded results

Windows 11, Go 1.27, 12th-gen Core i5:

| Check | Result |
|-------|--------|
| `go vet .` | clean |
| `go test .` | pass |
| `go test -race .` | pass |
| Statement coverage | 94.1 % |
| Fuzzing | 773 647 executions in 40 s on 2.0.0, plus a 20 s run on 2.1.0; no failure |
| Cross-compilation | windows, linux, darwin build |

## What is tested

### Scanner — `scan_test.go`

| Test | What it proves |
|------|----------------|
| `TestParseEvents` | the exact sequence of `Begin` / `End` / `Value` events, keys, child counts and raw byte ranges |
| `TestParseValid` | scalars, nesting, escaped quotes, strings longer than the fast path, BOM, JSON Lines, concatenated JSON |
| `TestParseInvalid` | 19 malformed inputs, each checked for the **exact byte offset** and message of the error |
| `TestParseDepthLimit` | nesting beyond 10 000 levels is rejected instead of overflowing the stack |
| `TestLineCol` | offset → line/column conversion used in error messages |
| `TestUnesc` | escape decoding matches `encoding/json`, including `\u` escapes and surrogate pairs; malformed escapes never panic |
| `TestAppendCompact` | whitespace removal matches `json.Compact` |
| `TestRoundTrip` | **400 random documents** (deep nesting, awkward strings full of quotes, backslashes, brackets, emoji): `--minify` must equal `json.Compact`, `--pretty` must equal `json.Indent`, and the number of leaves must equal a reference walk over the decoded document |
| `FuzzParse` | arbitrary bytes never cause a panic in any handler, and everything `json.Valid` accepts is accepted |

### Command line — `cli_test.go`

These tests call `run()` — the real program entry point — with arguments, a stdin reader and captured stdout/stderr, so they exercise the tool exactly as a user does.

| Area | Tests |
|------|-------|
| v1 behaviour | `TestKeys`, `TestKeysSort`, `TestValues`, `TestValuesContainersAndScalars`, `TestValuesGlobAndIgnoreCase`, `TestTemplates`, `TestPipeList`, `TestStdinJSON`, `TestParseArgsCompat` |
| Cache | `TestCache` (off by default, content is valid JSON, never overwritten, reading a cache, `-c false`, naming), `TestCacheFileName` |
| New modes | `TestTree`, `TestFlat`, `TestPrettyMinify`, `TestQuery`, `TestParseQuery`, `TestFindAndGrep`, `TestContainsFold`, `TestSchema`, `TestGenTypeScript`, `TestGenGo`, `TestStats`, `TestTable`, `TestCSV`, `TestDiff` |
| Inputs | `TestHTTP` (a local test server: custom headers, user agent, 12 parallel downloads reported in order, HTTP 404, non-JSON response), `TestGlobAndMultipleInputs` |
| Errors | `TestErrors` (position, snippet and caret; one bad input does not stop the others), `TestArgErrors` (every invalid command line exits with code 2) |
| Presentation | `TestColorModes` (colours never alter the text; `NO_COLOR`), `TestFancyLayouts` (every mode rendered with colours on), `TestStyleHelpers` (number formatting, text width of CJK/combining characters, truncation, bars), `TestHelpAndVersion` |

### Counting, filtering, folders, merging — `features_test.go`

| Test | What it proves |
|------|----------------|
| `TestCount` | `--count` prints one number in every mode; a selected array is one value, its items are many |
| `TestTally` | `--tally` for `-q`, `-k` and the key list; sorting, `-n`, containers; the difference between `-k` (any depth) and a path (exact position) |
| `TestLimitEverywhere` | `-n` in keys, values, query, find, flat and schema, each with its stderr note; `--quiet` silences it |
| `TestRawAndCompact` | `--raw` unescapes strings and leaves containers as JSON; `--jsonl` gives one value per line |
| `TestWhere` | all seven operators, quoting, numbers vs text, `null`/`true`/`false`, missing fields, nested arrays, repeated conditions, `--where` without `-q`, and four malformed conditions |
| `TestSelectionScopesOtherModes` | `-q` narrowing `-k`, `-S`, `-t`, `-s` and `--gen` |
| `TestAnyChildWorksOnObjects` | `[]` iterates object members like jq, and `*` never matches more than one level |
| `TestSchemaDepthAndJSON` | `-S -D`, and `-S --json` parsed back, including a field with two types |
| `TestDiffAlignsScalarArrays` | insertion and removal in the middle of an array, in-place replacement, arrays of objects, `--brief`, `--exit-code`, root and empty arrays |
| `TestDiffLargeArraysFallBackToPositions` | arrays too large to align are still compared correctly |
| `TestExitCodeForSearches` | `--exit-code` for `-q` and `-F` |
| `TestFolderInput` | a folder as input, `-R`, folders in a stdin list, cache files skipped, empty folder |
| `TestMerge` | merged values, tally, count, keys, table, schema, stats and code generation; `-q` applied per input |
| `TestMergeSkipsBrokenInputs` | a truncated file contributes nothing to merged output; the closing verdict line |
| `TestManyInputsKeepOrder` | 60 files with 1, 2 and 16 parallel loads always come out in order |
| `TestGzipAndUTF16` | gzip files (also from stdin and folder scans), UTF-16 LE and BE, a corrupt gzip |
| `TestFormatHints` | the `hint:` line for ZIP, Zstandard, bzip2 and HTML |

Notable details:

- `TestGenGo` feeds the generated structs to `go/format`, so the output is guaranteed to be valid Go.
- `TestCSV` reads the output back with `encoding/csv`.
- `TestHTTP` never touches the internet; it uses `net/http/httptest`.
- Tests that write cache files run inside a temporary directory.

### Benchmarks

`BenchmarkScan` measures the bare scanner; `BenchmarkStdlibUnmarshal` is the reference; the others measure complete modes on a generated 6 MB document.

```
BenchmarkScan              1145.81 MB/s        0 B/op        0 allocs/op
BenchmarkStdlibUnmarshal     73.58 MB/s 34531430 B/op  1000793 allocs/op
BenchmarkKeys               791.48 MB/s     4816 B/op       49 allocs/op
BenchmarkValues             735.29 MB/s    52962 B/op      536 allocs/op
BenchmarkSchema             588.66 MB/s     5309 B/op      149 allocs/op
BenchmarkFind               486.94 MB/s     6018 B/op       32 allocs/op
BenchmarkQuery              450.32 MB/s  1601674 B/op    20019 allocs/op
BenchmarkStats              425.03 MB/s    15345 B/op      354 allocs/op
BenchmarkFlat               389.32 MB/s     1122 B/op       18 allocs/op
BenchmarkMinify             361.12 MB/s      200 B/op        5 allocs/op
BenchmarkTree               174.79 MB/s  1886546 B/op    99947 allocs/op
```

## What is not covered by automated tests

- The real terminal: ANSI/UTF-8 console setup on Windows and terminal-width detection are platform system calls and are not exercised by the suite. Layout code is tested with colours forced on and a fixed width.
- Real internet endpoints (only a local HTTP server is used).
- Very large files are covered by manual benchmarking, not by a test.

## Writing a new test

Use the `ja` helper: it runs the program and returns stdout, stderr and the exit code.

```go
func TestMyMode(t *testing.T) {
    r := ja(t, `{"a":1}`, "-p", "--my-mode")   // second argument is stdin ("" = none)
    eq(t, r.rc, 0)
    eq(t, lines(r.out), []string{"expected line"})
}
```

`tmpFile` creates a file in a temporary directory, `chdir` switches directory for the duration of a test, and the `ansi` regexp strips colour codes.
