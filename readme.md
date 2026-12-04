# jsonAnalytic

**Explore, search and reshape JSON at native speed.** One small binary, zero dependencies, full colour — for Windows, Linux and macOS.

> 🇧🇷 [Leia em português](readme.pt-BR.md)

```
    ╻ ┏━┓ ┏━┓ ┏┓╻ ┏━┓ ┏┓╻ ┏━┓ ╻   ╻ ╻ ╺┳╸ ╻ ┏━╸
    ┃ ┗━┓ ┃ ┃ ┃┗┫ ┣━┫ ┃┗┫ ┣━┫ ┃   ┗┳┛  ┃  ┃ ┃
  ┗━┛ ┗━┛ ┗━┛ ╹ ╹ ╹ ╹ ╹ ╹ ╹ ╹ ┗━╸  ╹   ╹  ╹ ┗━╸
```

jsonAnalytic answers the questions you have when someone hands you an unknown JSON file or API:
*what keys are in here? what values does `status` take? what does the structure look like? where is that e-mail address? what changed since yesterday?*

Version 2 is a complete rewrite in Go of the original Python script. It keeps every feature of v1 and adds a dozen more, while being orders of magnitude faster.

## Highlights

- **Fast** – a hand-written, zero-allocation scanner reads JSON at **~1 GB/s**; a 163 MB file is fully analysed in about a third of a second.
- **Colourful** – true-colour output, gradients, bars, rainbow tree guides and boxed tables. Colours switch off automatically when you pipe the output, so it stays script-friendly.
- **Everything is an input** – files, whole folders, globs, URLs (fetched in parallel), raw JSON on stdin, lists of files/URLs on stdin, JSON Lines, gzip.
- **Count and filter without a query language** – `--count`, `--tally`, `-n` and a declarative `--where`.
- **14 modes** – keys, values, tree, stats, schema, flat, query, find, grep, table, CSV, pretty/minify, code generation (TypeScript / Go) and diff.
- **Portable** – a single static executable, no runtime, no `pip install`.
- **Tested** – 94 % statement coverage, fuzzing and a round-trip check against Go's standard library. See [docs/TESTING.md](docs/TESTING.md).

## Install

