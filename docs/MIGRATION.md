# Migrating from v1 (Python) to v2 (Go)

> 🇧🇷 [Versão em português](MIGRATION.pt-BR.md)

v2 is a rewrite, but it was written to be a drop-in replacement: **every v1 command line is still valid**. The original script is kept in [`legacy/`](../legacy/) for reference.

## Command equivalence

| v1 | v2 |
|----|----|
| `python jsonAnalytic.py -i file.json` | `ja -i file.json` or just `ja file.json` |
| `python jsonAnalytic.py -i "https://host/api"` | `ja "https://host/api"` |
| `python jsonAnalytic.py -i file.json -k name url` | `ja file.json -k name url` |
| `cat list_jsons.txt \| python jsonAnalytic.py -p` | `cat list_jsons.txt \| ja -p` |
| `cat list_jsons.txt \| python jsonAnalytic.py -p -k url name` | `cat list_jsons.txt \| ja -p -k url name` |
| `python jsonAnalytic.py -i _stdin_cache.json` | `ja _stdin_cache.json` |
| `-rk '{key}\n'`, `-rv '\1;'` | unchanged |

All the old option names are accepted: `-i/--input_`, `-p/-P/-pipe/--pipe/--PIPE`, `-k/--keys_search`, `-c/--create_cache`, `-rk/--regex_key`, `-rv/--regex_value`.

## What changed on purpose

| Topic | v1 | v2 | Why |
|-------|----|----|-----|
| **Cache file** | written on every run unless `-c false` | written only with `-c` (or `-c true`) | v1 silently left `*_cache.json` files in the current folder after every command; for large inputs they could be several times bigger than the input |
| `-c` in pipe mode | `-c` *disabled* the cache | `-c` enables it, everywhere | v1 was inconsistent between `-i` and `-p` |
| Cache name with `-p -k` | always `_stdin_cache.json` | `_<keys>_cache.json`, like `-i -k` | consistency |
| Key order | breadth-first | document order (depth-first) | a consequence of single-pass scanning; use `--sort name` for a stable alphabetical order |
| Nested values with `-k` | Python `repr` (`{'a': 1}`, `True`, `None`) | JSON (`{"a":1}`, `true`, `null`) | the output is valid JSON and can be piped into other tools |
| `Input: … - All Keys:` line | printed on stdout in pipe mode | `Input: <name>` on **stderr**, only when there are several inputs | keeps stdout clean for pipelines |
| Messages (`create!`, errors) | stdout | stderr | same reason |
| Terminal output | plain | coloured tables and summaries | piped output is still plain, one item per line |
| Invalid JSON | Python traceback or `key not found` | `file:line:col: message` with the offending line; exit code 1 | |
| Nested arrays | keys inside them could be missed (`{"x":[[[{"deep":1}]]]}` never listed `deep`) | every key at any depth is found | v1 only unpacked two levels of nested lists |
| Dependencies | Python + `requests` (+ PyInstaller to ship) | none; one executable | |

## What stayed the same

- Unique keys by default; unique `(key, value)` pairs with `-k`.
- One item per line when the output is piped.
- Templates do not add a line break on their own.
- A cache file is never overwritten, and reading a `*_cache.json` never creates another one.
- The cache format: a JSON array of `{"key": value}` objects, readable by both versions.
- URLs are requested with a browser-like `User-Agent`.

## New in v2

Tree, statistics, schema, flat paths, queries, text/regex search, tables, CSV, pretty/minify, TypeScript/Go generation, diff, globs, several inputs per command, parallel downloads, custom headers, JSON Lines, raw JSON on stdin. See [USAGE.md](USAGE.md).

## Performance

The old "Multiprocessing coming soon" note is obsolete: v2 downloads in parallel and scans around 1 GB/s on a single core. On a 163 MB file v2 lists the keys in 0.34 s, where v1 had not finished after 10 minutes (its duplicate checks are quadratic).
