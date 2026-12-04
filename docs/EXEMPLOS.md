# jsonAnalytic na prática: explorando JSONs públicos da internet

Um passeio por APIs públicas e gratuitas (nenhuma exige chave), usando o `ja` para descobrir o que cada uma devolve. É também a melhor forma de aprender os modos da ferramenta.

**Sobre as saídas mostradas aqui:** todas foram geradas de verdade com o `ja.exe` em 03/12/2026. As APIs são vivas — terremotos, clima e notícias mudam a cada minuto — então os seus números serão diferentes. A estrutura continua a mesma.

**Antes de começar**

- Os comandos assumem que `ja` está no `PATH`. Se não estiver, use `.\ja.exe` (Windows) ou `./ja` (Linux/macOS) dentro da pasta do projeto.
- Coloque as URLs e as consultas **entre aspas**: caracteres como `&`, `?` e `[]` têm significado especial no shell.
- No terminal tudo aparece colorido. Os blocos abaixo mostram só o texto.

Índice:

1. [IBGE — estados do Brasil](#1-ibge--estados-do-brasil)
2. [BrasilAPI — feriados nacionais](#2-brasilapi--feriados-nacionais)
3. [USGS — terremotos da semana](#3-usgs--terremotos-da-semana)
4. [PokéAPI — um JSON grande e profundo](#4-pokéapi--um-json-grande-e-profundo)
5. [GitHub — dados de um repositório](#5-github--dados-de-um-repositório)
6. [Prêmio Nobel — 125 anos de premiados](#6-prêmio-nobel--125-anos-de-premiados)
7. [Open-Meteo — comparando o clima de duas cidades](#7-open-meteo--comparando-o-clima-de-duas-cidades)
8. [Hacker News — várias URLs em paralelo](#8-hacker-news--várias-urls-em-paralelo)
9. [Resumo: qual modo usar para quê](#resumo-qual-modo-usar-para-quê)

---

## 1. IBGE — estados do Brasil

`https://servicodados.ibge.gov.br/api/v1/localidades/estados`

Comece sempre pelo esquema: ele mostra a forma dos dados sem mostrar os dados.

```bash
ja "https://servicodados.ibge.gov.br/api/v1/localidades/estados" -S
```

```
.                   array     1
.[]                 object   27
.[].id              number   27
.[].sigla           string   27
.[].nome            string   27
.[].regiao          object   27
.[].regiao.id       number   27
.[].regiao.sigla    string   27
.[].regiao.nome     string   27
```

Em nove linhas você já sabe: é uma lista de 27 objetos (26 estados + DF), cada um com uma região aninhada. Como é uma lista de objetos, vira tabela:

```bash
ja "https://servicodados.ibge.gov.br/api/v1/localidades/estados" -T -n 6
```

```
╭────┬───────┬──────────┬────────╮
│ id │ sigla │ nome     │ regiao │
├────┼───────┼──────────┼────────┤
│ 11 │ RO    │ Rondônia │ {3}    │
│ 12 │ AC    │ Acre     │ {3}    │
│ 13 │ AM    │ Amazonas │ {3}    │
│ 14 │ RR    │ Roraima  │ {3}    │
│ 15 │ PA    │ Pará     │ {3}    │
│ 16 │ AP    │ Amapá    │ {3}    │
╰────┴───────┴──────────┴────────╯
```

`{3}` indica um objeto com 3 campos. Para ver só as regiões, sem repetição, peça os valores únicos de uma chave — mas `nome` existe em dois níveis (estado e região), então use uma consulta para ser exato:

```bash
ja "https://servicodados.ibge.gov.br/api/v1/localidades/estados" -q ".[].regiao.nome"
```

Busca de texto, sem diferenciar maiúsculas:

```bash
ja "https://servicodados.ibge.gov.br/api/v1/localidades/estados" -F grande
```

```
.[10].nome = "Rio Grande do Norte"
.[22].nome = "Rio Grande do Sul"
```

O resultado traz o caminho exato de cada ocorrência, que pode ser colado direto em um `-q`.

---

## 2. BrasilAPI — feriados nacionais

`https://brasilapi.com.br/api/feriados/v1/2026`

```bash
ja "https://brasilapi.com.br/api/feriados/v1/2026" -T
```

```
╭────────────┬──────────────────────────┬──────────┬───────────────╮
│ date       │ name                     │ type     │ weekday       │
├────────────┼──────────────────────────┼──────────┼───────────────┤
│ 2026-01-01 │ Confraternização mundial │ national │ quinta-feira  │
│ 2026-02-16 │ Carnaval                 │ national │ segunda-feira │
│ 2026-02-17 │ Carnaval                 │ national │ terça-feira   │
│ 2026-04-03 │ Sexta-feira Santa        │ national │ sexta-feira   │
│ 2026-04-05 │ Páscoa                   │ national │ domingo       │
│ 2026-04-21 │ Tiradentes               │ national │ terça-feira   │
│ 2026-05-01 │ Dia do trabalho          │ national │ sexta-feira   │
│ 2026-06-04 │ Corpus Christi           │ national │ quinta-feira  │
│ 2026-09-07 │ Independência do Brasil  │ national │ segunda-feira │
│ 2026-10-12 │ Nossa Senhora Aparecida  │ national │ segunda-feira │
│ 2026-11-02 │ Finados                  │ national │ segunda-feira │
│ 2026-11-15 │ Proclamação da República │ national │ domingo       │
│ 2026-11-20 │ Dia da consciência negra │ national │ sexta-feira   │
│ 2026-12-25 │ Natal                    │ national │ sexta-feira   │
╰────────────┴──────────────────────────┴──────────┴───────────────╯
```

Em que dias da semana caem os feriados? O modo de valores (`-k`) responde, porque só mostra valores únicos:

```bash
ja "https://brasilapi.com.br/api/feriados/v1/2026" -k weekday
```

```
quinta-feira
segunda-feira
terça-feira
sexta-feira
domingo
```

Nenhum feriado nacional cai numa quarta ou num sábado em 2026. Para levar a tabela para uma planilha:

```bash
ja "https://brasilapi.com.br/api/feriados/v1/2026" --csv > feriados.csv
```

---

## 3. USGS — terremotos da semana

`https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson`

O serviço geológico dos EUA publica, em GeoJSON, todo terremoto de magnitude 4,5 ou mais dos últimos sete dias. É um arquivo maior e mais variado — bom para o painel de estatísticas:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -s -n 5
```

```
━━ Overview ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  Size             88.7 KB  (90,851 bytes)
  Documents        1
  Values           4,589
  Max depth        5
  Unique keys      36  (4,074 occurrences)

━━ Types ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  string   ████████████████████████████       1,932   42.1%
  number   ███████████████████████▌           1,624   35.4%
  bool                                            0    0.0%
  null     ███████▌                             521   11.4%
  object   █████▌                               383    8.3%
  array    █▉                                   129    2.8%

━━ Top 5 keys ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  type   ████████████████████████████         382
  status █████████▍                           128
  title  █████████▍                           128
  url    █████████▍                           128
  alert  █████████▎                           127
```

O painel já conta uma história: 11% dos valores são `null` (muitos campos opcionais) e não há nenhum booleano — o campo `tsunami`, como se vê abaixo, é 0 ou 1.

Os metadados ficam em um objeto separado:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -q .metadata
```

```json
{
  "generated": 1796349744000,
  "url": "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson",
  "title": "USGS Magnitude 4.5+ Earthquakes, Past Week",
  "status": 200,
  "api": "2.8.2",
  "count": 127
}
```

Cada terremoto guarda os dados em `properties`. Consulta + tabela + escolha de colunas:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -q ".features[].properties" -T -k mag place tsunami -n 8
```

```
╭─────┬─────────────────────────────────────┬─────────╮
│ mag │ place                               │ tsunami │
├─────┼─────────────────────────────────────┼─────────┤
│ 4.9 │ 275 km ESE of Attu Station, Alaska  │       0 │
│ 4.7 │ 72 km WSW of Buala, Solomon Islands │       0 │
│   5 │ 7 km WNW of Tonosí, Panama          │       0 │
│ 4.9 │ Tonga region                        │       0 │
│ 4.7 │ northern Mid-Atlantic Ridge         │       0 │
│ 5.4 │ 21 km ESE of Tosya, Turkey          │       0 │
│ 5.3 │ 64 km NNW of Ende, Indonesia        │       0 │
│ 5.7 │ 262 km WSW of Adak, Alaska          │       1 │
╰─────┴─────────────────────────────────────┴─────────╯
```

Que valores um campo pode assumir? Útil para entender enumerações que a documentação não lista:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -k alert magType
```

```
null
mb
mww
green
ml
mwr
mw
```

Busca por texto:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -F japan
```

```
.features[96].properties.place = "36 km WNW of Naha, Japan"
.features[96].properties.title = "M 5.0 - 36 km WNW of Naha, Japan"
.features[108].properties.place = "Bonin Islands, Japan region"
...
```

E por expressão regular — qualquer número que comece com 6 ou 7:

```bash
ja "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_week.geojson" -g "^[67]\.\d"
```

```
.features[57].properties.mag = 6.8
.features[83].properties.mag = 7.4
.features[83].properties.mmi = 7.875
...
```

A regex olha todos os campos, então também aparecem `mmi`, `dmin` e coordenadas. Para ficar só com a magnitude, combine com o `grep` do sistema: acrescente `| grep "\.mag ="` ao comando.

---

## 4. PokéAPI — um JSON grande e profundo

`https://pokeapi.co/api/v2/pokemon/pikachu`

Este é o tipo de resposta que assusta quando aberta no navegador: o esquema tem **406 caminhos distintos** e a chave `name` aparece com 198 valores diferentes. A árvore com profundidade limitada dá a visão geral sem afogar você:

```bash
ja "https://pokeapi.co/api/v2/pokemon/pikachu" -t -D 1
```

```
◆ {21}
├─ id: 25
├─ name: "pikachu"
├─ base_experience: 112
├─ height: 4
├─ is_default: true
├─ order: 35
├─ weight: 60
├─ abilities […2]
├─ past_abilities […1]
├─ forms […1]
├─ game_indices […46]
├─ held_items […2]
├─ location_area_encounters: "https://pokeapi.co/api/v2/pokemon/25/encounters"
├─ moves […110]
├─ species {…2}
├─ sprites {…10}
├─ cries {…2}
├─ stats […6]
├─ past_stats […2]
├─ types […1]
└─ past_types [0]
```

`[…110]` significa "array com 110 itens, recolhido". Aumente o `-D` para abrir mais níveis. A partir daí, vá direto ao que interessa:

```bash
ja "https://pokeapi.co/api/v2/pokemon/pikachu" -q ".types[].type.name"
```

```
"electric"
```

```bash
ja "https://pokeapi.co/api/v2/pokemon/pikachu" -q ".abilities[].ability.name"
```

```
"static"
"lightning-rod"
```

```bash
ja "https://pokeapi.co/api/v2/pokemon/pikachu" -q .stats -T
```

```
╭───────────┬────────┬──────╮
│ base_stat │ effort │ stat │
├───────────┼────────┼──────┤
│        35 │      0 │ {2}  │
│        55 │      0 │ {2}  │
│        40 │      0 │ {2}  │
│        50 │      0 │ {2}  │
│        50 │      0 │ {2}  │
│        90 │      2 │ {2}  │
╰───────────┴────────┴──────╯
```

O nome de cada atributo está dentro do objeto `stat`; `-q ".stats[].stat.name"` lista todos.

---

## 5. GitHub — dados de um repositório

`https://api.github.com/repos/golang/go`

A resposta tem 108 chaves, quase todas URLs. Em vez de ler tudo, peça só o que quer:

```bash
ja "https://api.github.com/repos/golang/go" -k full_name description language stargazers_count forks_count open_issues_count
```

```
golang/go
The Go programming language
139742
Go
20093
9982
```

Os valores saem na ordem em que aparecem no documento, não na ordem em que você escreveu as chaves. No terminal cada linha vem rotulada com a chave (`stargazers_count │ 139742`).

Não lembra o nome exato do campo? Procure:

```bash
ja "https://api.github.com/repos/golang/go" -F issue
```

```
.issue_events_url = "https://api.github.com/repos/golang/go/issues/events{/number}"
.issue_comment_url = "https://api.github.com/repos/golang/go/issues/comments{/number}"
.issues_url = "https://api.github.com/repos/golang/go/issues{/number}"
.has_issues = true
.open_issues_count = 9982
.open_issues = 9982
```

A busca cobre chaves e valores. E um objeto aninhado inteiro:

```bash
ja "https://api.github.com/repos/golang/go" -q .license
```

```json
{
  "key": "bsd-3-clause",
  "name": "BSD 3-Clause \"New\" or \"Revised\" License",
  "spdx_id": "BSD-3-Clause",
  "url": "https://api.github.com/licenses/bsd-3-clause",
  "node_id": "MDc6TGljZW5zZTU="
}
```

A API do GitHub limita requisições anônimas (60 por hora por IP). Se receber `HTTP 403`, espere ou envie um token seu com `-H "Authorization: Bearer SEU_TOKEN"`.

---

## 6. Prêmio Nobel — 125 anos de premiados

`https://api.nobelprize.org/v1/prize.json`

Todos os prêmios desde 1901 em um único arquivo de 229 KB.

```bash
ja "https://api.nobelprize.org/v1/prize.json" -k category
```

```
chemistry
economics
literature
peace
physics
medicine
```

Busca em quase 9 mil valores, instantânea:

```bash
ja "https://api.nobelprize.org/v1/prize.json" -F "black hole"
```

```
.prizes[40].laureates[0].motivation = "\"for the discovery that black hole formation is a robust prediction of the general theory of relativity\""
```

```bash
ja "https://api.nobelprize.org/v1/prize.json" -F einstein
```

```
.prizes[154].laureates[0].motivation = "\"for the achievement of Bose-Einstein condensation in dilute gases of alkali atoms, ...\""
.prizes[586].laureates[0].surname = "Einstein"
```

A busca devolveu o índice; agora dá para puxar o prêmio completo com `-q ".prizes[586]"`.

Vai consumir essa API num programa? Gere os tipos a partir dos dados reais:

```bash
ja "https://api.nobelprize.org/v1/prize.json" --gen ts
```

```ts
export interface Root {
  prizes: Prize[];
}

export interface Prize {
  year: string;
  category: string;
  laureates?: Laureate[];
  overallMotivation?: string;
}

export interface Laureate {
  id: string;
  firstname: string;
  surname?: string;
  motivation: string;
  share: string;
}
```

Repare no que a inferência descobriu sozinha, olhando os 125 anos de dados: `laureates` é opcional (houve anos sem prêmio), `surname` é opcional (organizações premiadas não têm sobrenome) e `year` é texto, não número. Troque `ts` por `go` para receber structs Go.

---

## 7. Open-Meteo — comparando o clima de duas cidades

`https://api.open-meteo.com/v1/forecast?latitude=...&longitude=...`

O modo plano (`-f`) mostra um caminho por linha — ótimo para respostas pequenas:

```bash
ja "https://api.open-meteo.com/v1/forecast?latitude=-23.55&longitude=-46.63&current=temperature_2m,wind_speed_10m&timezone=auto" -f
```

```
.latitude = -23.514938
.longitude = -46.610504
.timezone = "America/Sao_Paulo"
.elevation = 737.0
.current_units.temperature_2m = "°C"
.current_units.wind_speed_10m = "km/h"
.current.time = "2026-12-03T23:00"
.current.temperature_2m = 16.4
.current.wind_speed_10m = 9.3
...
```

O diff compara dois JSONs folha a folha — e os dois lados podem ser URLs. São Paulo contra Fortaleza, no mesmo instante:

```bash
ja "https://api.open-meteo.com/v1/forecast?latitude=-23.55&longitude=-46.63&current=temperature_2m,wind_speed_10m&timezone=auto" -d "https://api.open-meteo.com/v1/forecast?latitude=-3.73&longitude=-38.52&current=temperature_2m,wind_speed_10m&timezone=auto"
```

```
~ .latitude = -23.514938 → -3.7609842
~ .longitude = -46.610504 → -38.529663
~ .generationtime_ms = 0.04935264587402344 → 0.05221366882324219
~ .timezone = "America/Sao_Paulo" → "America/Fortaleza"
~ .elevation = 737.0 → 20.0
~ .current.temperature_2m = 16.4 → 27.9
~ .current.wind_speed_10m = 9.3 → 14.4
```

Só aparece o que é diferente: 11,5 °C a mais em Fortaleza. O mesmo truque serve para comparar a resposta de uma API em homologação e em produção, ou o mesmo endpoint ontem e hoje (salve um deles em arquivo).

---

## 8. Hacker News — várias URLs em paralelo

`https://hacker-news.firebaseio.com/v0/`

A API do Hacker News entrega primeiro uma lista de IDs e depois exige uma requisição por notícia. É o caso de uso do modo pipe (`-p`): o `ja` lê uma lista de URLs pelo stdin e baixa todas em paralelo.

Primeiro passo — os IDs das notícias em destaque (o JSON é só um array de números):

```bash
ja "https://hacker-news.firebaseio.com/v0/topstories.json" -q ".[]"
```

Segundo passo — transformar os 8 primeiros IDs em URLs e salvar numa lista. No Git Bash / Linux / macOS:

```bash
ja "https://hacker-news.firebaseio.com/v0/topstories.json" -q ".[]" | head -8 | sed "s#^#https://hacker-news.firebaseio.com/v0/item/#; s#\$#.json#" > hn.txt
```

No PowerShell:

```powershell
ja "https://hacker-news.firebaseio.com/v0/topstories.json" -q ".[]" | Select-Object -First 8 | ForEach-Object { "https://hacker-news.firebaseio.com/v0/item/$_.json" } | Set-Content hn.txt
```

Terceiro passo — entregar a lista ao `ja`:

```bash
cat hn.txt | ja -p -k title --quiet
```

```
NixOS 26.11
Unmodified 748B DeepSeek-v4.1-Flash on one RTX 4090
How Far Behind Are Open-Weight Models?
Rex is now available to everyone
Post-quantum key exchange in Tailscale v1.106
macOS 27.3: New "Accessibility" Permission Warning
Cloudflare will be fully post-quantum in 2027
I Quit Big Tech to Build with AI – Both the Doomers and Hype Crowd Are Wrong
```

As oito requisições levaram cerca de meio segundo no total, e a saída respeita a ordem da lista mesmo com os downloads acontecendo ao mesmo tempo. O `--quiet` remove a linha `Input: ...` que separa cada fonte.

Com um modelo (`-rv`) dá para montar a saída no formato que quiser:

```bash
cat hn.txt | ja -p -k title -rv "* {value}\n" --quiet
```

Quer analisar depois sem baixar de novo? Acrescente `-c`: tudo o que foi lido vai para um arquivo de cache, que é um JSON comum.

```bash
cat hn.txt | ja -p -c --quiet
```

```bash
ja _stdin_cache.json -k title score
```

Por padrão cada URL da lista é tratada como um documento separado. Acrescente `-m` para mesclar tudo — por exemplo, uma tabela única com as oito notícias:

```bash
cat hn.txt | ja -p -m -T -k score title
```

O mesmo `-m` serve para uma pasta inteira de arquivos: `ja ./dados -k url -m` lista cada URL distinta encontrada em qualquer JSON da pasta.

O repositório traz uma lista pronta em [`examples/list_jsons.txt`](../examples/list_jsons.txt), herdada da v1. Ela é antiga e não foi conferida para este documento, então parte daquelas APIs pode ter saído do ar; o `ja` avisa quais falharam e segue com as demais.

---

## Resumo: qual modo usar para quê

| Pergunta | Modo | Exemplo acima |
|----------|------|---------------|
| Que forma tem esse JSON? | `-S` (esquema) | IBGE |
| É uma lista de objetos — quero ver como tabela | `-T`, com `-k` para escolher colunas | BrasilAPI, USGS |
| Que valores esse campo assume? | `-k campo` | BrasilAPI, USGS, Nobel |
| O arquivo é enorme, por onde começo? | `-s` (estatísticas) e `-t -D 1` (árvore rasa) | USGS, PokéAPI |
| Quero um pedaço específico | `-q ".caminho[].campo"` | PokéAPI, GitHub |
| Onde está tal texto? | `-F texto` ou `-g regex` | IBGE, Nobel, USGS |
| Preciso dos tipos para programar | `--gen ts` / `--gen go` | Nobel |
| O que mudou entre duas respostas? | `-d outra` | Open-Meteo |
| Tenho muitas URLs | `cat lista.txt \| ja -p` | Hacker News |
| Tenho uma pasta cheia de JSONs | `ja ./pasta -k campo -m` | — |
| Quantos existem? Quantos de cada? | `--count` e `--tally` | — |
| Só os itens que atendem a uma condição | `-q ".itens[]" -w "campo>10"` | — |
| Quero levar para planilha | `--csv > arquivo.csv` | BrasilAPI |

A referência completa de cada opção está em [USAGE.pt-BR.md](USAGE.pt-BR.md).

### Outras APIs públicas para experimentar

Não foram testadas neste documento; todas dispensam chave na data em que ele foi escrito.

- `https://jsonplaceholder.typicode.com/users` — dados fictícios, bons para treinar `-T` e `--gen`
- `https://api.github.com/users/octocat/repos` — lista de repositórios de um usuário
- `https://brasilapi.com.br/api/banks/v1` — bancos brasileiros
- `https://servicodados.ibge.gov.br/api/v1/localidades/estados/CE/municipios` — municípios de um estado (troque a sigla)
- `https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/all_day.geojson` — todos os terremotos das últimas 24 horas