You need [Go 1.21+](https://go.dev/dl/) to build it.

```bash
git clone https://github.com/raylan-oliveira/jsonAnalytic.git
```

```bash
cd jsonAnalytic
```

```bash
go build -trimpath -ldflags "-s -w" -o ja.exe .
```

On Linux/macOS use `-o ja`. To produce binaries for every platform in `dist/`, run `build.bat` (Windows) or `./build.sh` (Linux/macOS). Put the binary somewhere on your `PATH` and you are done.

## Quick tour

All examples use [`examples/sample.json`](examples/sample.json).

### Keys — what is in this file? (default mode)

```bash
ja examples/sample.json --sort count
```

```
▌ examples/sample.json  1.2 KB
  KEY               COUNT                TYPES        SAMPLE
  name                  7  ████████████  string       "Ana"
  id                    4  ██████▉       number       1
  email                 4  ██████▉       string|null  "ana@example.com"
  active                4  ██████▉       bool         true
  ...
✓ 31 unique keys · 62 occurrences · <1ms
```

### Values — what does a key contain?

```bash
ja examples/sample.json -k name url
```

Prints every *unique* value of `name` and `url`. Globs work too: `-k 'user*'`.

### Tree

```bash
ja examples/sample.json -t -D 2
```

```
◆ {9}
├─ store: "Mercado Central"
├─ open: true
├─ address {3}
│  ├─ city: "Fortaleza"
│  ├─ state: "CE"
│  └─ geo {…2}
├─ users [4]
│  ├─ 0 {…6}
...
```

### Query + table

```bash
ja examples/sample.json -q .products -T
```

```
╭───────┬─────────────────┬───────┬───────┬──────╮
│ sku   │ name            │ price │ stock │ dims │
├───────┼─────────────────┼───────┼───────┼──────┤
│ A-100 │ Café "Especial" │  32.5 │   120 │ {2}  │
│ B-200 │ Açúcar Mascavo  │    12 │     0 │ {2}  │
│ C-300 │ Chá 🍵 Verde    │  18.9 │    45 │ null │
╰───────┴─────────────────┴───────┴───────┴──────╯
```

### Search

```bash
ja examples/sample.json -F ana
```

```
.users[0].name = "Ana"
.users[0].email = "ana@example.com"
.users[3].url = "https://example.com/ana2"
...
```

### A whole folder at once

```bash
ja ./data -k url -m
```

Every distinct `url` found in any JSON file of the folder. `-m` (merge) makes keys, values, statistics, schemas and tables describe all the inputs together; `-R` includes subfolders.

### Count, tally, filter

```bash
ja examples/sample.json -q ".users[]" --count
```

```bash
ja examples/sample.json -q ".users[].name" --tally --sort count
```

```
Ana     2
Bruno   1
Carla   1
```

```bash
ja examples/sample.json -q ".users[]" -w "active==true" -w "id>1" -T -k id name
```

### And more

```bash
ja examples/sample.json -s
```

```bash
ja examples/sample.json -S
```

```bash
ja examples/sample.json --gen ts
```

```bash
ja old.json -d new.json
```

```bash
cat examples/list_jsons.txt | ja -p -s
```

## All modes at a glance

| Flag | Mode | What it does |
|------|------|--------------|
| *(none)* | **keys** | every unique key, with count, types and a sample value |
| `-k K...` | **values** | unique values of the given keys (exact names or globs) |
| `-t` | **tree** | indented tree with rainbow guides; `-D N` limits depth |
| `-s` | **stats** | dashboard: size, depth, type distribution, top keys, number/string facts |
| `-S` | **schema** | every structural path with types, counts and optional-field markers |
| `-f` | **flat** | one `path = value` line per leaf — perfect for `grep` and `diff` |
| `-q PATH` | **query** | select values with a jq-like path: `.users[].name`, `..id`, `.a[0]` |
| `-F TEXT` | **find** | case-insensitive text search in keys and values |
| `-g REGEX` | **grep** | regular-expression search in keys and values |
| `-T` | **table** | array of objects / JSON Lines as a boxed table |
| `--csv` | **csv** | the same rows as CSV |
| `--pretty` / `--minify` | **format** | re-indent or compact a document (also validates it) |
| `--gen ts\|go` | **codegen** | TypeScript interfaces or Go structs inferred from the data |
| `-d OTHER` | **diff** | structural, leaf-by-leaf comparison with another file or URL |

Options that work across modes: `-m` merge inputs, `-R` recurse into folders, `--count`, `--tally`, `-n N`, `-w/--where`, `-r/--raw`, `--jsonl`.

The complete reference, with every option and many examples, is in **[docs/USAGE.md](docs/USAGE.md)**.

## Performance

Measured on a 12th-gen Core i5 laptop (Windows 11) with a 163 MB file holding 7.3 million values:

| Task | Time |
|------|------|
| `ja big.json` (list keys) | 0.34 s |
| `ja big.json -k city` | 0.32 s |
| `ja big.json -s` | 0.42 s |
| `ja big.json -S` | 0.33 s |
| `ja big.json -q '.users[].address.geo.lat'` | 0.56 s |
| `ja big.json -F foxtrot1234` | 0.47 s |
| `ja big.json --minify` | 0.52 s |
| Python `json.load` alone, for reference | 1.27 s |
| jsonAnalytic v1 (Python), list keys | did not finish within 10 minutes |

On a 2 MB file v1 takes 1.5 s and v2 takes 0.06 s, most of which is process start-up.
The raw scanner benchmark reports **1.1 GB/s with 0 allocations**, about 15× faster than `encoding/json`. How this is achieved is explained in [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md); reproduce the numbers with `go test -bench . -run ^$`.

## Coming from v1 (Python)?

Every v1 command line still works — `-i`, `-p`, `-k`, `-c`, `-rk`, `-rv` and their long names are all accepted. There are a few deliberate behaviour changes (the cache file is now opt-in, for example). See **[docs/MIGRATION.md](docs/MIGRATION.md)**. The original script is preserved in [`legacy/`](legacy/).

## Documentation

| Document | Contents |
|----------|----------|
| [docs/USAGE.md](docs/USAGE.md) | full command-line reference and recipes |
| [docs/EXEMPLOS.md](docs/EXEMPLOS.md) | guided tour analysing real public APIs (in Portuguese) |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | how the code is organised and why it is fast |
| [docs/TESTING.md](docs/TESTING.md) | the test suite, fuzzing, benchmarks, coverage |
| [docs/MIGRATION.md](docs/MIGRATION.md) | differences from the Python version |
| [CONTRIBUTING.md](CONTRIBUTING.md) | how to build, test and add a new mode |
| [CHANGELOG.md](CHANGELOG.md) | release history |
| [readme.pt-BR.md](readme.pt-BR.md) | this page in Portuguese; every document above also has a `.pt-BR.md` version |
