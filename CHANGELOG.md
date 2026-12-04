# Changelog

> 🇧🇷 [Versão em português](CHANGELOG.pt-BR.md)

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
