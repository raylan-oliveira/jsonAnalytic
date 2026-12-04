# Changelog

> 🇧🇷 [Versão em português](CHANGELOG.pt-BR.md)

## 2.1.0 — 2026-12-03

Driven by a field report of analysing a 70 MB corpus of twelve real files.

### Added

- **Folders as input**: `ja ./data` reads every JSON file in a folder; `-R` includes subfolders. Cache files (`*_cache.json`) are skipped.
- **`-m` / `--merge`**: treat all inputs as one. Keys, `-k` values, statistics, schema, code generation and tables then describe the whole set (`ja ./data -k url -m`).
- **`--count`**: print just a number — unique keys, unique values, query matches, search hits, leaves, schema paths or table rows.
- **`--tally`**: print `value<TAB>count` for query results, `-k` values or the key list.
- **`-w` / `--where 'PATH OP VALUE'`**: declarative filter on selected items (`== != < <= > >= ~=`), repeatable.
- `-q` now scopes other modes: `-q PATH` with `-k`, `-S`, `-s`, `-t` or `--gen` looks only at the selection.
- `-r` / `--raw` and `--compact` / `--jsonl` for query output.
- `-S -D N` (depth limit) and `-S --json`.
- `--diff --brief` and `--exit-code` (also for `-q`, `-F`, `-g`).
- Gzip input is unpacked and UTF-16 input converted automatically.
- A `hint:` line when a file looks like ZIP, Zstandard, bzip2 or HTML.
- A closing `N inputs: X ok · Y failed (…)` line when an input fails.
- `PATH SYNTAX` section in `--help`.

### Changed

- `-n` now limits every list (keys, values, matches, flat lines, schema paths), not only table rows, and says on stderr how much was left out.
- `[]` and `[*]` iterate object members as well as array items, like jq. Previously they matched array items only and returned nothing on objects.
- **Diff aligns arrays of plain values** instead of comparing by position, so an inserted value is one `+` line. On two versions of a real API description this turned 292 reported changes into the 20 real ones.
- Inputs are loaded a few at a time, ahead of the one being processed, and freed after scanning. Previously all inputs were loaded at once.
- `-j` / `--jobs` now bounds every kind of input, not just URLs.

### Fixed

- With several inputs and `-T`, there was no way to get a single table (now `-m`).
- `-q` combined with `-k` silently ignored `-k`.

## 2.0.0 — 2026-12-03

Complete rewrite in Go. The Python implementation moved to `legacy/`.

### Added

- Single-pass, zero-allocation JSON scanner (~1 GB/s).
- New modes: `--tree`, `--stats`, `--schema`, `--flat`, `--query`, `--find`, `--grep`, `--table`, `--csv`, `--pretty`, `--minify`, `--gen ts|go`, `--diff`.
- True-colour terminal output: gradient headers, bars, rainbow tree guides, boxed tables, highlighted search matches; automatically plain when piped. `--color`, `NO_COLOR`, `FORCE_COLOR`.
- Inputs: several files per command, globs, parallel URL downloads (`--jobs`), custom headers (`-H`), `--timeout`, raw JSON on stdin, JSON Lines and concatenated JSON.
- Key globs (`-k 'user*'`) and case-insensitive matching (`-I`).
- `--sort name|count` for the key list; `--depth`, `--limit`, `--indent`, `--quiet`.
- Syntax errors with line, column and a source snippet; meaningful exit codes.
- Test suite (93.8 % coverage), fuzz target and benchmarks.
- Build scripts for Windows, Linux and macOS (amd64 and arm64).
- Documentation in English and Portuguese: usage reference, architecture, testing, migration guide, tour of public APIs.

### Changed

- The cache file is now opt-in (`-c`); see `docs/MIGRATION.md` for this and the other intentional differences from v1.
- Keys are listed in document order instead of breadth-first.
- Nested values printed by `-k` are JSON instead of Python `repr`.
- Status and error messages go to stderr.

### Fixed

- v1 skipped keys that sit inside nested arrays (for example `{"x":[[[{"deep":1}]]]}` never listed `deep`).
- v1 became unusably slow on large files (quadratic duplicate checks).

### Removed

- The Python runtime and the `requests` dependency.

## 1.x

The original Python script: list keys, list values of keys (`-k`), stdin lists (`-p`), URL input, cache files and `-rk` / `-rv` templates.
