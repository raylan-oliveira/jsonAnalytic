package main

// End-to-end tests: every test drives run() exactly like the command line.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"go/format"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
)

const sample = "examples/sample.json"

type result struct {
	out, err string
	rc       int
}

func ja(t *testing.T, stdin string, args ...string) result {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	t.Setenv("FORCE_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "")
	var out, errb bytes.Buffer
	var in *strings.Reader
	var rc int
	if stdin == "" {
		rc = run(args, nil, &out, &errb, false)
	} else {
		in = strings.NewReader(stdin)
		rc = run(args, in, &out, &errb, false)
	}
	return result{out.String(), errb.String(), rc}
}

func lines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("\n got: %#v\nwant: %#v", got, want)
	}
}

func tmpFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// ---------------------------------------------------------------- legacy behaviour

func TestKeys(t *testing.T) {
	r := ja(t, "", "-i", sample)
	want := strings.Fields("store open rating owner address city state geo lat lng tags users id name email active roles url nickname products sku price stock dims w h meta")
	want = append(want, "generated at", "version", "empty", "none")
	eq(t, lines(r.out), want)
	eq(t, r.rc, 0)
	eq(t, r.err, "")
	// positional input behaves the same
	eq(t, ja(t, "", sample).out, r.out)
}

func TestKeysSort(t *testing.T) {
	byName := lines(ja(t, "", sample, "--sort", "name").out)
	eq(t, byName[:3], []string{"active", "address", "city"})
	byCount := lines(ja(t, "", sample, "--sort=count").out)
	eq(t, byCount[0], "name")
}

func TestValues(t *testing.T) {
	r := ja(t, "", "-i", sample, "-k", "name", "url")
	eq(t, lines(r.out), []string{
		"Ana", "https://example.com/ana", "Bruno", "https://example.com/bruno",
		"Carla", "https://example.com/carla", "https://example.com/ana2",
		`Café "Especial"`, "Açúcar\tMascavo", "Chá 🍵 Verde",
	})
}

func TestValuesContainersAndScalars(t *testing.T) {
	eq(t, lines(ja(t, "", sample, "-k", "dims", "open", "owner").out),
		[]string{"true", "null", `{"w":10,"h":20}`, `{"w":8,"h":15}`, "null"}) // owner:null and dims:null are distinct pairs
	eq(t, lines(ja(t, "", sample, "-k", "roles").out), []string{`["admin","dev"]`, `["dev"]`, `[]`, `["ops"]`})
}

func TestValuesGlobAndIgnoreCase(t *testing.T) {
	eq(t, lines(ja(t, "", sample, "-k", "l*").out), []string{"-3.7319", "-38.5267"})
	eq(t, lines(ja(t, "", sample, "-k", "STORE", "-I").out), []string{"Mercado Central"})
	eq(t, ja(t, "", sample, "-k", "STORE").out, "")
}

func TestTemplates(t *testing.T) {
	r := ja(t, "", `{"a":1,"b":{"c":2}}`, "-p", "-rk", `<{key}>`)
	eq(t, r.out, "")
	r = ja(t, `{"a":1,"b":{"c":2}}`, "-p", "-rk", `<{key}>`)
	eq(t, r.out, "<a><b><c>")
	eq(t, ja(t, `{"a":1,"b":{"c":2}}`, "-p", "-rk", `\1\n`).out, "a\nb\nc\n")
	eq(t, ja(t, `{"a":1,"x":{"a":2}}`, "-p", "-k", "a", "-rv", `v={value};\t`).out, "v=1;\tv=2;\t")
	eq(t, ja(t, `{"a":1}`, "-p", "--regex_key", "false").out, "a\n")
}

