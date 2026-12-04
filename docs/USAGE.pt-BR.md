# jsonAnalytic — referência de uso

> 🇺🇸 [English version](USAGE.md)

```
ja [opções] <arquivo | pasta | glob | URL | -> ...
cat lista.txt | ja -p [opções]
```

Rode `ja --help` para um resumo colorido (em inglês). Este documento descreve cada opção em detalhe.

- [Entradas](#entradas)
- [Modos](#modos)
  - [chaves](#chaves-padrão) · [valores](#valores--k) · [árvore](#árvore--t) · [estatísticas](#estatísticas--s) · [esquema](#esquema--s-maiúsculo) · [plano](#plano--f)
  - [consulta](#consulta--q) · [busca e grep](#busca--f-maiúsculo-e-grep--g) · [tabela e csv](#tabela--t-maiúsculo-e-csv) · [pretty e minify](#pretty-e-minify)
  - [geração de código](#geração-de-código---gen) · [diff](#diff--d)
- [Contar, limitar e filtrar](#contar-limitar-e-filtrar)
- [Pastas e mesclagem](#pastas-e-mesclagem)
- [O arquivo de cache](#o-arquivo-de-cache--c)
- [Modelos](#modelos--rk-e--rv)
- [Cores e saída](#cores-e-saída)
- [Códigos de saída](#códigos-de-saída)
- [Regras de leitura](#regras-de-leitura)
- [Receitas](#receitas)

---

## Entradas

Tudo o que não é opção é uma entrada. `-i` / `--input` é aceito por compatibilidade com a v1, mas é opcional.

| Entrada | Exemplo | Observações |
|---------|---------|-------------|
| Arquivo | `ja data.json` | lido inteiro para a memória |
| Vários arquivos | `ja a.json b.json` | processados em ordem, cada um com seu cabeçalho |
| Glob | `ja "logs/*.json"` | expandido pelo próprio `ja`, então funciona também no `cmd.exe` e no PowerShell |
| Pasta | `ja ./dados` | todos os arquivos JSON dela, em ordem alfabética; `-R` inclui as subpastas (veja [Pastas e mesclagem](#pastas-e-mesclagem)) |
| URL | `ja https://api.example.com/items` | `http://` ou `https://`; enviada com um `User-Agent` de navegador |
| JSON direto no stdin | `curl -s URL \| ja -t` | detectado automaticamente; `-p` ou `-` tornam explícito |
| Lista no stdin | `cat lista.txt \| ja -p` | um arquivo, glob ou URL por linha; linhas em branco e `# comentários` são ignorados |

**A ordem importa para `-k` e `-i`**: os dois consomem *todas* as palavras seguintes até a próxima opção. Coloque as entradas primeiro (`ja data.json -k name url`) ou use `-i` (`ja -k name url -i data.json`).

Como o stdin é interpretado: se começa com `{`, `[` ou `"` — ou é um escalar JSON válido — é um documento JSON chamado `stdin`; caso contrário, cada linha é tratada como o nome de uma entrada.

Entradas com vários documentos funcionam em todos os modos: **JSON Lines** (`.jsonl`, `.ndjson`) e JSON concatenado são lidos como uma sequência de valores de raiz. A marca de ordem de bytes (BOM) do UTF-8 é ignorada. Entrada compactada com gzip (`dados.json.gz`) é descompactada automaticamente, e texto UTF-16 com BOM — o que o Windows PowerShell 5 grava com `>` — é convertido.

### Opções de HTTP

| Opção | Significado |
|-------|-------------|
| `-H, --header 'Nome: valor'` | adiciona um cabeçalho à requisição; repita para vários |
| `--timeout SEG` | tempo limite por requisição, padrão 30 |
| `-j, --jobs N` | quantas entradas carregar em paralelo, à frente da que está sendo processada; padrão 8 |

As entradas são carregadas em paralelo, algumas à frente da que está sendo processada, e liberadas assim que são lidas — então uma pasta com milhares de arquivos nunca fica inteira na memória. Os resultados continuam sendo impressos na ordem em que você informou. Uma resposta com status 400 ou maior é relatada como erro.

```bash
ja https://api.example.com/me -H "Authorization: Bearer TOKEN" -t
```

---

## Modos

Cada execução roda exatamente um modo. Sem opção de modo, o `ja` lista as chaves; só com `-k`, lista valores; só com `-q`, imprime o resultado da consulta.

Quando `-q` (ou `--where`) é combinado com `-k`, `-S`, `-s`, `-t`, `-T`, `--csv` ou `--gen`, esse modo olha apenas os valores selecionados: `ja data.json -q '.users[]' -S` é o esquema de um usuário.

### chaves (padrão)

```bash
ja data.json
```

Lista cada nome de membro distinto encontrado em qualquer lugar do documento, na ordem em que aparece pela primeira vez.

- No terminal você recebe uma tabela: chave, número de ocorrências, uma barra, os tipos vistos para aquela chave e um valor de exemplo.
- Em pipe, sai exatamente uma chave por linha — como na v1.
- `--sort name` ou `--sort count` mudam a ordem.
- `--count` imprime só o número de chaves únicas; `--tally` imprime `chave<TAB>ocorrências`; `-n N` mostra as N primeiras.
- `-rk MODELO` formata cada chave do seu jeito (veja [Modelos](#modelos--rk-e--rv)).

### valores (`-k`)

```bash
ja data.json -k name url
```

Imprime os valores **únicos** das chaves informadas, onde quer que apareçam no documento. A unicidade é por par `(chave, valor)` e por entrada.

- Strings saem sem aspas e com os escapes decodificados; números, booleanos e `null` como estão; objetos e arrays como JSON compacto.
- Os padrões de chave podem ser globs: `-k 'user*' '*_id'`. Use aspas para o shell não expandi-los.
- `-I` faz o casamento de chaves ignorar maiúsculas e minúsculas.
- Com várias chaves (ou um glob), a visão de terminal prefixa cada valor com a chave: `name │ Ana`.
- `-rv MODELO` formata cada valor do seu jeito.
- `--count` imprime quantos valores únicos existem; `--tally` imprime `valor<TAB>ocorrências` (ordene com `--sort count`); `-n N` limita a lista.
- `-k` procura a chave **em qualquer profundidade**. Para contar um campo em uma posição exata, use um caminho: `-q '.packages[].type' --tally`.

### árvore (`-t`)

```bash
ja data.json -t -D 3
```

Desenha o documento como árvore. Os contêineres mostram o tamanho (`users [4]`, `address {3}`); os itens de array são rotulados com o índice.

- `-D N` / `--depth N` recolhe tudo abaixo do nível N para `{…n}` / `[…n]`.
- Strings com mais de 120 bytes são encurtadas, com o tamanho total indicado: `"Lorem ipsum…" (4.2 KB)`.
- `-q CAMINHO -t` desenha só a parte selecionada.

### estatísticas (`-s`)

```bash
ja data.json -s
```

Um painel com:

- **Overview** – tamanho, número de documentos, número de valores, profundidade máxima, chaves únicas, tempo de leitura e vazão.
- **Types** – quantas strings, números, booleanos, nulos, objetos e arrays, com barras e percentuais.
- **Details** – total/média/maior string, mínimo/máximo/média/soma dos números, contagem de inteiros e decimais, tamanhos de arrays e objetos, contêineres vazios.
- **Top keys** – as chaves mais frequentes (10 por padrão; mude com `-n N`).
- **Values per depth** – um histograma de quão fundo os dados estão.

### esquema (`-S` maiúsculo)

```bash
ja data.json -S
```

Infere a estrutura. Cada linha é um caminho em que as posições de array são generalizadas para `[]`:

```
PATH                    TYPES            COUNT  SAMPLE
.users[]                object               4
.users[].email          string|null          4  "ana@example.com"
.users[].nickname?      string               1  "bru"
```

Um `?` no final marca um campo ausente em alguns dos objetos daquela posição (campo opcional). Em pipe, a saída é separada por tabulação: `caminho<TAB>tipos<TAB>contagem`. `--paths` é um sinônimo.

- `-D N` para na profundidade N — essencial em documentos com milhares de chaves dinâmicas, em que o esquema completo tem uma linha por chave.
- `--json` imprime um array de objetos `{"path", "types", "count", "optional"}`, pronto para outro programa.
- `-n N` limita o número de linhas; `--count` imprime quantos caminhos existem.

Uma posição que guarda valores de tipos diferentes lista todos eles (`string|null`); na forma JSON, `types` é um array.

### plano (`-f`)

```bash
ja data.json -f
```

Uma linha por valor folha, com o caminho exato:

```
.address.geo.lat = -3.7319
.users[0].name = "Ana"
.meta["generated at"] = "2026-12-03T21:00:00Z"
.meta.empty = {}
```

Os valores ficam em formato JSON. Objetos e arrays vazios contam como folhas. `-n N` limita as linhas e `--count` imprime quantas folhas existem. Os caminhos usam a mesma sintaxe do `-q`, então dá para copiar um direto para uma consulta. Este formato é ideal para `grep`, `sort`, `diff` e companhia.

### consulta (`-q`)

```bash
ja data.json -q ".users[].name"
```

Seleciona valores por caminho. A sintaxe é um subconjunto pequeno e previsível do jq:

| Sintaxe | Significado |
|---------|-------------|
| `.` | a raiz |
| `.name` | o membro `name` (o ponto inicial é opcional) |
| `.["chave estranha"]` ou `['chave estranha']` | membro cujo nome não é um identificador simples |
| `[3]` | item 3 do array (começa em zero) |
| `[]`, `[*]` ou `.*` | todos os filhos, **um nível abaixo**: os itens de um array ou os membros de um objeto |
| `..` | qualquer profundidade: `..id` encontra todo `id` do documento |

Exemplos: `.users[0]`, `.users[].address.city`, `..price`, `.*.name`, `.[0]` (primeiro item de um array na raiz).

Cada resultado é impresso como JSON (`--indent N` controla a indentação, padrão 2). No terminal, cada resultado vem precedido do seu caminho concreto. `-q` também combina com `--table` e `--csv` para escolher o que vai para a tabela.

| Opção | Efeito |
|-------|--------|
| `--count` | imprime só o número de resultados |
| `--tally` | imprime cada valor distinto com o número de vezes em que foi selecionado |
| `-r, --raw` | imprime strings sem aspas nem escapes (objetos e arrays continuam em JSON) |
| `--compact`, `--jsonl` | um valor JSON compacto por linha |
| `-n N` | no máximo N resultados |
| `-w, --where` | mantém só os resultados que satisfazem uma condição (veja [Contar, limitar e filtrar](#contar-limitar-e-filtrar)) |
| `--exit-code` | sai com status 1 quando nada casa |

`.a` seleciona **um** valor (o próprio array); `.a[]` seleciona os itens dele. Então `-q .a --count` imprime `1` e `-q '.a[]' --count` imprime o número de itens. Nunca conte linhas da saída — um valor pode ocupar várias.

Um `*` ou `[]` nunca atravessa mais de um nível; use `..` quando quiser qualquer profundidade.

### busca (`-F` maiúsculo) e grep (`-g`)

```bash
ja data.json -F "example.com"
```

```bash
ja data.json -g "^\d{4}-\d{2}-\d{2}"
```

Procuram **nas chaves e nos valores escalares**. `-F` é uma busca de texto simples, sem diferenciar maiúsculas; `-g` recebe uma [expressão regular do Go](https://pkg.go.dev/regexp/syntax) (acrescente `-I` para ignorar maiúsculas). Os resultados são linhas `caminho = valor` com o trecho encontrado em destaque.

- Quando uma chave casa e o valor dela é um contêiner, a linha mostra `{…}` ou `[…]`.
- O padrão é comparado com o texto JSON bruto das strings (as sequências de escape não são decodificadas), sem as aspas em volta.
- `--count` imprime o número de resultados, `-n N` limita, `--exit-code` sai com status 1 quando não há nenhum.
- Ignorar maiúsculas é `-I` (maiúsculo). `-i` é a opção de entrada, então `-g -i texto` procura o texto `-i`.

### tabela (`-T` maiúsculo) e csv

```bash
ja data.json -q .users -T
```

```bash
ja data.json -q .users --csv > users.csv
```

Transformam linhas de objetos em tabela. O que conta como linha:

- se o valor selecionado é um **array**, cada item é uma linha;
- em **JSON Lines**, cada documento é uma linha;
- se o `-q` casa vários valores, cada resultado é uma linha.

As colunas são a união dos membros de todas as linhas, na ordem em que aparecem pela primeira vez. Itens que não são objetos vão para uma coluna `value`.

| Opção | Efeito |
|-------|--------|
| `-k col1 col2` | mostra só essas colunas, nessa ordem |
| `-n N` | para depois de N linhas (o resumo ainda informa o total) |

Na tabela, valores aninhados são resumidos (`{2}`, `[3]`), números são alinhados à direita, células longas são encurtadas e, no terminal, as colunas encolhem ou são ocultadas para caber na largura da janela (o resumo diz quantas foram ocultadas). No CSV nada é encurtado e os valores aninhados saem como JSON compacto.

Com várias entradas, cada uma gera a sua própria tabela; acrescente `-m` para ter uma tabela única com todas.

### pretty e minify

```bash
ja data.json --pretty --indent 4
```

```bash
ja data.json --minify > data.min.json
```

Reformatam o documento, colorindo quando a saída é um terminal. Os dois modos falham com um erro preciso se o JSON for inválido, então servem também como validador. JSON Lines continua com um documento por linha no `--minify`.

### geração de código (`--gen`)

```bash
ja data.json --gen ts
```

```bash
ja data.json --gen go
```

Infere os tipos a partir dos dados e escreve interfaces TypeScript ou structs Go.

- Campos ausentes em alguns objetos viram opcionais (`campo?:` em TypeScript, `*T` com `omitempty` em Go).
- Valores que às vezes são `null` viram `T | null` / `*T`.
- Números são `number` em TypeScript; em Go são `int64`, a menos que algum decimal tenha aparecido — aí são `float64`.
- Objetos aninhados viram tipos próprios com nome; os tipos dos itens de array recebem o singular do nome do campo (`users` → `User`).
- Posições com tipos misturados viram união em TypeScript e `any` em Go.

### diff (`-d`)

```bash
ja antigo.json -d novo.json
```

Compara dois documentos folha a folha, ignorando formatação e ordem dos membros:

```
~ .rating = 4.7 → 4.8
- .tags[2] = "24h"
+ .new[0] = 1
```

`~` alterado, `-` só no primeiro documento, `+` só no segundo. O segundo documento também pode ser uma URL. Os valores são comparados como estão escritos, então `1` e `1.0` são relatados como diferentes.

Arrays de valores simples (listas de enum, tags) são alinhados antes da comparação, então um valor inserido no meio aparece como uma única linha `+`, em vez de deslocar todas as posições seguintes. Arrays que contêm objetos ou outros arrays são comparados posição por posição.

- `--brief` imprime só os totais: `20 changed · 5223 added · 6 removed · 69019 unchanged`.
- `--exit-code` faz o status de saída ser 1 quando os documentos diferem.

---

## Contar, limitar e filtrar

Estas opções funcionam do mesmo jeito em todos os modos em que fazem sentido.

### `--count` — quantos?

Imprime um único número e mais nada:

| Comando | O número é |
|---------|------------|
| `ja f.json --count` | chaves únicas |
| `ja f.json -k type --count` | valores únicos de `type` |
| `ja f.json -q '.items[]' --count` | valores selecionados pelo caminho |
| `ja f.json -F texto --count` | resultados da busca |
| `ja f.json -f --count` | folhas |
| `ja f.json -S --count` | caminhos do esquema |
| `ja f.json -q .items -T --count` | linhas da tabela |

Sem resultado, sai `0` e status 0.

### `--tally` — quantos de cada?

Imprime `valor<TAB>contagem`, uma linha por valor distinto. Substitui o `sort | uniq -c`, que não existe no Windows.

```bash
ja examples/sample.json -q ".users[].name" --tally --sort count
```

```
Ana     2
Bruno   1
Carla   1
```

- Com `-q`: os valores selecionados pelo caminho (uma posição exata).
- Com `-k`: os valores daquela chave em qualquer profundidade; com várias chaves, a chave vem primeiro (`chave<TAB>valor<TAB>contagem`).
- Sem modo: `chave<TAB>ocorrências`.
- `--sort count` põe os mais frequentes primeiro, `--sort name` ordena alfabeticamente, `-n N` mantém os N primeiros.
- `--tally --count` imprime o número de valores distintos.

### `-n N` — no máximo N

Limita os itens mostrados: chaves, valores, resultados de consulta, resultados de busca, linhas do modo plano, caminhos do esquema, linhas de tabela e as chaves mais frequentes do `--stats`. Quando algo fica de fora, um aviso vai para o stderr (`… 120 more keys (raise -n to see them)`); `--quiet` o silencia. Por padrão não há limite.

### `--where` — manter só o que casa

```bash
ja data.json -q ".users[]" -w "active==true" -w "age>=18" -T
```

Uma condição é `CAMINHO OP VALOR`:

- `CAMINHO` é relativo a cada valor selecionado e usa a mesma sintaxe do `-q` (`name`, `address.city`, `tags[]`).
- `OP` é um de `==` `!=` `<` `<=` `>` `>=` `~=` (expressão regular). Um `=` sozinho significa `==`.
- `VALOR` pode vir entre aspas. Números são comparados como números, o resto como texto; `true`, `false` e `null` são escritos assim mesmo.

Regras:

- Repita `--where` para exigir várias condições (E lógico).
- Se o `CAMINHO` alcança vários valores (`tags[]==x`), a condição vale quando **algum** deles a satisfaz.
- `!=` vale quando **nenhum** valor no caminho é igual ao literal — inclusive quando o campo não existe.
- Sem `-q`, `--where` filtra os itens do array da raiz.
- Ele restringe todo modo construído sobre uma seleção: `-k`, `--tally`, `--count`, `-T`, `--csv`, `-S`, `-s`, `--gen`.

Isto não é, de propósito, uma linguagem de programação: não há funções, nem `and`/`or` aninhados, nem variáveis. Quando precisar disso, encadeie `--jsonl` com o `jq`.

---

## Pastas e mesclagem

Uma pasta é uma entrada como qualquer outra:

```bash
ja ./dados -k url
```

Ela representa todos os arquivos cujo nome termina em `.json`, `.jsonl`, `.ndjson` ou `.geojson` (ou um desses mais `.gz`), em ordem alfabética. `-R` também desce nas subpastas. Arquivos chamados `*_cache.json` são ignorados, para que os caches gravados por `-c` nunca sejam contados duas vezes; ainda dá para indicar um deles explicitamente.

Por padrão cada entrada é relatada separadamente. **`-m` / `--merge` trata todas as entradas como um documento só**:

```bash
ja ./dados -k url -m
```

imprime cada `url` distinta encontrada em qualquer arquivo da pasta, uma vez só. A mesclagem vale para os modos que resumem:

| Modo | Com `-m` |
|------|----------|
| lista de chaves | uma lista de chaves únicas, com as contagens somadas |
| `-k` | uma lista sem repetição (ou um `--tally`) para todas as entradas |
| `-s` | um painel só, com o número de arquivos |
| `-S`, `--gen` | um esquema só: um campo ausente em alguns arquivos é marcado como opcional |
| `-T`, `--csv` | uma tabela com as linhas de todas as entradas |

Os outros modos (`-t`, `-f`, `-q`, `-F`, `-g`, `--pretty`, `-d`) continuam relatando entrada por entrada.

`-m` funciona com qualquer forma de informar várias entradas — pastas, globs, vários nomes, uma lista no stdin — e pode ser combinado com `-q`/`--where`, que são aplicados a cada entrada antes da mesclagem. Um arquivo que não pode ser lido fica totalmente de fora e é relatado no final:

```
12 inputs: 11 ok · 1 failed (tokenizer.json)
```

---

## O arquivo de cache (`-c`)

Herdado da v1. Com `-c`, os modos de chaves e de valores também gravam um arquivo com todo par chave/valor que viram, como um array JSON de objetos de um membro só:

```json
[
    {"store":"Mercado Central"},
    {"address":{"city":"Fortaleza","state":"CE"}}
]
```

- Vem **desligado por padrão** na v2. Ligue com `-c` ou `-c true`; `-c false` também é aceito.
- O nome segue as regras da v1: `_<nome do arquivo sem .json>_cache.json`, `_<host>_cache.json` para uma URL, `_stdin_cache.json` para o stdin, ou `_<chave1>_<chave2>_cache.json` quando `-k` é usado. Os nomes são limitados a 50 caracteres e os caracteres inseguros viram `_`.
- Um arquivo de cache existente nunca é sobrescrito; você recebe `[...] exist... Not created!`.
- O cache é um JSON comum, então dá para analisá-lo depois sem baixar de novo: `ja _stdin_cache.json -k url`. Ler um `*_cache.json` nunca gera outro cache.

As mensagens sobre o cache vão para o stderr.

---

## Modelos (`-rk` e `-rv`)

Formate cada chave ou valor do seu jeito:

```bash
ja data.json -rk "<{key}>\n"
```

```bash
ja data.json -k id -rv "{value};"
```

| No modelo | Vira |
|-----------|------|
| `{key}` (em `-rk`), `{value}` (em `-rv`), ou `\1` | a chave / o valor |
| `\n` | uma quebra de linha |
| `\t` | uma tabulação |
| `\\` | uma barra invertida |

Como na v1, **nenhuma quebra de linha é acrescentada automaticamente** — inclua `\n` se quiser uma. O segundo exemplo imprime `1;2;3;4;` em uma linha só. A saída com modelo é sempre texto simples, mesmo no terminal.

---

## Cores e saída

- Cores e layouts ricos são usados quando o stdout é um terminal, e desligados quando a saída vai para um pipe ou arquivo. A saída em pipe é estável e feita para scripts.
- `--color always` força as cores (útil com `less -R`); `--color never` ou `--no-color` desligam.
- A variável de ambiente `NO_COLOR` desliga as cores; `FORCE_COLOR` / `CLICOLOR_FORCE` ligam.
- O Git Bash (mintty) no Windows se apresenta como um pipe, então as cores não são detectadas ali — use `--color always`. Windows Terminal, PowerShell e `cmd.exe` funcionam direto.
- `--quiet` remove o cabeçalho por entrada e a linha de resumo.
- Quando várias entradas são processadas sem cores, uma linha `Input: <nome>` é escrita no **stderr** antes de cada uma, e o stdout fica limpo.
- Erros e mensagens do cache sempre vão para o stderr.
- Quando `-n` corta a saída, um aviso como `… 120 more keys (raise -n to see them)` vai para o stderr.
- Com várias entradas, uma linha final como `12 inputs: 11 ok · 1 failed (bad.json)` vai para o stderr sempre que alguma entrada falha.

---

## Códigos de saída

| Código | Significado |
|--------|-------------|
| 0 | tudo deu certo — não encontrar nada não é erro, a menos que `--exit-code` seja usado |
| 1 | pelo menos uma entrada não pôde ser lida, baixada ou interpretada (as outras foram processadas mesmo assim); ou, com `--exit-code`, uma consulta/busca não achou nada ou um diff achou diferenças |
| 2 | linha de comando inválida, ou nenhuma entrada |

Erros de sintaxe mostram a posição exata e a linha problemática:

```
✗ bad.json:2:6: expected ',' or ']'
  │   "x": 3}
  │      ^
```

Quando os primeiros bytes parecem um arquivo ZIP, Zstandard ou bzip2, ou HTML, uma linha extra `hint:` avisa.

---

## Regras de leitura

O scanner foi feito para velocidade e para explorar dados do mundo real, então é rigoroso com a *estrutura* e tolerante em alguns detalhes:

- A estrutura é validada por completo: colchetes, chaves, vírgulas, dois-pontos, chaves em string, literais.
- Os números não são conferidos dígito a dígito: `01` ou `1.2.3` são aceitos como números.
- Dentro das strings, as sequências de escape e os caracteres de controle não são validados.
- Chaves duplicadas são permitidas; cada ocorrência é relatada.
- O aninhamento é limitado a 10 000 níveis.

Tudo o que o `encoding/json` do Go aceita é aceito pelo `ja` (isso é garantido pelo teste de fuzzing).

---

## Receitas

Todas as URLs citadas em qualquer JSON de uma pasta:

```bash
ja ./dados -k url -m
```

Quantos pedidos por status, em um arquivo:

```bash
ja pedidos.json -q ".orders[].status" --tally --sort count
```

Só os pedidos grandes, em planilha:

```bash
ja pedidos.json -q ".orders[]" -w "total>1000" --csv > grandes.csv
```

Que chaves esta API devolve?

```bash
ja https://api.github.com/users/octocat
```

Todos os domínios de e-mail distintos de um arquivo:

```bash
ja users.json -k email | sed 's/.*@//' | sort -u
```

Transformar a resposta de uma API em planilha:

```bash
ja https://api.example.com/orders -q .data --csv > orders.csv
```

Descobrir onde um valor está e depois extrair os campos vizinhos:

```bash
ja data.json -F "ana@example.com"
```

```bash
ja data.json -q ".users[0]"
```

Erros de um log gravado em JSON Lines, como tabela:

```bash
ja app.jsonl -T -k time level msg -n 50
```

Analisar várias URLs de uma vez e guardar tudo para depois:

```bash
cat examples/list_jsons.txt | ja -p -c
```

```bash
ja _stdin_cache.json -k url
```

O deploy mudou a configuração?

```bash
ja https://staging.example.com/config -d https://prod.example.com/config
```

Começar um cliente tipado a partir de uma resposta de exemplo:

```bash
ja response.json --gen ts > types.ts
```

Mais exemplos, com APIs públicas reais e as saídas de cada comando, em [EXEMPLOS.md](EXEMPLOS.md).
