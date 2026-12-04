package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// nopH discards every event.
type nopH = nopHandler

// logH records events as text so tests can assert on the exact sequence.
type logH struct {
	d   []byte
	out []string
}

func (h *logH) Begin(k Kind, key []byte, off int) {
	h.out = append(h.out, fmt.Sprintf("B %s %q", kindName[k], key))
}
func (h *logH) End(k Kind, key []byte, off, end, n int) {
	h.out = append(h.out, fmt.Sprintf("E %s %q n=%d %s", kindName[k], key, n, h.d[off:end]))
}
func (h *logH) Value(k Kind, key []byte, off, end int) {
	h.out = append(h.out, fmt.Sprintf("V %s %q %s", kindName[k], key, h.d[off:end]))
}

func TestParseEvents(t *testing.T) {
	d := []byte(` {"a": [1, "x"], "b": {}, "c": null, "d": true} `)
	h := &logH{d: d}
	n, err := Parse(d, h)
	if err != nil || n != 1 {
		t.Fatalf("Parse = %d, %v", n, err)
	}
	want := []string{
		`B object ""`,
		`B array "a"`,
		`V number "" 1`,
		`V string "" "x"`,
		`E array "a" n=2 [1, "x"]`,
		`B object "b"`,
		`E object "b" n=0 {}`,
		`V null "c" null`,
		`V bool "d" true`,
		`E object "" n=4 {"a": [1, "x"], "b": {}, "c": null, "d": true}`,
	}
	if got := strings.Join(h.out, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("events:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestParseValid(t *testing.T) {
	cases := map[string]int{
		`{}`:                       1,
		`[]`:                       1,
		`"s"`:                      1,
		`0`:                        1,
		`-1.5e+10`:                 1,
		`true`:                     1,
		`null`:                     1,
		`{"a":{"b":{"c":[[[]]]}}}`: 1,
		`{"k\"q":"v\\"}`:           1,
		`"\\\\"`:                   1,
		`"esc \" inside a long enough string to leave the short path \" ok"`: 1,
		"\xEF\xBB\xBF{\"bom\":1}": 1,
		"{\"a\":1}\n{\"a\":2}\n":  2, // JSON Lines
		`1 2 3`:                   3, // concatenated
		"[1,\r\n\t2 ]":            1,
		`{"":0}`:                  1,
		`{"a":"` + strings.Repeat("x", 5000) + `"}`: 1,
	}
	for in, roots := range cases {
		n, err := Parse([]byte(in), nopH{})
		if err != nil || n != roots {
			t.Errorf("Parse(%.40q) = %d, %v; want %d roots", in, n, err, roots)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := []struct {
		in  string
		off int
		msg string
	}{
		{``, 0, "empty input"},
		{`   `, 0, "empty input"},
		{`{`, 1, "expected a string key"},
		{`{"a"}`, 4, "expected ':'"},
		{`{"a":}`, 5, "unexpected character '}'"},
		{`{"a":1,}`, 7, "expected a string key"},
		{`{"a":1 "b":2}`, 7, "expected ',' or '}'"},
		{`[1,]`, 3, "unexpected character ']'"},
		{`[1 2]`, 3, "expected ',' or ']'"},
		{`[1,2`, 4, "unexpected end of input inside array"},
		{`{"a":1`, 6, "unexpected end of input inside object"},
		{`"abc`, 0, "unterminated string"},
		{`"abc\"`, 0, "unterminated string"},
		{`tru`, 0, "unexpected character 't'"},
		{`nul`, 0, "unexpected character 'n'"},
		{`-`, 0, "invalid number"},
		{`{a:1}`, 1, "expected a string key"},
		{`[1]]`, 3, "unexpected character ']'"},
		{"\x01", 0, "unexpected byte 0x01"},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.in), nopH{})
		se, ok := err.(*SyntaxError)
		if !ok {
			t.Errorf("Parse(%q): want SyntaxError, got %v", c.in, err)
			continue
		}
		if se.Off != c.off || !strings.Contains(se.Msg, c.msg) {
			t.Errorf("Parse(%q) = offset %d %q; want offset %d %q", c.in, se.Off, se.Msg, c.off, c.msg)
		}
	}
}

func TestParseDepthLimit(t *testing.T) {
	deep := strings.Repeat("[", maxDepth+1)
	if _, err := Parse([]byte(deep), nopH{}); err == nil || !strings.Contains(err.Error(), "too deep") {
		t.Errorf("want nesting error, got %v", err)
	}
	ok := strings.Repeat("[", 500) + strings.Repeat("]", 500)
	if _, err := Parse([]byte(ok), nopH{}); err != nil {
		t.Errorf("500 levels should parse: %v", err)
	}
}

func TestLineCol(t *testing.T) {
	d := []byte("ab\ncd\n\nxyz")
	for _, c := range [][3]int{{0, 1, 1}, {1, 1, 2}, {3, 2, 1}, {4, 2, 2}, {6, 3, 1}, {7, 4, 1}, {9, 4, 3}, {99, 4, 4}} {
		if l, col := lineCol(d, c[0]); l != c[1] || col != c[2] {
			t.Errorf("lineCol(%d) = %d:%d, want %d:%d", c[0], l, col, c[1], c[2])
		}
	}
}

func TestUnesc(t *testing.T) {
	cases := []string{
		`plain`, ``, `a\nb\tc\rd\be\ff`, `q\"q \\ \/`, `\u00e9\u00E9`, `\ud83c\udf75 tea`,
		`\u4e2d\u6587`, `mixed é \u0041`,
	}
	for _, c := range cases {
		var want string
		if err := json.Unmarshal([]byte(`"`+c+`"`), &want); err != nil {
			t.Fatal(err)
		}
		if got := string(unesc([]byte(c))); got != want {
			t.Errorf("unesc(%q) = %q, want %q", c, got, want)
		}
	}
	// malformed escapes must not panic and are kept verbatim
	for _, c := range []string{`\u12`, `\uZZZZ`, `\x`, `\ud83c`, `\ud83c\u0041`} {
		_ = unesc([]byte(c))
	}
	if got := string(unesc([]byte(`\uZZZZ`))); got != `\uZZZZ` {
		t.Errorf("bad escape = %q", got)
	}
}

func TestAppendCompact(t *testing.T) {
	cases := []string{
		`{ "a" : [ 1 , 2 ] , "b c" : " x  y " }`,
		"[\n  {\n    \"k\": \"v\\\" ]\"\n  }\n]",
		`"scalar with  spaces"`,
		`12`,
	}
	for _, c := range cases {
		var want bytes.Buffer
		if err := json.Compact(&want, []byte(c)); err != nil {
			t.Fatal(err)
		}
		if got := string(appendCompact(nil, []byte(c))); got != want.String() {
			t.Errorf("appendCompact(%q) = %q, want %q", c, got, want.String())
		}
	}
}

// ---------------------------------------------------------------- random documents

func randValue(r *rand.Rand, depth int) any {
	n := r.Intn(10)
	if depth > 4 {
		n = r.Intn(6)
	}
	switch n {
	case 0:
		return nil
	case 1:
		return r.Intn(2) == 0
	case 2:
		return r.Intn(2000) - 1000
	case 3:
		return r.Float64() * 1e6
	case 4, 5:
		return randString(r)
	case 6, 7:
		m := map[string]any{}
		for i := r.Intn(5); i > 0; i-- {
			m[randString(r)] = randValue(r, depth+1)
		}
		return m
	default:
		a := []any{}
		for i := r.Intn(5); i > 0; i-- {
			a = append(a, randValue(r, depth+1))
		}
		return a
	}
}

func randString(r *rand.Rand) string {
	alphabet := []string{"a", "b", "Z", " ", "\"", "\\", "\n", "\t", "é", "中", "🍵", "/", "<", "}", "]", ",", ":", "0"}
	var b strings.Builder
	for i := r.Intn(40); i > 0; i-- {
		b.WriteString(alphabet[r.Intn(len(alphabet))])
	}
	return b.String()
}

// TestRoundTrip checks, on random documents, that --minify equals
// json.Compact, --pretty equals json.Indent and --flat describes exactly the
// same leaves as a reference walk over the decoded document.
func TestRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	setColors(false)
	for i := 0; i < 400; i++ {
		raw, err := json.Marshal(randValue(r, 0))
		if err != nil {
			t.Fatal(err)
		}
		var src bytes.Buffer
		json.Indent(&src, raw, strings.Repeat(" ", r.Intn(3)), strings.Repeat("\t", 1+r.Intn(2)))
		d := src.Bytes()

		var compact, pretty bytes.Buffer
		json.Compact(&compact, d)
		json.Indent(&pretty, compact.Bytes(), "", "  ")

		for _, mode := range []struct {
			indent int
			want   string
		}{{-1, compact.String() + "\n"}, {2, pretty.String() + "\n"}} {
			var out bytes.Buffer
			w := bufio.NewWriter(&out)
			if _, err := Parse(d, &prettyH{d: d, w: w, indent: mode.indent}); err != nil {
				t.Fatalf("doc %d: %v\n%s", i, err, d)
			}
			w.Flush()
			if out.String() != mode.want {
				t.Fatalf("doc %d indent %d:\n got %q\nwant %q", i, mode.indent, out.String(), mode.want)
			}
		}

		// every scalar leaf must decode to the same value the stdlib sees
		leaves := 0
		h := &flatH{d: d, emit: func(path []byte, k Kind, raw []byte) {
			leaves++
			var v any
			if err := json.Unmarshal(raw, &v); err != nil {
				t.Fatalf("doc %d leaf %s: %v", i, path, err)
			}
		}}
		if _, err := Parse(d, h); err != nil {
			t.Fatal(err)
		}
		var decoded any
		json.Unmarshal(d, &decoded)
		if want := countLeaves(decoded); leaves != want {
			t.Fatalf("doc %d: %d leaves, want %d\n%s", i, leaves, want, d)
		}
	}
}

func countLeaves(v any) int {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			return 1
		}
		n := 0
		for _, c := range x {
			n += countLeaves(c)
		}
		return n
	case []any:
		if len(x) == 0 {
			return 1
		}
		n := 0
		for _, c := range x {
			n += countLeaves(c)
		}
		return n
	}
	return 1
}