func TestPipeList(t *testing.T) {
	a := tmpFile(t, "a.json", `{"x":1,"y":2}`)
	b := tmpFile(t, "b.json", `{"y":3,"z":4}`)
	r := ja(t, a+"\n\n# comment\n"+b+"\r\n", "-p")
	eq(t, lines(r.out), []string{"x", "y", "y", "z"})
	eq(t, lines(r.err), []string{"Input: " + a, "Input: " + b})
	r = ja(t, a+"\n"+b+"\n", "-p", "-k", "y", "--quiet")
	eq(t, lines(r.out), []string{"2", "3"})
	eq(t, r.err, "")
}

func TestStdinJSON(t *testing.T) {
	eq(t, lines(ja(t, `{"a":{"b":1}}`, "-p").out), []string{"a", "b"})
	eq(t, lines(ja(t, `{"a":{"b":1}}`).out), []string{"a", "b"})        // auto-detected pipe
	eq(t, lines(ja(t, `[{"k":1}]`, "-").out), []string{"k"})            // explicit "-"
	eq(t, lines(ja(t, "\xEF\xBB\xBF{\"bom\":1}").out), []string{"bom"}) // PowerShell BOM
}

func TestCache(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"a":1,"b":{"c":[1, 2]},"d":"x"}`), 0o644)
	chdir(t, dir)

	// off by default
	ja(t, "", "data.json")
	if m, _ := filepath.Glob("*_cache.json"); len(m) != 0 {
		t.Fatalf("cache created without -c: %v", m)
	}

	r := ja(t, "", "data.json", "-c")
	if !strings.Contains(r.err, "[_data_cache.json] create!") {
		t.Fatalf("stderr = %q", r.err)
	}
	raw, err := os.ReadFile("_data_cache.json")
	if err != nil {
		t.Fatal(err)
	}
	var pairs []map[string]any
	if err := json.Unmarshal(raw, &pairs); err != nil {
		t.Fatalf("cache is not valid JSON: %v\n%s", err, raw)
	}
	eq(t, len(pairs), 4)
	eq(t, pairs[0], map[string]any{"a": 1.0})
	eq(t, pairs[2], map[string]any{"b": map[string]any{"c": []any{1.0, 2.0}}})

	// never overwritten
	r = ja(t, "", "data.json", "-c", "true")
	if !strings.Contains(r.err, "exist... Not created!") {
		t.Errorf("stderr = %q", r.err)
	}

	// reading a cache lists its keys and never creates another cache
	r = ja(t, "", "_data_cache.json", "-c")
	eq(t, lines(r.out), []string{"a", "c", "b", "d"})
	eq(t, r.err, "")
	eq(t, lines(ja(t, "", "_data_cache.json", "-k", "d").out), []string{"x"})

	// -c false, and naming by keys / stdin
	ja(t, "", "data.json", "-k", "a", "d", "-c", "false")
	if _, err := os.Stat("_a_d_cache.json"); err == nil {
		t.Error("-c false still wrote a cache")
	}
	ja(t, "", "data.json", "-k", "a", "d", "--create_cache=true")
	if _, err := os.Stat("_a_d_cache.json"); err != nil {
		t.Error("expected _a_d_cache.json")
	}
	ja(t, `{"q":1}`, "-p", "-c")
	if _, err := os.Stat("_stdin_cache.json"); err != nil {
		t.Error("expected _stdin_cache.json")
	}
}

func TestCacheFileName(t *testing.T) {
	long := strings.Repeat("k", 80)
	cases := []struct {
		cfg  config
		srcs []*source
		want string
	}{
		{config{}, []*source{{name: "file.json"}}, "_file_cache.json"},
		{config{}, []*source{{name: `dir/sub\f.json`}}, "_dir_sub_f_cache.json"},
		{config{}, []*source{{name: "https://api.example.com:8080/x?y=1", url: true}}, "_api.example.com_8080_cache.json"},
		{config{}, []*source{{name: "stdin", stdin: true}}, "_stdin_cache.json"},
		{config{fromStdin: true}, []*source{{name: "a.json"}, {name: "b.json"}}, "_stdin_cache.json"},
		{config{keys: []string{"name", "url"}}, []*source{{name: "f.json"}}, "_name_url_cache.json"},
		{config{keys: []string{long}}, []*source{{name: "f.json"}}, "_" + long[:49] + "_cache.json"},
	}
	for _, c := range cases {
		eq(t, cacheFileName(&c.cfg, c.srcs), c.want)
	}
}

// ---------------------------------------------------------------- new modes

func TestTree(t *testing.T) {
	r := ja(t, `{"a":1,"b":{"c":[true,null],"d":{}},"e":"x"}`, "-t")
	eq(t, lines(r.out), []string{
		"◆ {3}",
		"├─ a: 1",
		"├─ b {2}",
		"│  ├─ c [2]",
		"│  │  ├─ 0: true",
		"│  │  └─ 1: null",
		"│  └─ d {0}",
		`└─ e: "x"`,
	})
	r = ja(t, `{"a":1,"b":{"c":[true,null],"d":{}},"e":"x"}`, "-t", "-D", "1")
	eq(t, lines(r.out), []string{"◆ {3}", "├─ a: 1", "├─ b {…2}", `└─ e: "x"`})
	// long strings are shortened
	r = ja(t, `["`+strings.Repeat("é", 300)+`"]`, "--tree")
	if !strings.Contains(r.out, "…\" (600 B)") {
		t.Errorf("tree did not truncate: %q", r.out)
	}
}

func TestFlat(t *testing.T) {
	r := ja(t, `{"a":[1,{"b c":null}],"e":{},"f":[],"x-y":true}`, "-f")
	eq(t, lines(r.out), []string{`.a[0] = 1`, `.a[1]["b c"] = null`, `.e = {}`, `.f = []`, `.["x-y"] = true`})
	eq(t, ja(t, `42`, "-f").out, ". = 42\n")
}

func TestPrettyMinify(t *testing.T) {
	in := `{"a":[1,2,{}],"b":{"c":"d"},"e":[]}`
	eq(t, ja(t, in, "--minify").out, in+"\n")
	eq(t, ja(t, in, "--pretty", "--indent", "1").out, "{\n \"a\": [\n  1,\n  2,\n  {}\n ],\n \"b\": {\n  \"c\": \"d\"\n },\n \"e\": []\n}\n")
	// JSON Lines stay one document per line
	eq(t, ja(t, "{\"a\": 1}\n{\"a\": 2}", "--minify").out, "{\"a\":1}\n{\"a\":2}\n")
	raw, _ := os.ReadFile(sample)
	var want bytes.Buffer
	json.Indent(&want, raw, "", "  ")
	eq(t, ja(t, "", sample, "--pretty").out, strings.TrimRight(want.String(), "\n")+"\n")
}

func TestQuery(t *testing.T) {
	q := func(expr string, extra ...string) []string {
		t.Helper()
		r := ja(t, "", append([]string{sample, "-q", expr, "--indent", "0"}, extra...)...)
		eq(t, r.rc, 0)
		return lines(strings.ReplaceAll(r.out, "\n", " "))
	}
	eq(t, lines(ja(t, "", sample, "-q", ".users[].name").out), []string{`"Ana"`, `"Bruno"`, `"Carla"`, `"Ana"`})
	eq(t, lines(ja(t, "", sample, "-q", "users[*].id").out), []string{"1", "2", "3", "4"})
	eq(t, lines(ja(t, "", sample, "-q", ".users[2].name").out), []string{`"Carla"`})
	eq(t, lines(ja(t, "", sample, "-q", "..lat").out), []string{"-3.7319"})
	eq(t, lines(ja(t, "", sample, "-q", "..name").out), []string{`"Ana"`, `"Bruno"`, `"Carla"`, `"Ana"`, `"Café \"Especial\""`, `"Açúcar\tMascavo"`, `"Chá 🍵 Verde"`})
	eq(t, lines(ja(t, "", sample, "-q", `.meta["generated at"]`).out), []string{`"2026-12-03T21:00:00Z"`})
	eq(t, lines(ja(t, "", sample, "-q", ".address.*.lat").out), []string{"-3.7319"})
	eq(t, lines(ja(t, "", sample, "-q", ".products[].dims.w").out), []string{"10", "8"})
	eq(t, lines(ja(t, "", sample, "-q", ".tags").out), []string{"[", `  "food",`, `  "local",`, `  "24h"`, "]"})
	eq(t, ja(t, "", sample, "-q", ".nope").out, "")
	if len(q(".")) != 1 {
		t.Error("'.' should select the root")
	}
}

func TestParseQuery(t *testing.T) {
	good := map[string][]qseg{
		".":              nil,
		"":               nil,
		".a.b":           {{kind: qKey, key: "a"}, {kind: qKey, key: "b"}},
		"a[0]":           {{kind: qKey, key: "a"}, {kind: qIndex, idx: 0}},
		".a[].b":         {{kind: qKey, key: "a"}, {kind: qAnyIdx}, {kind: qKey, key: "b"}},
		".a[*]":          {{kind: qKey, key: "a"}, {kind: qAnyIdx}},
		".*":             {{kind: qAny}},
		"..id":           {{kind: qRec}, {kind: qKey, key: "id"}},
		".a..b":          {{kind: qKey, key: "a"}, {kind: qRec}, {kind: qKey, key: "b"}},
		"..":             {{kind: qRec}},
		`.["a.b"]["c]"]`: {{kind: qKey, key: "a.b"}, {kind: qKey, key: "c]"}},
		"[1][2]":         {{kind: qIndex, idx: 1}, {kind: qIndex, idx: 2}},
		"..[0]":          {{kind: qRec}, {kind: qIndex, idx: 0}},
	}
	for in, want := range good {
		got, err := parseQuery(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("parseQuery(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{".a.", ".a[", ".a[x]", ".a[-1]", `.["a`, `.["a"`, "a[1"} {
		if _, err := parseQuery(in); err == nil {
			t.Errorf("parseQuery(%q) should fail", in)
		}
	}
}

