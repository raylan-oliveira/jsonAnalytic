# Como contribuir

> 🇺🇸 [English version](CONTRIBUTING.md)

Obrigado por querer melhorar o jsonAnalytic.

## Preparação

Você só precisa do [Go 1.21 ou mais novo](https://go.dev/dl/). Não há dependências para instalar.

```bash
go build -o ja.exe .
```

```bash
go test .
```

## Antes de enviar uma alteração

```bash
gofmt -l .
```

```bash
go vet .
```

```bash
go test -race .
```

`gofmt -l .` não pode imprimir nada. Se você mexeu no scanner ou em um handler, rode também o fuzzer por um minuto e os benchmarks antes e depois:

```bash
go test -run "^$" -fuzz FuzzParse -fuzztime 60s .
```

```bash
go test -run "^$" -bench . .
```

## Regras básicas

- **Sem dependências de terceiros.** O binário estático único é uma característica do projeto.
- **Sem DOM.** Os modos são `Handler`s sobre o fluxo de eventos do scanner; não decodifique o documento em mapas. Leia [docs/ARCHITECTURE.pt-BR.md](docs/ARCHITECTURE.pt-BR.md) antes.
- **A saída em pipe é uma interface.** O que um modo imprime com as cores desligadas é consumido por scripts; não mude isso sem um motivo muito bom, e nunca escreva enfeites (cabeçalhos, resumos) no stdout nesse caso.
- **Diagnósticos vão para o stderr.**
- **Todo comportamento tem um teste** em `cli_test.go`, executado através de `run()`.
- Mantenha as linhas de comando da v1 funcionando (veja [docs/MIGRATION.pt-BR.md](docs/MIGRATION.pt-BR.md)).

## Como adicionar um modo

O passo a passo está no fim de [docs/ARCHITECTURE.pt-BR.md](docs/ARCHITECTURE.pt-BR.md#como-adicionar-um-modo). Lembre-se de atualizar `helpText`, os dois `USAGE`, a tabela dos dois readmes e os dois `CHANGELOG`.

## Documentação em dois idiomas

Cada documento existe em inglês (`NOME.md`) e em português (`NOME.pt-BR.md`). Ao alterar um, altere o outro na mesma mudança.

## Como publicar uma versão

1. Atualize `version` em `main.go` e adicione uma seção aos dois `CHANGELOG`.
2. Rode `build.bat` ou `./build.sh` — ele roda o `vet`, os testes e grava os binários de todas as plataformas em `dist/`.
3. Crie a tag no commit e anexe os arquivos de `dist/` à release do GitHub.
