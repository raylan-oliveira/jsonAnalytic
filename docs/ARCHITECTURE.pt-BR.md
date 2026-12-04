# Arquitetura

> 🇺🇸 [English version](ARCHITECTURE.md)

O jsonAnalytic é um único pacote Go (`package main`) sem dependências de terceiros. Este documento explica como ele está organizado e de onde vem a velocidade.

## A ideia central: sem DOM

A maioria das ferramentas de JSON decodifica o documento em uma árvore de mapas e listas e depois percorre essa árvore. Montar a árvore é a parte cara: milhões de pequenas alocações, cópias de strings e inserções em tabelas hash.

O jsonAnalytic nunca monta essa árvore. Um scanner escrito à mão percorre os bytes brutos **uma única vez** e relata o que encontra a um `Handler`:

```go
type Handler interface {
    Begin(k Kind, key []byte, off int)          // abriu '{' ou '['
    End(k Kind, key []byte, off, end, n int)    // fechou o contêiner: os bytes brutos são d[off:end], n filhos
    Value(k Kind, key []byte, off, end int)     // escalar: os bytes brutos são d[off:end]
}
```

- `key` é uma fatia **do próprio buffer de entrada** (o nome do membro, sem aspas), ou `nil` para itens de array e valores de raiz.
- Os valores nunca são copiados nem decodificados; os handlers recebem posições e só olham os bytes se precisarem.

Cada modo é apenas um `Handler` diferente. Listar chaves precisa de um mapa de nomes; desenhar uma árvore precisa de uma pilha pequena; calcular estatísticas precisa de alguns contadores. Nenhum deles precisa do documento inteiro decodificado.

```
            ┌──────────┐   eventos   ┌──────────────────────────┐
 bytes ───▶ │ scanner  │ ──────────▶ │ Handler (um por modo)    │ ───▶ stdout com buffer
            │ scan.go  │             │ keys, tree, stats, ...   │
            └──────────┘             └──────────────────────────┘
```

## Arquivos

| Arquivo | Responsabilidade |
|---------|------------------|
| `main.go` | leitura da linha de comando, texto de ajuda, exibição de erros, laço por entrada (`run`) |
| `input.go` | entradas: arquivos, globs, URLs (download em paralelo), detecção do stdin |
| `scan.go` | o scanner, a interface `Handler`, decodificação de escapes, compactação, rastreamento de caminho (`pathT`) |
| `keys.go` | modos **chaves** e **valores**, casamento de chaves por glob, arquivo de cache |
| `view.go` | **pretty / minify**, **árvore**, **plano** |
| `search.go` | **consulta** (parser + casamento) e **busca / grep** |
| `schema.go` | inferência de esquema, listagem do **esquema**, geração de **TypeScript / Go** |
| `stats.go` | painel de **estatísticas** |
| `table.go` | **tabela** e **csv** |
| `diff.go` | **diff** |
| `style.go` | paleta, gradientes, barras, largura e corte de texto, formatação de números, logo |
| `term_*.go` | detecção de terminal por sistema operacional, configuração de ANSI/UTF-8 no Windows, largura do terminal |
| `scan_test.go`, `cli_test.go` | testes, alvo de fuzzing e benchmarks |

## O scanner (`scan.go`)

- **Descida recursiva** sobre um `[]byte`, com limite de profundidade de 10 000.
- **Strings**: um laço enxuto de bytes trata os primeiros 24 bytes (a maioria das chaves e valores termina aí); strings mais longas passam para `bytes.IndexByte`, que é acelerado por SIMD, e depois contam as barras invertidas anteriores para distinguir uma aspa de fechamento real de uma aspa escapada.
- **Sem alocação**: o scanner em si não aloca nada — o benchmark registra `0 B/op, 0 allocs/op`.
- **Várias raízes**: `Parse` continua lendo valores de raiz até a entrada acabar, o que dá suporte a JSON Lines e JSON concatenado de graça.
- **Erros** carregam a posição em bytes; `reportError`, em `main.go`, converte para `linha:coluna` e imprime a linha problemática com um marcador.