func TestFindAndGrep(t *testing.T) {
	eq(t, lines(ja(t, "", sample, "-F", "ANA").out), []string{
		`.users[0].name = "Ana"`, `.users[0].email = "ana@example.com"`, `.users[0].url = "https://example.com/ana"`,
		`.users[3].name = "Ana"`, `.users[3].email = "ana2@example.com"`, `.users[3].url = "https://example.com/ana2"`,
	})
	// keys match too, including containers
	eq(t, lines(ja(t, "", sample, "--find", "geo").out), []string{`.address.geo = {…}`})
	eq(t, lines(ja(t, "", sample, "-g", `^\d{2}$`).out), []string{
		".products[0].dims.w = 10", ".products[0].dims.h = 20", ".products[1].price = 12", ".products[1].dims.h = 15", ".products[2].stock = 45",
	})
	eq(t, ja(t, "", sample, "-g", "^fortaleza$").out, "")
	eq(t, lines(ja(t, "", sample, "-g", "^fortaleza$", "-I").out), []string{`.address.city = "Fortaleza"`})
	// non-ASCII text goes through the regex path
	eq(t, lines(ja(t, "", sample, "-F", "açúcar").out), []string{`.products[1].name = "Açúcar\tMascavo"`})
	r := ja(t, "", sample, "-g", "(")
	eq(t, r.rc, 2)
}

