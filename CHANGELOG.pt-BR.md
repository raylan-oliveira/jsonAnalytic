# Histórico de versões

> 🇺🇸 [English version](CHANGELOG.md)

## 2.1.0 — 03/12/2026

Motivada por um relato de uso real: a análise de um conjunto de doze arquivos somando 70 MB.

### Adicionado

- **Pastas como entrada**: `ja ./dados` lê todos os arquivos JSON de uma pasta; `-R` inclui as subpastas. Arquivos de cache (`*_cache.json`) são ignorados.
- **`-m` / `--merge`**: trata todas as entradas como uma só. Chaves, valores de `-k`, estatísticas, esquema, geração de código e tabelas passam a descrever o conjunto inteiro (`ja ./dados -k url -m`).
- **`--count`**: imprime só um número — chaves únicas, valores únicos, resultados de consulta, resultados de busca, folhas, caminhos do esquema ou linhas de tabela.
- **`--tally`**: imprime `valor<TAB>contagem` para resultados de consulta, valores de `-k` ou a lista de chaves.
- **`-w` / `--where 'CAMINHO OP VALOR'`**: filtro declarativo sobre os itens selecionados (`== != < <= > >= ~=`), repetível.
- `-q` agora restringe outros modos: `-q CAMINHO` com `-k`, `-S`, `-s`, `-t` ou `--gen` olha só a seleção.
- `-r` / `--raw` e `--compact` / `--jsonl` para a saída de consultas.
- `-S -D N` (limite de profundidade) e `-S --json`.
- `--diff --brief` e `--exit-code` (também para `-q`, `-F`, `-g`).
- Entrada em gzip é descompactada e entrada em UTF-16 é convertida automaticamente.
- Uma linha `hint:` quando o arquivo parece ZIP, Zstandard, bzip2 ou HTML.
- Uma linha final `N inputs: X ok · Y failed (…)` quando alguma entrada falha.
- Seção `PATH SYNTAX` no `--help`.

### Alterado

- `-n` agora limita toda lista (chaves, valores, resultados, linhas do modo plano, caminhos do esquema), não só linhas de tabela, e avisa no stderr quanto ficou de fora.
- `[]` e `[*]` percorrem membros de objeto além de itens de array, como no jq. Antes só casavam itens de array e não devolviam nada em objetos.
- **O diff alinha arrays de valores simples** em vez de comparar por posição, então um valor inserido é uma linha `+`. Em duas versões de uma descrição real de API, isso reduziu 292 mudanças relatadas às 20 reais.
- As entradas são carregadas poucas por vez, à frente da que está sendo processada, e liberadas depois de lidas. Antes todas eram carregadas de uma vez.
- `-j` / `--jobs` agora limita todo tipo de entrada, não só URLs.

### Corrigido

- Com várias entradas e `-T`, não havia como obter uma tabela única (agora `-m`).
- `-q` combinado com `-k` ignorava o `-k` sem avisar.

## 2.0.0 — 03/12/2026

Reescrita completa em Go. A implementação em Python foi movida para `legacy/`.

### Adicionado

- Scanner de JSON em passada única e sem alocações (~1 GB/s).
- Modos novos: `--tree`, `--stats`, `--schema`, `--flat`, `--query`, `--find`, `--grep`, `--table`, `--csv`, `--pretty`, `--minify`, `--gen ts|go`, `--diff`.
- Saída em true color no terminal: cabeçalhos em gradiente, barras, guias em arco-íris na árvore, tabelas com bordas, destaque nos resultados de busca; simples automaticamente quando vai para um pipe. `--color`, `NO_COLOR`, `FORCE_COLOR`.
- Entradas: vários arquivos por comando, globs, download de URLs em paralelo (`--jobs`), cabeçalhos personalizados (`-H`), `--timeout`, JSON direto no stdin, JSON Lines e JSON concatenado.
- Globs em chaves (`-k 'user*'`) e casamento sem diferenciar maiúsculas (`-I`).
- `--sort name|count` para a lista de chaves; `--depth`, `--limit`, `--indent`, `--quiet`.
- Erros de sintaxe com linha, coluna e trecho do arquivo; códigos de saída com significado.
- Suíte de testes (93,8 % de cobertura), alvo de fuzzing e benchmarks.
- Scripts de build para Windows, Linux e macOS (amd64 e arm64).
- Documentação em inglês e português: referência de uso, arquitetura, testes, guia de migração, passeio por APIs públicas.

### Alterado

- O arquivo de cache agora é opcional (`-c`); veja `docs/MIGRATION.pt-BR.md` para esta e as outras diferenças intencionais em relação à v1.
- As chaves são listadas na ordem do documento, não mais em largura.
- Valores aninhados impressos por `-k` saem como JSON, não como `repr` do Python.
- Mensagens de estado e de erro vão para o stderr.

### Corrigido

- A v1 pulava chaves que ficam dentro de arrays aninhados (por exemplo, `{"x":[[[{"deep":1}]]]}` nunca listava `deep`).
- A v1 ficava inutilizável de tão lenta em arquivos grandes (verificações de duplicados quadráticas).

### Removido

- O runtime do Python e a dependência `requests`.

## 1.x

O script original em Python: listar chaves, listar valores de chaves (`-k`), listas pelo stdin (`-p`), entrada por URL, arquivos de cache e modelos `-rk` / `-rv`.