O scanner valida a estrutura com rigor, mas não valida a gramática dos números nem os escapes das strings. Essa troca é intencional e está documentada em [USAGE.pt-BR.md](USAGE.pt-BR.md#regras-de-leitura).

## Evitando alocação nos handlers

Alguns recursos do Go são usados em todo o código:

- **Consultas em mapa com `m[string(b)]`** – o compilador não aloca para a conversão quando ela é usada diretamente como chave de consulta. A string só é materializada na primeira vez que a chave aparece.
- **Memorização por chave** – os documentos repetem as mesmas poucas dezenas de chaves milhões de vezes, então decisões por chave (casa com `-k 'user*'`? casa com a regex?) são calculadas uma vez por chave distinta.
- **Buffers reaproveitados** – para chaves de deduplicação, valores compactados e caminhos.
- **Strings de cor vazias** – com as cores desligadas, cada entrada da paleta é `""`, então o mesmo caminho de código escreve saída simples ou colorida sem desvios.
- **Um `bufio.Writer` grande** (256 KB) na frente do stdout.

## Rastreamento de caminho (`pathT`)

Os modos que precisam saber *onde* um valor está (plano, consulta, busca, diff) embutem um `pathT`. Ele mantém, de forma incremental:

- `buf` – o caminho em texto, por exemplo `.users[3].address.city`. Passar para um irmão corta o buffer no tamanho do pai e acrescenta o novo seletor, então o custo é proporcional ao seletor, não à profundidade.
- `segs` – o mesmo caminho em segmentos estruturados, usados pelo casamento de consultas.

Protocolo para um handler: chamar `sel(key)` primeiro em `Begin`/`Value`, `push` depois de abrir um contêiner, `pop` em `End`, `adv` depois de um escalar.

## Consultas

`parseQuery` compila um caminho como `.users[].name` em uma lista de segmentos (`chave`, `índice`, `qualquer índice`, `qualquer filho`, `recursivo`). `qmatch` compara essa lista com o `segs` atual a cada valor. Os contêineres que casam são lembrados em uma pequena pilha e emitidos em `End`, quando o intervalo de bytes brutos é conhecido; os bytes selecionados são então relidos pelo formatador.

## Árvore: duas passadas

Para desenhar `├─` ou `└─`, e para imprimir `users [4]` antes dos filhos, a árvore precisa saber quantos filhos cada contêiner tem *antes* de imprimi-los. Em vez de montar um DOM, ela lê duas vezes: a primeira passada (`countH`) grava um inteiro por contêiner; a segunda imprime. Duas leituras a ~1 GB/s ainda custam muito menos que uma decodificação.

## Inferência de esquema e geração de código

`schemaH` dobra o documento em uma pequena árvore de `snode`s: um nó por *posição estrutural* (os itens de um array são fundidos em um único nó `elem`). Cada nó registra o conjunto de tipos vistos, quantas vezes apareceu, quantas vezes foi objeto, um valor de exemplo e se algum número tinha parte decimal. Um campo é opcional quando apareceu menos vezes do que o pai foi objeto. A listagem `--schema`, o gerador de TypeScript e o gerador de Go leem essa mesma estrutura.

## Entradas e concorrência

`gather` cria um `source` por entrada e começa a carregar todos imediatamente, em goroutines; os downloads de URL são limitados por um semáforo (`--jobs`). O laço principal então espera cada fonte **em ordem**, de modo que a saída é determinística mesmo com downloads simultâneos. Os arquivos são lidos inteiros com `os.ReadFile`; a ferramenta foi feita para documentos que cabem na memória.

## Terminal

- **Windows** (`term_windows.go`): chama `SetConsoleOutputCP(65001)` para UTF-8 e ativa `ENABLE_VIRTUAL_TERMINAL_PROCESSING` para que as cores ANSI funcionem nos consoles clássicos; `GetConsoleMode` serve também como teste de "isto é um terminal?".
- **Unix** (`term_unix.go`): verificação de dispositivo de caracteres mais `TIOCGWINSZ` para a largura.
- `run(args, stdin, stdout, stderr, tty)` recebe tudo isso como parâmetros, e é isso que permite aos testes dirigir o programa completo dentro do próprio processo.

## Como adicionar um modo

1. Escreva um `Handler` (embuta `pathT` se precisar de caminhos).
2. Escreva `func modeX(cfg *config, src *source, w *bufio.Writer, cb *cacheBuf) (summary string, err error)`.
3. Registre-o no mapa `modes` e adicione a opção em `parseArgs` e `helpText` (`main.go`).
4. Adicione um teste de ponta a ponta em `cli_test.go`, uma linha no alvo de fuzzing e, se for um caminho quente, um benchmark.
5. Documente em `docs/USAGE.md` e `docs/USAGE.pt-BR.md`.