func TestContainsFold(t *testing.T) {
	for _, c := range []struct {
		b, p string
		want bool
	}{{"Hello World", "world", true}, {"HELLO", "hello", true}, {"hell", "hello", false}, {"", "a", false}, {"abc", "", true}, {"xaab", "ab", true}, {"A1-b", "1-b", true}} {
		if got := containsFold([]byte(c.b), []byte(c.p)); got != c.want {
			t.Errorf("containsFold(%q,%q) = %v", c.b, c.p, got)
		}
	}
}

func TestSchema(t *testing.T) {
	r := ja(t, `[{"id":1,"tag":"a"},{"id":2.5,"tag":null,"extra":[{"x":true}]}]`, "-S")
	eq(t, lines(r.out), []string{
		".\tarray\t1",
		".[]\tobject\t2",
		".[].id\tnumber\t2",
		".[].tag\tstring|null\t2",
		".[].extra?\tarray\t1",
		".[].extra[]\tobject\t1",
		".[].extra[].x\tbool\t1",
	})
}

func TestGenTypeScript(t *testing.T) {
	r := ja(t, `{"id":1,"tags":["a"],"owner":{"name":"x","age":null},"items":[{"sku":"a"},{"sku":"b","qty":2}],"mixed":[1,"a"],"odd key":true}`, "--gen", "ts")
	want := `export interface Root {
  id: number;
  tags: string[];
  owner: Owner;
  items: Item[];
  mixed: (string | number)[];
  "odd key": boolean;
}

export interface Owner {
  name: string;
  age: null;
}

export interface Item {
  sku: string;
  qty?: number;
}
`
	eq(t, r.out, want)
	eq(t, ja(t, `[1,2]`, "--gen=typescript").out, "export type Root = number[];\n")
}

