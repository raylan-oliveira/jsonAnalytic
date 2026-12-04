# Histórico de versões

> 🇺🇸 [English version](CHANGELOG.md)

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
