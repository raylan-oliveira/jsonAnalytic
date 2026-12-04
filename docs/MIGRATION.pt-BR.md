# Migrando da v1 (Python) para a v2 (Go)

> 🇺🇸 [English version](MIGRATION.md)

A v2 é uma reescrita, mas foi feita para substituir a v1 sem ajustes: **toda linha de comando da v1 continua válida**. O script original está guardado em [`legacy/`](../legacy/) para consulta.

## Equivalência de comandos

| v1 | v2 |
|----|----|
| `python jsonAnalytic.py -i file.json` | `ja -i file.json` ou só `ja file.json` |
| `python jsonAnalytic.py -i "https://host/api"` | `ja "https://host/api"` |
| `python jsonAnalytic.py -i file.json -k name url` | `ja file.json -k name url` |
| `cat list_jsons.txt \| python jsonAnalytic.py -p` | `cat list_jsons.txt \| ja -p` |
| `cat list_jsons.txt \| python jsonAnalytic.py -p -k url name` | `cat list_jsons.txt \| ja -p -k url name` |
| `python jsonAnalytic.py -i _stdin_cache.json` | `ja _stdin_cache.json` |
| `-rk '{key}\n'`, `-rv '\1;'` | sem mudança |

Todos os nomes antigos de opção são aceitos: `-i/--input_`, `-p/-P/-pipe/--pipe/--PIPE`, `-k/--keys_search`, `-c/--create_cache`, `-rk/--regex_key`, `-rv/--regex_value`.

## O que mudou de propósito

| Assunto | v1 | v2 | Motivo |
|---------|----|----|--------|
| **Arquivo de cache** | gravado em toda execução, a menos que `-c false` | gravado só com `-c` (ou `-c true`) | a v1 deixava arquivos `*_cache.json` na pasta atual depois de cada comando, sem avisar; em entradas grandes eles podiam ficar várias vezes maiores que a entrada |
| `-c` no modo pipe | `-c` *desligava* o cache | `-c` liga, em qualquer modo | a v1 era inconsistente entre `-i` e `-p` |
| Nome do cache com `-p -k` | sempre `_stdin_cache.json` | `_<chaves>_cache.json`, como em `-i -k` | consistência |
| Ordem das chaves | em largura | ordem do documento (em profundidade) | consequência da leitura em passada única; use `--sort name` para uma ordem alfabética estável |
| Valores aninhados com `-k` | `repr` do Python (`{'a': 1}`, `True`, `None`) | JSON (`{"a":1}`, `true`, `null`) | a saída é JSON válido e pode ser encadeada com outras ferramentas |
| Linha `Input: … - All Keys:` | impressa no stdout no modo pipe | `Input: <nome>` no **stderr**, só quando há várias entradas | mantém o stdout limpo para pipelines |
| Mensagens (`create!`, erros) | stdout | stderr | mesmo motivo |
| Saída no terminal | simples | tabelas e resumos coloridos | a saída em pipe continua simples, um item por linha |
| JSON inválido | traceback do Python ou `key not found` | `arquivo:linha:coluna: mensagem` com a linha problemática; código de saída 1 | |
| Arrays aninhados | as chaves dentro deles podiam ser perdidas (`{"x":[[[{"deep":1}]]]}` nunca listava `deep`) | toda chave, em qualquer profundidade, é encontrada | a v1 só abria dois níveis de listas aninhadas |
| Dependências | Python + `requests` (+ PyInstaller para distribuir) | nenhuma; um executável | |

## O que continuou igual

- Chaves únicas por padrão; pares `(chave, valor)` únicos com `-k`.
- Um item por linha quando a saída vai para um pipe.
- Os modelos não acrescentam quebra de linha por conta própria.
- Um arquivo de cache nunca é sobrescrito, e ler um `*_cache.json` nunca cria outro.
- O formato do cache: um array JSON de objetos `{"chave": valor}`, legível pelas duas versões.
- As URLs são requisitadas com um `User-Agent` de navegador.

## Novidades da v2

Árvore, estatísticas, esquema, caminhos planos, consultas, busca por texto e regex, tabelas, CSV, pretty/minify, geração de TypeScript/Go, diff, globs, várias entradas por comando, downloads em paralelo, cabeçalhos personalizados, JSON Lines, JSON direto no stdin. Veja [USAGE.pt-BR.md](USAGE.pt-BR.md).

## Desempenho

A antiga nota "Multiprocessing coming soon" ficou obsoleta: a v2 baixa em paralelo e lê cerca de 1 GB/s em um único núcleo. Em um arquivo de 163 MB a v2 lista as chaves em 0,34 s, enquanto a v1 não tinha terminado depois de 10 minutos (suas verificações de duplicados são quadráticas).