func TestGenGo(t *testing.T) {
	r := ja(t, "", sample, "--gen", "go")
	src := "package x\n\n" + r.out
	if _, err := format.Source([]byte(src)); err != nil {
		t.Fatalf("generated Go does not parse: %v\n%s", err, r.out)
	}
	for _, want := range []string{
		"type Root struct {", "Users    []User    `json:\"users\"`", "Email    *string  `json:\"email\"`",
		"Nickname *string  `json:\"nickname,omitempty\"`", "Dims  *Dims   `json:\"dims\"`",
		"Rating   float64   `json:\"rating\"`", "Stock int64   `json:\"stock\"`", "GeneratedAt string `json:\"generated at\"`",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("missing %q in:\n%s", want, r.out)
		}
	}
	eq(t, ja(t, `[{"a":1}]`, "--gen", "go").out, "type Root = []RootItem\n\ntype RootItem struct {\n\tA int64 `json:\"a\"`\n}\n")
	eq(t, ja(t, `{}`, "--gen", "rust").rc, 2)
}

func TestStats(t *testing.T) {
	r := ja(t, "", sample, "-s")
	for _, want := range []string{"Values           77", "Max depth        4", "Unique keys      31  (62 occurrences)", "13 integers · 5 decimals", "min -38.5267 · max 120", "Empty {} / []    3", "Top 10 keys"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("stats missing %q in:\n%s", want, r.out)
		}
	}
	if !strings.Contains(ja(t, "", sample, "-s", "-n", "3").out, "Top 3 keys") {
		t.Error("-n should limit top keys")
	}
}

