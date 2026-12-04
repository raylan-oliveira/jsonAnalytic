# jsonAnalytic

**Explore, pesquise e transforme JSON em velocidade nativa.** Um único executável pequeno, sem dependências, todo colorido — para Windows, Linux e macOS.

> 🇺🇸 [Read in English](readme.md)

```
    ╻ ┏━┓ ┏━┓ ┏┓╻ ┏━┓ ┏┓╻ ┏━┓ ╻   ╻ ╻ ╺┳╸ ╻ ┏━╸
    ┃ ┗━┓ ┃ ┃ ┃┗┫ ┣━┫ ┃┗┫ ┣━┫ ┃   ┗┳┛  ┃  ┃ ┃
  ┗━┛ ┗━┛ ┗━┛ ╹ ╹ ╹ ╹ ╹ ╹ ╹ ╹ ┗━╸  ╹   ╹  ╹ ┗━╸
```

O jsonAnalytic responde às perguntas que surgem quando você recebe um JSON ou uma API desconhecida:
*quais chaves existem aqui? que valores `status` assume? como é a estrutura? onde está aquele e-mail? o que mudou desde ontem?*

A versão 2 é uma reescrita completa em Go do script original em Python. Ela mantém todas as funções da v1, acrescenta mais de uma dúzia e é ordens de grandeza mais rápida.

## Destaques

- **Rápido** – um scanner escrito à mão, sem alocações, lê JSON a **~1 GB/s**; um arquivo de 163 MB é analisado em cerca de um terço de segundo.
- **Colorido** – true color, gradientes, barras, guias em arco-íris na árvore e tabelas com bordas. As cores se desligam sozinhas quando a saída vai para um pipe, então continua ótimo para scripts.
- **Qualquer entrada** – arquivos, pastas inteiras, globs, URLs (baixadas em paralelo), JSON direto no stdin, listas de arquivos/URLs no stdin, JSON Lines, gzip.
- **Contar e filtrar sem linguagem de consulta** – `--count`, `--tally`, `-n` e um `--where` declarativo.
- **14 modos** – chaves, valores, árvore, estatísticas, esquema, plano, consulta, busca por texto, busca por regex, tabela, CSV, formatar/minificar, geração de código (TypeScript / Go) e diff.
- **Portátil** – um executável estático, sem runtime, sem `pip install`.
- **Testado** – 94 % de cobertura, fuzzing e verificação cruzada com a biblioteca padrão do Go. Veja [docs/TESTING.pt-BR.md](docs/TESTING.pt-BR.md).

## Instalação