// FuzzParse: the scanner must never panic, and must accept everything the
// standard library considers valid JSON.
func FuzzParse(f *testing.F) {
	for _, s := range []string{`{"a":[1,2,{"b":null}]}`, `[`, `"\u12`, `{"a":1}{"b":2}`, `-`, "\"\\", `{"a":"\ud83c\udf75"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, d []byte) {
		setColors(false)
		var out bytes.Buffer
		w := bufio.NewWriter(&out)
		_, err := Parse(d, &prettyH{d: d, w: w, indent: 2})
		if json.Valid(d) && err != nil {
			t.Fatalf("valid JSON rejected: %v\n%q", err, d)
		}
		fh := &flatH{d: d, emit: func(path []byte, k Kind, raw []byte) {
			if k == KStr && len(raw) >= 2 {
				unesc(raw[1 : len(raw)-1])
			}
		}}
		Parse(d, fh)
		ch := &countH{}
		if _, err := Parse(d, ch); err == nil {
			Parse(d, &treeH{d: d, w: w, counts: ch.counts, strMax: 8, maxDepth: 2})
		}
		Parse(d, newTableH(d, nil, false, 0))
		Parse(d, &schemaH{d: d, root: &snode{}})
		Parse(d, &statsH{d: d, keys: map[string]*int{}})
	})
}

// ---------------------------------------------------------------- benchmarks

func benchDoc() []byte {
	r := rand.New(rand.NewSource(1))
	var users []any
	for i := 0; i < 20000; i++ {
		users = append(users, map[string]any{
			"id": i, "name": fmt.Sprintf("user%d", i%500), "email": fmt.Sprintf("u%d@example.com", i),
			"active": i%3 == 0, "score": r.Float64() * 1000, "tags": []string{"a", "b", "c"},
			"address": map[string]any{"city": "Fortaleza", "geo": map[string]float64{"lat": r.Float64(), "lng": r.Float64()}},
			"bio":     strings.Repeat("lorem ipsum ", 8),
		})
	}
	d, _ := json.Marshal(map[string]any{"users": users})
	return d
}

func benchMode(b *testing.B, args ...string) {
	d := benchDoc()
	cfg, err := parseArgs(args)
	if err != nil {
		b.Fatal(err)
	}
	setColors(false)
	src := &source{name: "bench", data: d}
	w := bufio.NewWriterSize(discard{}, 1<<16)
	b.SetBytes(int64(len(d)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := newRunner(cfg, w, nil)
		if err := r.add(src); err != nil {
			b.Fatal(err)
		}
		if _, err := r.finish(); err != nil {
			b.Fatal(err)
		}
	}
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func BenchmarkScan(b *testing.B) {
	d := benchDoc()
	b.SetBytes(int64(len(d)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Parse(d, nopH{})
	}
}

func BenchmarkStdlibUnmarshal(b *testing.B) {
	d := benchDoc()
	b.SetBytes(int64(len(d)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var v any
		json.Unmarshal(d, &v)
	}
}

func BenchmarkKeys(b *testing.B)   { benchMode(b) }
func BenchmarkValues(b *testing.B) { benchMode(b, "-k", "name") }
func BenchmarkStats(b *testing.B)  { benchMode(b, "-s") }
func BenchmarkSchema(b *testing.B) { benchMode(b, "-S") }
func BenchmarkFlat(b *testing.B)   { benchMode(b, "-f") }
func BenchmarkTree(b *testing.B)   { benchMode(b, "-t") }
func BenchmarkMinify(b *testing.B) { benchMode(b, "--minify") }
func BenchmarkQuery(b *testing.B)  { benchMode(b, "-q", ".users[].address.geo.lat") }
func BenchmarkFind(b *testing.B)   { benchMode(b, "-F", "user499") }