func TestTable(t *testing.T) {
	r := ja(t, `[{"id":1,"name":"Ana","tags":[1,2]},{"id":22,"name":null,"o":{"a":1}},7]`, "-T")
	eq(t, lines(r.out), []string{
		"╭────┬──────┬──────┬─────┬───────╮",
		"│ id │ name │ tags │ o   │ value │",
		"├────┼──────┼──────┼─────┼───────┤",
		"│  1 │ Ana  │ [2]  │     │       │",
		"│ 22 │ null │      │ {1} │       │",
		"│    │      │      │     │     7 │",
		"╰────┴──────┴──────┴─────┴───────╯",
	})
	// -k picks and orders columns; -n limits rows; -q selects the array
	r = ja(t, "", sample, "-q", ".users", "-T", "-k", "name", "id", "-n", "2")
	eq(t, lines(r.out), []string{
		"╭───────┬────╮", "│ name  │ id │", "├───────┼────┤", "│ Ana   │  1 │", "│ Bruno │  2 │", "╰───────┴────╯",
	})
	// JSON Lines: every document is a row
	r = ja(t, "{\"a\":1}\n{\"a\":2,\"b\":\"x\\ny\"}\n", "--table")
	eq(t, lines(r.out)[3:5], []string{"│ 1 │     │", "│ 2 │ x y │"})
	// several query matches become rows
	r = ja(t, "", sample, "-q", ".products[].dims", "-T")
	eq(t, lines(r.out)[3:6], []string{"│ 10 │ 20 │       │", "│  8 │ 15 │       │", "│    │    │ null  │"})
	eq(t, ja(t, "", sample, "-q", ".nope", "-T").rc, 1)
}

func TestCSV(t *testing.T) {
	r := ja(t, "", sample, "-q", ".products", "--csv")
	recs, err := csv.NewReader(strings.NewReader(r.out)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	eq(t, recs, [][]string{
		{"sku", "name", "price", "stock", "dims"},
		{"A-100", `Café "Especial"`, "32.5", "120", `{"w":10,"h":20}`},
		{"B-200", "Açúcar\tMascavo", "12", "0", `{"w":8,"h":15}`},
		{"C-300", "Chá 🍵 Verde", "18.9", "45", "null"},
	})
}

func TestDiff(t *testing.T) {
	a := tmpFile(t, "a.json", `{"keep":1,"chg":"x","gone":[1,2],"obj":{"k":true}}`)
	b := tmpFile(t, "b.json", `{"keep":1,"chg":"y","gone":[1],"obj":{"k":true,"n":null},"new":{}}`)
	r := ja(t, "", a, "-d", b)
	eq(t, lines(r.out), []string{`~ .chg = "x" → "y"`, `- .gone[1] = 2`, `+ .obj.n = null`, `+ .new = {}`})
	eq(t, ja(t, "", a, "--diff", a).out, "✓ identical\n")
	r = ja(t, "", a, "-d", filepath.Join(t.TempDir(), "missing.json"))
	eq(t, r.rc, 1)
}

// ---------------------------------------------------------------- input, errors, CLI

func TestHTTP(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/ok":
			if r.Header.Get("X-Token") != "abc" || !strings.Contains(r.Header.Get("User-Agent"), "Mozilla") {
				http.Error(w, "bad headers", 400)
				return
			}
			w.Write([]byte(`{"from":"http","n":` + r.URL.Query().Get("n") + `}`))
		case "/html":
			w.Write([]byte("<html>not json</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := ja(t, "", "-i", srv.URL+"/ok?n=1", "-H", "X-Token: abc", "-k", "from", "n")
	eq(t, lines(r.out), []string{"http", "1"})

	// many URLs from stdin, fetched in parallel, reported in order
	var list strings.Builder
	for i := 0; i < 12; i++ {
		list.WriteString(srv.URL + "/ok?n=" + string(rune('0'+i%10)) + "\n")
	}
	r = ja(t, list.String(), "-p", "-k", "n", "-H", "X-Token: abc", "--quiet", "-j", "4")
	eq(t, strings.Join(lines(r.out), ""), "012345678901")
	eq(t, r.rc, 0)

	r = ja(t, "", srv.URL+"/missing")
	eq(t, r.rc, 1)
	if !strings.Contains(r.err, "HTTP 404") {
		t.Errorf("stderr = %q", r.err)
	}
	r = ja(t, "", srv.URL+"/html")
	eq(t, r.rc, 1)
	if !strings.Contains(r.err, ":1:1: unexpected character '<'") {
		t.Errorf("stderr = %q", r.err)
	}
}

func TestGlobAndMultipleInputs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a1.json"), []byte(`{"one":1}`), 0o644)
	os.WriteFile(filepath.Join(dir, "a2.json"), []byte(`{"two":2}`), 0o644)
	os.WriteFile(filepath.Join(dir, "b.json"), []byte(`{"three":3}`), 0o644)
	r := ja(t, "", filepath.Join(dir, "a*.json"), filepath.Join(dir, "b.json"), "--quiet")
	eq(t, lines(r.out), []string{"one", "two", "three"})
}

func TestErrors(t *testing.T) {
	bad := tmpFile(t, "bad.json", "{\"a\": [1, 2,\n  \"x\": 3}")
	r := ja(t, "", bad)
	eq(t, r.rc, 1)
	eq(t, r.out, "")
	eq(t, lines(r.err), []string{"✗ " + bad + ":2:6: expected ',' or ']'", `  │   "x": 3}`, "  │      ^"})

	// a failing input does not stop the others
	good := tmpFile(t, "good.json", `{"ok":1}`)
	r = ja(t, "", bad, "nope-missing.json", good, "--quiet")
	eq(t, r.rc, 1)
	eq(t, r.out, "ok\n")
	if !strings.Contains(r.err, "nope-missing.json") {
		t.Errorf("stderr = %q", r.err)
	}

	eq(t, ja(t, "   ", "-p").rc, 2) // nothing usable on stdin
}

func TestArgErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--bogus"}, {"-k"}, {"-q"}, {"--sort", "x"}, {"--color", "x"}, {"-D", "-1"}, {"-n", "abc"},
		{"-t", "-s"}, {"--gen", "ts", "--csv"}, {"-q", ".a["},
	} {
		r := ja(t, "", append([]string{sample}, args...)...)
		if r.rc != 2 || !strings.HasPrefix(r.err, "✗ ") {
			t.Errorf("%v: rc=%d stderr=%q", args, r.rc, r.err)
		}
	}
}

