# jsonAnalytic — usage reference

> 🇧🇷 [Versão em português](USAGE.pt-BR.md)

```
ja [options] <file | folder | glob | URL | -> ...
cat list.txt | ja -p [options]
```

Run `ja --help` for a coloured summary. This document describes every option in detail.

- [Inputs](#inputs)
- [Modes](#modes)
  - [keys](#keys-default) · [values](#values--k) · [tree](#tree--t) · [stats](#stats--s) · [schema](#schema--s) · [flat](#flat--f)
  - [query](#query--q) · [find / grep](#find--f-and-grep--g) · [table / csv](#table--t-and-csv) · [pretty / minify](#pretty-and-minify)
  - [codegen](#code-generation---gen) · [diff](#diff--d)
- [Counting, limiting and filtering](#counting-limiting-and-filtering)
- [Folders and merging](#folders-and-merging)
- [The cache file](#the-cache-file--c)
- [Templates](#templates--rk-and--rv)
- [Colours and output](#colours-and-output)
- [Exit codes](#exit-codes)
- [Parsing rules](#parsing-rules)
- [Recipes](#recipes)

---

## Inputs

Anything that is not an option is an input. `-i` / `--input` is accepted for compatibility with v1 but is optional.

| Input | Example | Notes |
|-------|---------|-------|
| File | `ja data.json` | read fully into memory |
| Several files | `ja a.json b.json` | processed in order, each with its own header |
| Glob | `ja "logs/*.json"` | expanded by `ja` itself, so it also works in `cmd.exe` and PowerShell |
| Folder | `ja ./data` | every JSON file in it, sorted by name; `-R` includes subfolders (see [Folders and merging](#folders-and-merging)) |
| URL | `ja https://api.example.com/items` | `http://` or `https://`; sent with a browser-like `User-Agent` |
| Raw JSON on stdin | `curl -s URL \| ja -t` | detected automatically; `-p` or `-` make it explicit |
| List on stdin | `cat list.txt \| ja -p` | one file, glob or URL per line; blank lines and `# comments` are skipped |

**Order matters for `-k` and `-i`**: both take *all* following words up to the next option. Put inputs first (`ja data.json -k name url`) or use `-i` (`ja -k name url -i data.json`).

How stdin is interpreted: if it starts with `{`, `[` or `"` — or parses as a JSON scalar — it is a JSON document named `stdin`; otherwise every line is treated as an input name.

Multi-document inputs are supported everywhere: **JSON Lines** (`.jsonl`, `.ndjson`) and concatenated JSON are read as a sequence of root values. A UTF-8 byte-order mark is ignored. Gzip-compressed input (`data.json.gz`) is unpacked automatically, and UTF-16 text with a byte-order mark — what Windows PowerShell 5 writes with `>` — is converted.

### HTTP options

| Option | Meaning |
|--------|---------|
| `-H, --header 'Name: value'` | add a request header; repeat for several |
| `--timeout SEC` | per-request timeout, default 30 |
| `-j, --jobs N` | how many inputs to load in parallel, ahead of the one being processed; default 8 |

Inputs are loaded in parallel, a few ahead of the one being processed, and released as soon as they have been scanned — so a folder with thousands of files never sits in memory at once. Results are still printed in the order you gave them. A response with status 400 or above is reported as an error.

```bash
ja https://api.example.com/me -H "Authorization: Bearer TOKEN" -t
```

---

## Modes

Exactly one mode runs per invocation. Without a mode flag, `ja` lists keys; with only `-k` it lists values; with only `-q` it prints the query result.

When `-q` (or `--where`) is combined with `-k`, `-S`, `-s`, `-t`, `-T`, `--csv` or `--gen`, that mode looks only at the selected values: `ja data.json -q '.users[]' -S` is the schema of one user.

### keys (default)

```bash
ja data.json
```

Lists every distinct member name found anywhere in the document, in order of first appearance.

- On a terminal you get a table: key, number of occurrences, a bar, the types seen for that key and a sample value.
- When piped, you get exactly one key per line — same as v1.
- `--sort name` or `--sort count` changes the order.
- `--count` prints just the number of unique keys; `--tally` prints `key<TAB>occurrences`; `-n N` shows the first N.
- `-rk TEMPLATE` formats each key yourself (see [Templates](#templates--rk-and--rv)).

### values (`-k`)

```bash
ja data.json -k name url
```

Prints the **unique** values of the given keys, wherever they appear in the document. Uniqueness is per `(key, value)` pair and per input.

- Strings are printed unquoted and unescaped; numbers, booleans and `null` as they are; objects and arrays as compact JSON.
- Key patterns may be globs: `-k 'user*' '*_id'`. Quote them so your shell does not expand them.
- `-I` makes key matching case-insensitive.
- With several keys (or a glob) the terminal view prefixes each value with its key: `name │ Ana`.
- `-rv TEMPLATE` formats each value yourself.
- `--count` prints how many unique values there are; `--tally` prints `value<TAB>occurrences` (order it with `--sort count`); `-n N` limits the list.
- `-k` looks for the key **at any depth**. To tally a field at one exact position, use a path instead: `-q '.packages[].type' --tally`.

### tree (`-t`)

```bash
ja data.json -t -D 3
```

Draws the document as a tree. Containers show their size (`users [4]`, `address {3}`); array items are labelled with their index.

- `-D N` / `--depth N` collapses everything below level N to `{…n}` / `[…n]`.
- Strings longer than 120 bytes are shortened, with the full size shown: `"Lorem ipsum…" (4.2 KB)`.
- `-q PATH -t` draws only the selected part.

### stats (`-s`)

```bash
ja data.json -s
```

A dashboard with:

- **Overview** – size, number of documents, number of values, maximum depth, unique keys, scan time and throughput.
- **Types** – how many strings, numbers, booleans, nulls, objects and arrays, with bars and percentages.
- **Details** – total/average/longest string, min/max/average/sum of numbers, integer vs decimal counts, array and object sizes, empty containers.
- **Top keys** – the most frequent keys (10 by default, change with `-n N`).
- **Values per depth** – a histogram of how deep the data lives.

### schema (`-S`)

```bash
ja data.json -S
```

Infers the structure. Each line is a path where array positions are generalised to `[]`:

```
PATH                    TYPES            COUNT  SAMPLE
.users[]                object               4
.users[].email          string|null          4  "ana@example.com"
.users[].nickname?      string               1  "bru"
```

A trailing `?` marks a field that is missing from some of the objects at that position (an optional field). When piped, the output is tab-separated: `path<TAB>types<TAB>count`. `--paths` is an alias.

- `-D N` stops at depth N — essential for documents with thousands of dynamic keys, where the full schema has one line per key.
- `--json` prints an array of `{"path", "types", "count", "optional"}` objects, ready for another program.
- `-n N` limits the number of lines; `--count` prints how many paths there are.

A position that holds values of different types lists all of them (`string|null`); `types` is an array in the JSON form.

### flat (`-f`)

```bash
ja data.json -f
```

One line per leaf value, with its exact path:

```
.address.geo.lat = -3.7319
.users[0].name = "Ana"
.meta["generated at"] = "2026-12-03T21:00:00Z"
.meta.empty = {}
```

Values stay in JSON form. Empty objects and arrays count as leaves. `-n N` limits the lines and `--count` prints how many leaves there are. Paths use the same syntax as `-q`, so you can copy one straight into a query. This format is ideal for `grep`, `sort`, `diff` and friends.

### query (`-q`)

```bash
ja data.json -q ".users[].name"
```

Selects values by path. The syntax is a small, predictable subset of jq:

| Syntax | Meaning |
|--------|---------|
| `.` | the root |
| `.name` | member `name` (the leading dot is optional) |
| `.["odd key"]` or `['odd key']` | member whose name is not a plain identifier |
| `[3]` | array item 3 (zero-based) |
| `[]`, `[*]` or `.*` | every child, **one level down**: the items of an array or the members of an object |
| `..` | any depth: `..id` finds every `id` in the document |

Examples: `.users[0]`, `.users[].address.city`, `..price`, `.*.name`, `.[0]` (first item of a root array).

Each match is printed as JSON (`--indent N` controls indentation, default 2). On a terminal each result is preceded by its concrete path. `-q` also combines with `--table` and `--csv` to choose what to tabulate.

| Option | Effect |
|--------|--------|
| `--count` | print only the number of matches |
| `--tally` | print each distinct value with the number of times it was selected |
| `-r, --raw` | print strings without quotes or escapes (objects and arrays stay JSON) |
| `--compact`, `--jsonl` | one compact JSON value per line |
| `-n N` | at most N results |
| `-w, --where` | keep only results that satisfy a condition (see [Counting, limiting and filtering](#counting-limiting-and-filtering)) |
| `--exit-code` | exit with status 1 when nothing matched |

`.a` selects **one** value (the array itself); `.a[]` selects its items. So `-q .a --count` prints `1` and `-q '.a[]' --count` prints the number of items. Never count output lines — one value can span many.

A `*` or `[]` never crosses more than one level; use `..` when you mean any depth.

### find (`-F`) and grep (`-g`)

```bash
ja data.json -F "example.com"
```

```bash
ja data.json -g "^\d{4}-\d{2}-\d{2}"
```

Search **both keys and scalar values**. `-F` is a case-insensitive plain-text search; `-g` takes a [Go regular expression](https://pkg.go.dev/regexp/syntax) (add `-I` to ignore case). Results are `path = value` lines with the matching text highlighted.

- When a key matches and its value is a container, the line shows `{…}` or `[…]`.
- The pattern is matched against the raw JSON text of strings (escape sequences are not decoded), without the surrounding quotes.
- `--count` prints the number of matches, `-n N` limits them, `--exit-code` exits with status 1 when there are none.
- Ignoring case is `-I` (capital). `-i` is the input option, so `-g -i text` searches for the text `-i`.

### table (`-T`) and csv

```bash
ja data.json -q .users -T
```

```bash
ja data.json -q .users --csv > users.csv
```

Turns rows of objects into a table. What counts as a row:

- if the selected value is an **array**, each item is a row;
- for **JSON Lines**, each document is a row;
- if `-q` matches several values, each match is a row.

Columns are the union of the members of all rows, in order of first appearance. Items that are not objects go into a `value` column.

| Option | Effect |
|--------|--------|
| `-k col1 col2` | show only these columns, in this order |
| `-n N` | stop after N rows (the summary still reports the total) |

In the table view nested values are summarised (`{2}`, `[3]`), numbers are right-aligned, long cells are shortened and, on a terminal, columns shrink or are hidden to fit the window width (the summary tells you how many were hidden). In CSV nothing is shortened and nested values are written as compact JSON.

With several inputs, each one produces its own table; add `-m` to get a single table for all of them.

### pretty and minify

```bash
ja data.json --pretty --indent 4
```

```bash
ja data.json --minify > data.min.json
```

Re-formats the document, colouring it when the output is a terminal. Both modes fail with a precise error on invalid JSON, so they double as a validator. JSON Lines stay one document per line under `--minify`.

### code generation (`--gen`)

```bash
ja data.json --gen ts
```

```bash
ja data.json --gen go
```

Infers types from the data and writes TypeScript interfaces or Go structs.

- Fields missing from some objects become optional (`field?:` in TypeScript, `*T` with `omitempty` in Go).
- Values that are sometimes `null` become `T | null` / `*T`.
- Numbers are `number` in TypeScript; in Go they are `int64` unless a decimal was seen, then `float64`.
- Nested objects become their own named types; array item types are named after the singular of the field (`users` → `User`).
- Mixed-type positions become a union in TypeScript and `any` in Go.

### diff (`-d`)

```bash
ja old.json -d new.json
```

Compares two documents leaf by leaf, ignoring formatting and member order:

```
~ .rating = 4.7 → 4.8
- .tags[2] = "24h"
+ .new[0] = 1
```

`~` changed, `-` only in the first document, `+` only in the second. The second document may also be a URL. Values are compared as written, so `1` and `1.0` are reported as different.

Arrays of plain values (enum lists, tags) are aligned before comparing, so a value inserted in the middle shows up as a single `+` line instead of shifting every later position. Arrays that contain objects or other arrays are compared position by position.

- `--brief` prints only the totals: `20 changed · 5223 added · 6 removed · 69019 unchanged`.
- `--exit-code` makes the exit status 1 when the documents differ.

---

## Counting, limiting and filtering

These options work the same way in every mode where they make sense.

### `--count` — how many?

Prints a single number and nothing else:

| Command | The number is |
|---------|---------------|
| `ja f.json --count` | unique keys |
| `ja f.json -k type --count` | unique values of `type` |
| `ja f.json -q '.items[]' --count` | values selected by the path |
| `ja f.json -F text --count` | search matches |
| `ja f.json -f --count` | leaves |
| `ja f.json -S --count` | schema paths |
| `ja f.json -q .items -T --count` | table rows |

No match gives `0` and exit status 0.

### `--tally` — how many of each?

Prints `value<TAB>count`, one line per distinct value. It replaces `sort | uniq -c`, which does not exist on Windows.

```bash
ja examples/sample.json -q ".users[].name" --tally --sort count
```

```
Ana     2
Bruno   1
Carla   1
```

- With `-q`: the values selected by the path (an exact position).
- With `-k`: the values of that key at any depth; with several keys the key comes first (`key<TAB>value<TAB>count`).
- With no mode: `key<TAB>occurrences`.
- `--sort count` puts the most frequent first, `--sort name` orders alphabetically, `-n N` keeps the top N.
- `--tally --count` prints the number of distinct values.

### `-n N` — at most N

Limits the items shown: keys, values, query results, search matches, flat lines, schema paths, table rows and the top keys of `--stats`. When something is left out, a note goes to stderr (`… 120 more keys (raise -n to see them)`); `--quiet` silences it. There is no limit by default.

### `--where` — keep only what matches

```bash
ja data.json -q ".users[]" -w "active==true" -w "age>=18" -T
```

A condition is `PATH OP VALUE`:

- `PATH` is relative to each selected value and uses the same syntax as `-q` (`name`, `address.city`, `tags[]`).
- `OP` is one of `==` `!=` `<` `<=` `>` `>=` `~=` (regular expression). A single `=` means `==`.
- `VALUE` may be quoted. Numbers compare as numbers, everything else as text; `true`, `false` and `null` are written as such.

Rules:

- Repeat `--where` to require several conditions (AND).
- If `PATH` reaches several values (`tags[]==x`), the condition holds when **any** of them satisfies it.
- `!=` holds when **no** value at the path equals the literal — including when the field is missing.
- Without `-q`, `--where` filters the items of the root array.
- It narrows every mode built on a selection: `-k`, `--tally`, `--count`, `-T`, `--csv`, `-S`, `-s`, `--gen`.

This is deliberately not a programming language: there are no functions, no `and`/`or` nesting and no variables. When you need those, pipe `--jsonl` into `jq`.

---

## Folders and merging

A folder is an input like any other:

```bash
ja ./data -k url
```

It stands for every file in it whose name ends in `.json`, `.jsonl`, `.ndjson` or `.geojson` (or one of those plus `.gz`), in alphabetical order. `-R` also descends into subfolders. Files named `*_cache.json` are skipped, so caches written by `-c` are never counted twice; you can still name one explicitly.

By default each input is reported on its own. **`-m` / `--merge` treats all inputs as a single document**:

```bash
ja ./data -k url -m
```

prints every distinct `url` found in any file of the folder, once. Merging applies to the modes that summarise:

| Mode | With `-m` |
|------|-----------|
| key list | one list of unique keys, counts added up |
| `-k` | one de-duplicated list (or one `--tally`) for all inputs |
| `-s` | one dashboard, with the number of files |
| `-S`, `--gen` | one schema: a field missing from some files is marked optional |
| `-T`, `--csv` | one table with the rows of every input |

The other modes (`-t`, `-f`, `-q`, `-F`, `-g`, `--pretty`, `-d`) keep reporting input by input.

`-m` works with any way of giving several inputs — folders, globs, several names, a stdin list — and can be combined with `-q`/`--where`, which are applied to each input before merging. A file that fails to parse is left out entirely and reported at the end:

```
12 inputs: 11 ok · 1 failed (tokenizer.json)
```

---

## The cache file (`-c`)

Inherited from v1. With `-c`, the keys and values modes also write a file containing every key/value pair they saw, as a JSON array of single-member objects:

```json
[
    {"store":"Mercado Central"},
    {"address":{"city":"Fortaleza","state":"CE"}}
]
```

- It is **off by default** in v2. Enable with `-c` or `-c true`; `-c false` is accepted too.
- The name follows the v1 rules: `_<file name without .json>_cache.json`, `_<host>_cache.json` for a URL, `_stdin_cache.json` for stdin, or `_<key1>_<key2>_cache.json` when `-k` is used. Names are limited to 50 characters and unsafe characters become `_`.
- An existing cache file is never overwritten; you get `[...] exist... Not created!` instead.
- A cache file is itself JSON, so you can analyse it later without re-downloading: `ja _stdin_cache.json -k url`. Reading a `*_cache.json` never produces another cache.

Messages about the cache go to stderr.

---

## Templates (`-rk` and `-rv`)

Format each key or value yourself:

```bash
ja data.json -rk "<{key}>\n"
```

```bash
ja data.json -k id -rv "{value};"
```

| In the template | Becomes |
|-----------------|---------|
| `{key}` (for `-rk`), `{value}` (for `-rv`), or `\1` | the key / value |
| `\n` | a line break |
| `\t` | a tab |
| `\\` | a backslash |

As in v1, **no line break is added automatically** — include `\n` if you want one. The second example prints `1;2;3;4;` on a single line. Template output is always plain text, even on a terminal.

---

## Colours and output

- Colours and rich layouts are used when stdout is a terminal, and switched off when the output is piped or redirected. Piped output is stable and meant for scripts.
- `--color always` forces colours (useful with `less -R`); `--color never` or `--no-color` disables them.
- The `NO_COLOR` environment variable disables colours; `FORCE_COLOR` / `CLICOLOR_FORCE` enable them.
- Git Bash (mintty) on Windows presents itself as a pipe, so colours are not auto-detected there — use `--color always`. Windows Terminal, PowerShell and `cmd.exe` work out of the box.
- `--quiet` removes the per-input header and the summary line.
- When several inputs are processed without colours, a line `Input: <name>` is written to **stderr** before each one, so stdout stays clean.
- Errors and cache messages always go to stderr.
- When `-n` cuts the output short, a note such as `… 120 more keys (raise -n to see them)` goes to stderr.
- With several inputs, a closing line such as `12 inputs: 11 ok · 1 failed (bad.json)` goes to stderr whenever an input failed.

---

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | everything succeeded — finding nothing is not an error, unless `--exit-code` is given |
| 1 | at least one input could not be read, downloaded or parsed (the others were still processed); or, with `--exit-code`, a query/search found nothing or a diff found differences |
| 2 | invalid command line, or no input |

Syntax errors show the exact position and the offending line:

```
✗ bad.json:2:6: expected ',' or ']'
  │   "x": 3}
  │      ^
```

When the first bytes look like a ZIP, Zstandard or bzip2 file, or like HTML, an extra `hint:` line says so.

---

## Parsing rules

The scanner is built for speed and for exploring real-world data, so it is strict about *structure* and relaxed about a few details:

- Structure is fully validated: brackets, commas, colons, string keys, literals.
- Numbers are not checked digit by digit: `01` or `1.2.3` are accepted as numbers.
- Inside strings, escape sequences and control characters are not validated.
- Duplicate keys are allowed; each occurrence is reported.
- Nesting is limited to 10 000 levels.

Anything that Go's `encoding/json` accepts is accepted by `ja` (this is enforced by the fuzz test).

---

## Recipes

Every URL mentioned in any JSON file of a folder:

```bash
ja ./data -k url -m
```

How many orders per status, in one file:

```bash
ja orders.json -q ".orders[].status" --tally --sort count
```

Large orders only, as a spreadsheet:

```bash
ja orders.json -q ".orders[]" -w "total>1000" --csv > big.csv
```

Which keys does this API return?

```bash
ja https://api.github.com/users/octocat
```

All distinct e-mail domains in a file:

```bash
ja users.json -k email | sed 's/.*@//' | sort -u
```

Turn an API response into a spreadsheet:

```bash
ja https://api.example.com/orders -q .data --csv > orders.csv
```

Find where a value lives, then extract every sibling:

```bash
ja data.json -F "ana@example.com"
```

```bash
ja data.json -q ".users[0]"
```

Errors in a log written as JSON Lines, as a table:

```bash
ja app.jsonl -T -k time level msg -n 50
```

Analyse many URLs at once and keep everything for later:

```bash
cat examples/list_jsons.txt | ja -p -c
```

```bash
ja _stdin_cache.json -k url
```

Did the deployment change the config?

```bash
ja https://staging.example.com/config -d https://prod.example.com/config
```

Start a typed client from a sample response:

```bash
ja response.json --gen ts > types.ts
```