É preciso ter o [Go 1.21+](https://go.dev/dl/) para compilar.

```bash
git clone https://github.com/raylan-oliveira/jsonAnalytic.git
```

```bash
cd jsonAnalytic
```

```bash
go build -trimpath -ldflags "-s -w" -o ja.exe .
```

No Linux/macOS use `-o ja`. Para gerar os binários de todas as plataformas em `dist/`, rode `build.bat` (Windows) ou `./build.sh` (Linux/macOS). Coloque o executável em alguma pasta do `PATH` e pronto.

## Tour rápido

Os exemplos usam [`examples/sample.json`](examples/sample.json).

### Chaves — o que tem neste arquivo? (modo padrão)

```bash
ja examples/sample.json --sort count
```

```
▌ examples/sample.json  1.2 KB
  KEY               COUNT                TYPES        SAMPLE
  name                  7  ████████████  string       "Ana"
  id                    4  ██████▉       number       1
  email                 4  ██████▉       string|null  "ana@example.com"
  ...
✓ 31 unique keys · 62 occurrences · <1ms
```

### Valores — o que uma chave contém?

```bash
ja examples/sample.json -k name url
```

Mostra cada valor *único* de `name` e `url`. Globs também funcionam: `-k 'user*'`.

### Árvore

```bash
ja examples/sample.json -t -D 2
```

```
◆ {9}
├─ store: "Mercado Central"
├─ address {3}
│  ├─ city: "Fortaleza"
│  └─ geo {…2}
├─ users [4]
│  ├─ 0 {…6}
...
```

### Consulta + tabela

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

### Busca

```bash
ja examples/sample.json -F ana
```

### Uma pasta inteira de uma vez

```bash
ja ./dados -k url -m
```

Cada `url` distinta encontrada em qualquer arquivo JSON da pasta. `-m` (mesclar) faz chaves, valores, estatísticas, esquemas e tabelas descreverem todas as entradas juntas; `-R` inclui as subpastas.

### Contar, agrupar, filtrar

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

### E mais

```bash
ja examples/sample.json -s
```

```bash
ja examples/sample.json --gen ts
```

```bash
ja antigo.json -d novo.json
```

```bash
cat examples/list_jsons.txt | ja -p -s
```

## Todos os modos

| Opção | Modo | O que faz |
|-------|------|-----------|
| *(nenhuma)* | **chaves** | toda chave única, com contagem, tipos e um valor de exemplo |
| `-k K...` | **valores** | valores únicos das chaves informadas (nomes exatos ou globs) |
| `-t` | **árvore** | árvore indentada com guias coloridas; `-D N` limita a profundidade |
| `-s` | **estatísticas** | painel: tamanho, profundidade, distribuição de tipos, chaves mais frequentes, dados de números e strings |
| `-S` | **esquema** | todo caminho estrutural com tipos, contagens e marcação de campos opcionais |
| `-f` | **plano** | uma linha `caminho = valor` por folha — perfeito para `grep` e `diff` |
| `-q CAMINHO` | **consulta** | seleciona valores com um caminho no estilo jq: `.users[].name`, `..id`, `.a[0]` |
| `-F TEXTO` | **busca** | busca de texto, sem diferenciar maiúsculas, em chaves e valores |
| `-g REGEX` | **grep** | busca por expressão regular em chaves e valores |
| `-T` | **tabela** | array de objetos / JSON Lines como tabela |
| `--csv` | **csv** | as mesmas linhas em CSV |
| `--pretty` / `--minify` | **formatar** | reindenta ou compacta o documento (e também o valida) |
| `--gen ts\|go` | **código** | interfaces TypeScript ou structs Go inferidas dos dados |
| `-d OUTRO` | **diff** | comparação estrutural, folha a folha, com outro arquivo ou URL |

Opções que valem em vários modos: `-m` mescla as entradas, `-R` desce nas subpastas, `--count`, `--tally`, `-n N`, `-w/--where`, `-r/--raw`, `--jsonl`.

Outras opções úteis: `-c` grava o arquivo de cache, `-rk` / `-rv` formatam cada chave/valor com um modelo, `--sort name|count`, `-I` ignora maiúsculas, `-n N` limita linhas, `--color always|never`, `--quiet`.

A referência completa, com todas as opções e muitos exemplos, está em **[docs/USAGE.pt-BR.md](docs/USAGE.pt-BR.md)**. `ja --help` mostra o resumo no terminal (em inglês).

## Desempenho

Medido em um notebook Core i5 de 12ª geração (Windows 11), com um arquivo de 163 MB contendo 7,3 milhões de valores:

| Tarefa | Tempo |
|--------|-------|
| `ja big.json` (listar chaves) | 0,34 s |
| `ja big.json -k city` | 0,32 s |
| `ja big.json -s` | 0,42 s |
| `ja big.json -q '.users[].address.geo.lat'` | 0,56 s |
| `ja big.json -F foxtrot1234` | 0,47 s |
| `json.load` do Python sozinho, para comparação | 1,27 s |
| jsonAnalytic v1 (Python), listar chaves | não terminou em 10 minutos |

Em um arquivo de 2 MB a v1 leva 1,5 s e a v2 leva 0,06 s (quase tudo é o tempo de iniciar o processo).
O benchmark do scanner marca **1,1 GB/s com 0 alocações**, cerca de 15× mais rápido que o `encoding/json`. O porquê está em [docs/ARCHITECTURE.pt-BR.md](docs/ARCHITECTURE.pt-BR.md).

## Vindo da v1 (Python)?

Todas as linhas de comando da v1 continuam funcionando — `-i`, `-p`, `-k`, `-c`, `-rk`, `-rv` e seus nomes longos são aceitos. Há algumas mudanças intencionais de comportamento; a principal é que **o arquivo de cache agora só é criado com `-c`** (antes era criado em toda execução). Detalhes em **[docs/MIGRATION.pt-BR.md](docs/MIGRATION.pt-BR.md)**. O script original está preservado em [`legacy/`](legacy/).

## Testes

```bash
go test .
```

A suíte cobre o scanner (eventos, 19 entradas inválidas com posição exata do erro, 400 documentos aleatórios comparados com a biblioteca padrão, fuzzing) e a linha de comando de ponta a ponta (todos os modos, cache, stdin, HTTP com servidor local, erros, cores). Veja [docs/TESTING.pt-BR.md](docs/TESTING.pt-BR.md).

## Documentação

| Documento | Conteúdo |
|-----------|----------|
| [docs/EXEMPLOS.md](docs/EXEMPLOS.md) | passeio guiado analisando APIs públicas reais (IBGE, terremotos, Nobel, GitHub...) |
| [docs/USAGE.pt-BR.md](docs/USAGE.pt-BR.md) | referência completa da linha de comando e receitas |
| [docs/ARCHITECTURE.pt-BR.md](docs/ARCHITECTURE.pt-BR.md) | organização do código e por que é rápido |
| [docs/TESTING.pt-BR.md](docs/TESTING.pt-BR.md) | suíte de testes, fuzzing, benchmarks, cobertura |
| [docs/MIGRATION.pt-BR.md](docs/MIGRATION.pt-BR.md) | diferenças em relação à versão Python |
| [CONTRIBUTING.pt-BR.md](CONTRIBUTING.pt-BR.md) | como compilar, testar e adicionar um modo |
| [CHANGELOG.pt-BR.md](CHANGELOG.pt-BR.md) | histórico de versões |