func TestParseArgsCompat(t *testing.T) {
	c, err := parseArgs([]string{"-i", "a.json", "b.json", "-k", "name", "url", "-c", "false", "-rk", "false"})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, c.inputs, []string{"a.json", "b.json"})
	eq(t, c.keys, []string{"name", "url"})
	eq(t, c.mode, "values")
	eq(t, c.cache, false)
	eq(t, c.hasRK, false)

	for _, flag := range []string{"-p", "-P", "-pipe", "--pipe", "--PIPE"} {
		c, err := parseArgs([]string{flag, "--keys_search", "url"})
		if err != nil || !c.pipe || c.mode != "values" {
			t.Errorf("%s: %+v %v", flag, c, err)
		}
	}
	c, _ = parseArgs([]string{"--input_=x.json", "--create_cache", "--regex_value", "{value}\\n"})
	eq(t, c.inputs, []string{"x.json"})
	eq(t, c.cache, true)
	eq(t, c.rv, "\x00\n")
	eq(t, c.mode, "keys")

	c, _ = parseArgs([]string{"x.json", "-q", ".a"})
	eq(t, c.mode, "query")
	c, _ = parseArgs([]string{"x.json", "-q", ".a", "-T", "-k", "id"})
	eq(t, c.mode, "table")
}

func TestHelpAndVersion(t *testing.T) {
	r := ja(t, "")
	for _, want := range []string{"USAGE", "MODES", "--gen ts|go", "EXAMPLES"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("help missing %q", want)
		}
	}
	eq(t, ja(t, "", "--help").out, r.out)
	eq(t, ja(t, "", "-v").out, "jsonAnalytic "+version+"\n")
}

// ---------------------------------------------------------------- colours and layout

