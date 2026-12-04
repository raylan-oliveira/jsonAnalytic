# Testes

> 🇺🇸 [English version](TESTING.md)

A suíte inteira usa apenas o pacote `testing` da biblioteca padrão do Go.

## Como rodar

Tudo:

```bash
go test .
```

Com o detector de condições de corrida (precisa de um compilador C):

```bash
go test -race .
```

Relatório de cobertura:

```bash
go test -cover .
```

Fuzzing (roda até você interromper, ou pelo tempo indicado):

```bash
go test -run "^$" -fuzz FuzzParse -fuzztime 60s .
```

Benchmarks:

```bash
go test -run "^$" -bench . .
```

## Últimos resultados registrados

Windows 11, Go 1.27, Core i5 de 12ª geração:

| Verificação | Resultado |
|-------------|-----------|
| `go vet .` | limpo |
| `go test .` | passa |
| `go test -race .` | passa |
| Cobertura de instruções | 93,8 % |
| Fuzzing, 40 s | 773 647 execuções, nenhuma falha |
| Compilação cruzada | windows, linux e darwin compilam |

## O que é testado

### Scanner — `scan_test.go`

| Teste | O que ele prova |
|-------|-----------------|
| `TestParseEvents` | a sequência exata de eventos `Begin` / `End` / `Value`, as chaves, a contagem de filhos e os intervalos de bytes brutos |
| `TestParseValid` | escalares, aninhamento, aspas escapadas, strings maiores que o caminho rápido, BOM, JSON Lines, JSON concatenado |
| `TestParseInvalid` | 19 entradas malformadas, cada uma conferida quanto à **posição exata em bytes** e à mensagem do erro |
| `TestParseDepthLimit` | aninhamento além de 10 000 níveis é rejeitado em vez de estourar a pilha |
| `TestLineCol` | conversão de posição para linha/coluna, usada nas mensagens de erro |
| `TestUnesc` | a decodificação de escapes coincide com o `encoding/json`, incluindo escapes `\u` e pares substitutos; escapes malformados nunca causam pânico |
| `TestAppendCompact` | a remoção de espaços coincide com `json.Compact` |
| `TestRoundTrip` | **400 documentos aleatórios** (aninhamento profundo, strings complicadas cheias de aspas, barras invertidas, colchetes, emoji): `--minify` tem de ser igual a `json.Compact`, `--pretty` igual a `json.Indent`, e o número de folhas igual ao de um percurso de referência sobre o documento decodificado |
| `FuzzParse` | bytes arbitrários nunca causam pânico em nenhum handler, e tudo o que `json.Valid` aceita é aceito |

### Linha de comando — `cli_test.go`

Estes testes chamam `run()` — o ponto de entrada real do programa — com argumentos, um leitor de stdin e stdout/stderr capturados, então exercitam a ferramenta exatamente como um usuário.

| Área | Testes |
|------|--------|
| Comportamento da v1 | `TestKeys`, `TestKeysSort`, `TestValues`, `TestValuesContainersAndScalars`, `TestValuesGlobAndIgnoreCase`, `TestTemplates`, `TestPipeList`, `TestStdinJSON`, `TestParseArgsCompat` |
| Cache | `TestCache` (desligado por padrão, conteúdo é JSON válido, nunca sobrescreve, leitura de um cache, `-c false`, nomes), `TestCacheFileName` |
| Modos novos | `TestTree`, `TestFlat`, `TestPrettyMinify`, `TestQuery`, `TestParseQuery`, `TestFindAndGrep`, `TestContainsFold`, `TestSchema`, `TestGenTypeScript`, `TestGenGo`, `TestStats`, `TestTable`, `TestCSV`, `TestDiff` |
| Entradas | `TestHTTP` (servidor de teste local: cabeçalhos personalizados, user agent, 12 downloads em paralelo relatados em ordem, HTTP 404, resposta que não é JSON), `TestGlobAndMultipleInputs` |
| Erros | `TestErrors` (posição, trecho e marcador; uma entrada ruim não interrompe as outras), `TestArgErrors` (toda linha de comando inválida sai com código 2) |
| Apresentação | `TestColorModes` (as cores nunca alteram o texto; `NO_COLOR`), `TestFancyLayouts` (todos os modos renderizados com cores ligadas), `TestStyleHelpers` (formatação de números, largura de texto com caracteres CJK e combinantes, corte, barras), `TestHelpAndVersion` |

Detalhes que valem nota:

- `TestGenGo` passa as structs geradas pelo `go/format`, então a saída é garantidamente Go válido.
- `TestCSV` lê a saída de volta com `encoding/csv`.
- `TestHTTP` nunca toca a internet; usa `net/http/httptest`.
- Os testes que gravam arquivos de cache rodam dentro de um diretório temporário.

### Benchmarks

`BenchmarkScan` mede o scanner puro; `BenchmarkStdlibUnmarshal` é a referência; os demais medem modos completos em um documento gerado de 6 MB.

```
BenchmarkScan              1145.81 MB/s        0 B/op        0 allocs/op
BenchmarkStdlibUnmarshal     73.58 MB/s 34531430 B/op  1000793 allocs/op
BenchmarkKeys               791.48 MB/s     4816 B/op       49 allocs/op
BenchmarkValues             735.29 MB/s    52962 B/op      536 allocs/op
BenchmarkSchema             588.66 MB/s     5309 B/op      149 allocs/op
BenchmarkFind               486.94 MB/s     6018 B/op       32 allocs/op
BenchmarkQuery              450.32 MB/s  1601674 B/op    20019 allocs/op
BenchmarkStats              425.03 MB/s    15345 B/op      354 allocs/op
BenchmarkFlat               389.32 MB/s     1122 B/op       18 allocs/op
BenchmarkMinify             361.12 MB/s      200 B/op        5 allocs/op
BenchmarkTree               174.79 MB/s  1886546 B/op    99947 allocs/op
```

## O que os testes automáticos não cobrem

- O terminal real: a configuração de ANSI/UTF-8 do console no Windows e a detecção da largura do terminal são chamadas de sistema da plataforma e não são exercitadas pela suíte. O código de layout é testado com as cores forçadas e uma largura fixa.
- Endpoints reais da internet (só é usado um servidor HTTP local).
- Arquivos muito grandes são cobertos por medição manual, não por um teste.

## Como escrever um teste novo

Use o auxiliar `ja`: ele roda o programa e devolve stdout, stderr e o código de saída.

```go
func TestMeuModo(t *testing.T) {
    r := ja(t, `{"a":1}`, "-p", "--meu-modo")   // o segundo argumento é o stdin ("" = nenhum)
    eq(t, r.rc, 0)
    eq(t, lines(r.out), []string{"linha esperada"})
}
```

`tmpFile` cria um arquivo em um diretório temporário, `chdir` troca de diretório durante o teste, e a regex `ansi` remove os códigos de cor.
