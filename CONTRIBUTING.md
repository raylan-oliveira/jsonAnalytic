# Contributing

> 🇧🇷 [Versão em português](CONTRIBUTING.pt-BR.md)

Thanks for wanting to improve jsonAnalytic.

## Setup

You only need [Go 1.21 or newer](https://go.dev/dl/). There are no dependencies to install.

```bash
go build -o ja.exe .
```

```bash
go test .
```

## Before sending a change

```bash
gofmt -l .
```

```bash
go vet .
```

```bash
go test -race .
```

`gofmt -l .` must print nothing. If you touched the scanner or a handler, also run the fuzzer for a minute and the benchmarks before and after:

```bash
go test -run "^$" -fuzz FuzzParse -fuzztime 60s .
```

```bash
go test -run "^$" -bench . .
```

## Ground rules

- **No third-party dependencies.** The single static binary is a feature.
- **No DOM.** Modes are `Handler`s over the scanner's event stream; do not decode the document into maps. Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) first.
- **Piped output is an interface.** What a mode prints when colours are off is consumed by scripts; do not change it without a very good reason, and never write decorations (headers, summaries) to stdout in that case.
- **Diagnostics go to stderr.**
- **Every behaviour has a test** in `cli_test.go`, driven through `run()`.
- Keep v1 command lines working (see [docs/MIGRATION.md](docs/MIGRATION.md)).

## Adding a mode

The step-by-step is at the end of [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md#adding-a-mode). Remember to update `helpText`, both `USAGE` files, the table in both readmes and both `CHANGELOG` files.

## Documentation in two languages

Every document exists in English (`NAME.md`) and in Portuguese (`NAME.pt-BR.md`). When you change one, change the other in the same change.

## Releasing

1. Update `version` in `main.go` and add a section to both `CHANGELOG` files.
2. Run `build.bat` or `./build.sh` — it vets, tests and writes all platform binaries to `dist/`.
3. Tag the commit and attach the files in `dist/` to the GitHub release.