func TestColorModes(t *testing.T) {
	plain := ja(t, "", sample, "-t").out
	if strings.Contains(plain, "\x1b[") {
		t.Error("plain output contains ANSI codes")
	}
	col := ja(t, "", sample, "-t", "--color", "always", "--quiet").out
	if !strings.Contains(col, "\x1b[38;2;") {
		t.Error("--color always produced no colours")
	}
	// colours never change the text itself
	eq(t, ansi.ReplaceAllString(col, ""), plain)

	t.Run("NO_COLOR wins on a terminal", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		var out, errb bytes.Buffer
		run([]string{sample}, nil, &out, &errb, true)
		if strings.Contains(out.String(), "\x1b[") {
			t.Error("NO_COLOR ignored")
		}
	})
}

// TestFancyLayouts renders every mode with colours on and checks the stripped
// text, so the rich terminal layout is covered too.
func TestFancyLayouts(t *testing.T) {
	fancyRun := func(args ...string) string {
		t.Helper()
		r := ja(t, "", append(args, "--color", "always")...)
		eq(t, r.rc, 0)
		return ansi.ReplaceAllString(r.out, "")
	}
	out := fancyRun(sample)
	for _, want := range []string{"▌ examples/sample.json  1.2 KB", "KEY", "COUNT", "TYPES", "SAMPLE", `string|null  "ana@example.com"`, "✓ 31 unique keys · 62 occurrences"} {
		if !strings.Contains(out, want) {
			t.Errorf("keys layout missing %q in:\n%s", want, out)
		}
	}
	out = fancyRun(sample, "-k", "roles", "dims")
	if !strings.Contains(out, `roles │ ["admin","dev"]`) || !strings.Contains(out, "✓ 7 unique values · 7 matches for [roles, dims]") {
		t.Errorf("values layout:\n%s", out)
	}
	out = fancyRun(sample, "-S")
	if !strings.Contains(out, ".users[].nickname?") || !strings.Contains(out, "(? = optional field)") {
		t.Errorf("schema layout:\n%s", out)
	}
	out = fancyRun(sample, "-q", ".users[0].id")
	if !strings.Contains(out, ".users[0].id = 1\n") {
		t.Errorf("query layout:\n%s", out)
	}
	for _, args := range [][]string{{"-s"}, {"-f"}, {"-F", "ana"}, {"--gen", "ts"}, {"--gen", "go"}, {"-q", ".users", "-T"}, {"--pretty"}, {"-d", sample}} {
		fancyRun(append([]string{sample}, args...)...)
	}
	// every colour sequence is closed: output must end in a reset state
	raw := ja(t, "", sample, "-s", "--color", "always").out
	if i := strings.LastIndex(raw, "\x1b["); !strings.HasPrefix(raw[i:], "\x1b[0m") {
		t.Error("output does not end with a colour reset")
	}
}

func TestStyleHelpers(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 1234567: "1,234,567", -1234: "-1,234", -123456: "-123,456"} {
		eq(t, commas(n), want)
	}
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KB", 5 << 20: "5.0 MB", 3 << 30: "3.00 GB"} {
		eq(t, human(n), want)
	}
	eq(t, width("abc"), 3)
	eq(t, width("中文"), 4)
	eq(t, width("é"), 1)
	eq(t, fit("hello world", 6), "hello…")
	eq(t, fit("hi", 6), "hi")
	eq(t, fit("中文字", 5), "中文…")
	eq(t, padL("7", 3), "  7")
	eq(t, padR("中", 4), "中  ")
	eq(t, oneLine("a\nb\tc"), "a b c")
	setColors(false)
	eq(t, bar(0.5, 4), "██  ")
	eq(t, bar(0, 4), "    ")
	eq(t, bar(1, 4), "████")
	eq(t, bar(0.01, 4), "▏   ")
	_, plain := typesOf(mStr | mNull | mArr)
	eq(t, plain, "string|array|null")
	eq(t, pascal("generated at"), "GeneratedAt")
	eq(t, pascal("9lives"), "F9lives")
	eq(t, singular("categories"), "category")
	eq(t, singular("users"), "user")
	eq(t, singular("address"), "addressItem")
}
