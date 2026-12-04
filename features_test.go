package main

// End-to-end tests for the 2.1 features: counting, tallies, limits, filters,
// folder input, merging, aligned array diffs and transparent decoding.

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkdirFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// ---------------------------------------------------------------- count and tally

func TestCount(t *testing.T) {
	// --count always prints a single number and nothing else
	for _, c := range []struct {
		want string
		args []string
	}{
		{"31", []string{sample, "--count"}},                                  // unique keys
		{"6", []string{sample, "-k", "name", "--count"}},                     // unique values
		{"4", []string{sample, "-q", ".users[]", "--count"}},                 // matches
		{"1", []string{sample, "-q", ".users", "--count"}},                   // the array itself is one value
		{"0", []string{sample, "-q", ".nope", "--count"}},                    // nothing is not an error
		{"6", []string{sample, "-F", "ana", "--count"}},                      // search hits
		{"4", []string{sample, "-q", ".users", "-T", "--count"}},             // rows
		{"3", []string{sample, "-q", ".users[].name", "--tally", "--count"}}, // distinct values
	} {
		r := ja(t, "", c.args...)
		eq(t, r.out, c.want+"\n")
		eq(t, r.rc, 0)
		eq(t, r.err, "")
	}
	eq(t, ja(t, `{"a":[1,2,{"b":null}],"c":{}}`, "-f", "--count").out, "4\n")
	eq(t, ja(t, `{"a":[1,2,{"b":null}],"c":{}}`, "-S", "--count").out, "5\n")
	// counting is exact even when one value spans many lines
	if n := len(lines(ja(t, "", sample, "-q", ".users").out)); n <= 1 {
		t.Fatalf("expected a multi-line value, got %d lines", n)
	}
}

func TestTally(t *testing.T) {
	eq(t, lines(ja(t, "", sample, "-q", ".users[].name", "--tally").out), []string{"Ana\t2", "Bruno\t1", "Carla\t1"})
	eq(t, lines(ja(t, "", sample, "-q", ".users[].active", "--tally", "--sort", "count").out), []string{"true\t3", "false\t1"})
	eq(t, lines(ja(t, "", sample, "-q", ".users[].name", "--tally", "--sort", "name", "-n", "2", "--quiet").out), []string{"Ana\t2", "Bruno\t1"})
	// -k tallies at any depth, and labels the key when there are several
	eq(t, lines(ja(t, "", sample, "-k", "active", "--tally").out), []string{"true\t3", "false\t1"})
	eq(t, lines(ja(t, "", sample, "-k", "w", "h", "--tally").out), []string{"w\t10\t1", "h\t20\t1", "w\t8\t1", "h\t15\t1"})
	// containers are tallied as compact JSON
	eq(t, lines(ja(t, `[{"a":[1]},{"a":[1]},{"a":[]}]`, "-q", ".[].a", "--tally").out), []string{"[1]\t2", "[]\t1"})
	// the key list
	eq(t, lines(ja(t, "", sample, "--tally", "--sort", "count", "-n", "2", "--quiet").out), []string{"name\t7", "id\t4"})
	// the difference between -k (any depth) and a path (exact position)
	doc := `[{"type":"A","dep":{"type":"X"}},{"type":"A"},{"type":"B"}]`
	eq(t, lines(ja(t, doc, "-q", ".[].type", "--tally").out), []string{"A\t2", "B\t1"})
	eq(t, lines(ja(t, doc, "-k", "type", "--tally").out), []string{"A\t2", "X\t1", "B\t1"})
	eq(t, ja(t, "", sample, "-t", "--tally").rc, 2)
}

func TestLimitEverywhere(t *testing.T) {
	r := ja(t, "", sample, "-n", "2")
	eq(t, lines(r.out), []string{"store", "open"})
	eq(t, r.err, "… 29 more keys (raise -n to see them)\n")
	eq(t, ja(t, "", sample, "-n", "2", "--quiet").err, "")

	r = ja(t, "", sample, "-k", "name", "-n", "2")
	eq(t, lines(r.out), []string{"Ana", "Bruno"})
	eq(t, r.err, "… 4 more values (raise -n to see them)\n")

	r = ja(t, `[1,2,3]`, "-q", ".[]", "-n", "1")
	eq(t, r.out, "1\n")
	eq(t, r.err, "… 2 more matches (raise -n to see them)\n")

	r = ja(t, "", sample, "-F", "ana", "-n", "1")
	eq(t, lines(r.out), []string{`.users[0].name = "Ana"`})
	eq(t, r.err, "… 5 more matches (raise -n to see them)\n")

	r = ja(t, `{"a":1,"b":2,"c":3}`, "-f", "-n", "2")
	eq(t, lines(r.out), []string{".a = 1", ".b = 2"})
	eq(t, r.err, "… 1 more leaves (raise -n to see them)\n")

	r = ja(t, `{"a":1,"b":2,"c":3}`, "-S", "-n", "2")
	eq(t, lines(r.out), []string{".\tobject\t1", ".a\tnumber\t1"})
	eq(t, r.err, "… 2 more paths (raise -n to see them)\n")

	// no limit, no note
	eq(t, ja(t, `[1,2,3]`, "-q", ".[]").err, "")
}

func TestRawAndCompact(t *testing.T) {
	doc := `["a\"b\nc", 7, true, null, {"k": "v"}]`
	eq(t, ja(t, doc, "-q", ".[0]").out, "\"a\\\"b\\nc\"\n")
	eq(t, ja(t, doc, "-q", ".[0]", "--raw").out, "a\"b\nc\n")
	eq(t, lines(ja(t, `[7,true,null,"x"]`, "-q", ".[]", "-r").out), []string{"7", "true", "null", "x"})
	// containers stay JSON under --raw
	eq(t, ja(t, doc, "-q", ".[4]", "--raw", "--compact").out, "{\"k\":\"v\"}\n")
	// --compact / --jsonl: one value per line
	eq(t, lines(ja(t, `[{"a": 1, "b": [1, 2]}, {"a": 2}]`, "-q", ".[]", "--jsonl").out), []string{`{"a":1,"b":[1,2]}`, `{"a":2}`})
}

// ---------------------------------------------------------------- where

func TestWhere(t *testing.T) {
	count := func(args ...string) string {
		t.Helper()
		r := ja(t, "", append([]string{sample, "-q", ".users[]", "--count"}, args...)...)
		eq(t, r.rc, 0)
		return strings.TrimSpace(r.out)
	}
	eq(t, count("-w", "active==true"), "3")
	eq(t, count("-w", "active=false"), "1") // a single = works too
	eq(t, count("-w", "id>2"), "2")
	eq(t, count("-w", "id>=2"), "3")
	eq(t, count("-w", "id<2"), "1")
	eq(t, count("-w", "id<=2"), "2")
	eq(t, count("-w", "id==2"), "1")
	eq(t, count("-w", "id!=2"), "3")
	eq(t, count("-w", `name=="Ana"`), "2")
	eq(t, count("-w", "name == 'Ana'"), "2")
	eq(t, count("-w", "name~=^[AB]"), "3")
	eq(t, count("-w", "name~=/a$/"), "3")
	eq(t, count("-w", "name>=B"), "2")       // text comparison
	eq(t, count("-w", "email==null"), "1")   // literals: null, true, false
	eq(t, count("-w", "nickname==bru"), "1") // a field only some items have
	eq(t, count("-w", "nickname!=bru"), "3") // != also holds when the field is missing
	eq(t, count("-w", "roles[]==dev"), "2")  // any item of a nested array
	eq(t, count("-w", "roles[]!=dev"), "2")  // none of them
	eq(t, count("-w", "url~=ana"), "2")
	eq(t, count("-w", "active==true", "-w", "id>=3"), "2") // repeated = AND

	// --where alone filters the items of the root array
	eq(t, lines(ja(t, `[{"p":1},{"p":20},{"p":"20"}]`, "-w", "p>15", "--compact").out), []string{`{"p":20}`, `{"p":"20"}`})
	// nested path on the left side
	eq(t, lines(ja(t, "", sample, "-q", ".products[]", "-w", "dims.w>=10", "-k", "sku").out), []string{"A-100"})
	// it narrows every mode built on a selection
	eq(t, lines(ja(t, "", sample, "-q", ".users[]", "-w", "active==true", "--csv", "-k", "id", "name").out), []string{"id,name", "1,Ana", "3,Carla", "4,Ana"})
	eq(t, lines(ja(t, "", sample, "-q", ".users[]", "-w", "id>1", "-k", "name", "--tally").out), []string{"Bruno\t1", "Carla\t1", "Ana\t1"})

	for _, bad := range []string{"nonsense", "==x", "a~=(", "a[==1"} {
		if r := ja(t, "", sample, "-w", bad); r.rc != 2 {
			t.Errorf("--where %q: rc=%d err=%q", bad, r.rc, r.err)
		}
	}
}

func TestSelectionScopesOtherModes(t *testing.T) {
	// -q narrows what keys, values, schema, stats and tree look at
	eq(t, lines(ja(t, "", sample, "-q", ".users[]", "-k", "name").out), []string{"Ana", "Bruno", "Carla"})
	eq(t, lines(ja(t, "", sample, "-q", ".products[]", "-S").out), []string{
		".\tobject\t3", ".sku\tstring\t3", ".name\tstring\t3", ".price\tnumber\t3", ".stock\tnumber\t3",
		".dims\tobject|null\t3", ".dims.w\tnumber\t2", ".dims.h\tnumber\t2",
	})
	eq(t, lines(ja(t, "", sample, "-q", ".address.geo", "-t").out), []string{"◆ {2}", "├─ lat: -3.7319", "└─ lng: -38.5267"})
	if out := ja(t, "", sample, "-q", ".users[]", "-s").out; !strings.Contains(out, "Documents        4") {
		t.Errorf("stats over a selection:\n%s", out)
	}
	eq(t, ja(t, "", sample, "-q", ".products[]", "--gen", "ts").out,
		"export interface Root {\n  sku: string;\n  name: string;\n  price: number;\n  stock: number;\n  dims: Dims | null;\n}\n\nexport interface Dims {\n  w: number;\n  h: number;\n}\n")
}

func TestAnyChildWorksOnObjects(t *testing.T) {
	doc := `{"versions":{"1.0":{"v":1},"2.0":{"v":2}},"list":[{"v":3}]}`
	eq(t, lines(ja(t, doc, "-q", ".versions[].v").out), []string{"1", "2"}) // like jq
	eq(t, lines(ja(t, doc, "-q", ".versions.*.v").out), []string{"1", "2"})
	eq(t, lines(ja(t, doc, "-q", ".list[*].v").out), []string{"3"})
	eq(t, lines(ja(t, doc, "-q", `.versions["2.0"].v`).out), []string{"2"})
	// * is exactly one level, never recursive
	deep := `{"r":{"a":{"m":1,"r":{"b":{"m":2}}},"c":{"m":3}}}`
	eq(t, lines(ja(t, deep, "-q", ".r.*.m").out), []string{"1", "3"})
	eq(t, lines(ja(t, deep, "-q", "..m").out), []string{"1", "2", "3"})
}

// ---------------------------------------------------------------- schema options

func TestSchemaDepthAndJSON(t *testing.T) {
	doc := `{"a":{"b":{"c":1}},"d":[{"e":1},{"e":"x","f":null}]}`
	eq(t, lines(ja(t, doc, "-S", "-D", "1").out), []string{".\tobject\t1", ".a\tobject\t1", ".d\tarray\t1"})
	eq(t, lines(ja(t, doc, "-S", "-D", "2").out), []string{".\tobject\t1", ".a\tobject\t1", ".a.b\tobject\t1", ".d\tarray\t1", ".d[]\tobject\t2"})
	if full := lines(ja(t, doc, "-S").out); len(full) != 8 {
		t.Errorf("full schema has %d lines", len(full))
	}

	var rows []struct {
		Path     string
		Types    []string
		Count    int
		Optional bool
	}
	r := ja(t, doc, "-S", "--json")
	if err := json.Unmarshal([]byte(r.out), &rows); err != nil {
		t.Fatalf("--json is not JSON: %v\n%s", err, r.out)
	}
	byPath := map[string]int{}
	for i, row := range rows {
		byPath[row.Path] = i
	}
	e, f := rows[byPath[".d[].e"]], rows[byPath[".d[].f"]]
	eq(t, e.Types, []string{"string", "number"}) // every type seen, not just one
	eq(t, e.Count, 2)
	eq(t, e.Optional, false)
	eq(t, f.Types, []string{"null"})
	eq(t, f.Optional, true)
	eq(t, len(rows), 8)
	eq(t, ja(t, doc, "--json").rc, 2) // only with --schema
}

// ---------------------------------------------------------------- diff

func TestDiffAlignsScalarArrays(t *testing.T) {
	a := tmpFile(t, "a.json", `{"e":["A","B","C"],"t":[1,2,3],"o":[{"x":1},{"x":2}],"g":["P","Q","R"]}`)
	b := tmpFile(t, "b.json", `{"e":["A","X","B","C"],"t":[1,9,3],"o":[{"x":2},{"x":1}],"g":["P","R"]}`)
	r := ja(t, "", a, "-d", b)
	eq(t, lines(r.out), []string{
		`+ .e[1] = "X"`,     // inserted in the middle: one addition, nothing "changed"
		`~ .t[1] = 2 → 9`,   // same length: replaced in place
		`~ .o[0].x = 1 → 2`, // arrays of objects are compared by position
		`~ .o[1].x = 2 → 1`,
		`- .g[1] = "Q"`, // removed from the middle
	})
	eq(t, r.rc, 0)
	eq(t, ja(t, "", a, "-d", b, "--brief").out, "3 changed · 1 added · 1 removed · 7 unchanged\n")
	eq(t, ja(t, "", a, "-d", a, "--brief").out, "0 changed · 0 added · 0 removed · 11 unchanged\n")

	// --exit-code
	eq(t, ja(t, "", a, "-d", b, "--exit-code").rc, 1)
	eq(t, ja(t, "", a, "-d", a, "--exit-code").rc, 0)

	// root arrays, appends, total replacement, empty arrays
	x := tmpFile(t, "x.json", `["A","B"]`)
	y := tmpFile(t, "y.json", `["B","C","D"]`)
	eq(t, lines(ja(t, "", x, "-d", y).out), []string{`- .[0] = "A"`, `+ .[1] = "C"`, `+ .[2] = "D"`})
	e1 := tmpFile(t, "e1.json", `{"a":[],"b":[1]}`)
	e2 := tmpFile(t, "e2.json", `{"a":[1],"b":[]}`)
	eq(t, lines(ja(t, "", e1, "-d", e2).out), []string{`- .a = []`, `- .b[0] = 1`, `+ .a[0] = 1`, `+ .b = []`})
}

func TestDiffLargeArraysFallBackToPositions(t *testing.T) {
	var a, b []int
	for i := 0; i < 2100; i++ {
		a = append(a, i)
		b = append(b, i)
	}
	b[5] = -1
	ja1, _ := json.Marshal(a)
	jb1, _ := json.Marshal(b)
	r := ja(t, "", tmpFile(t, "a.json", string(ja1)), "-d", tmpFile(t, "b.json", string(jb1)))
	eq(t, lines(r.out), []string{"~ .[5] = 5 → -1"})
}

func TestExitCodeForSearches(t *testing.T) {
	eq(t, ja(t, "", sample, "-q", ".nope", "--exit-code").rc, 1)
	eq(t, ja(t, "", sample, "-q", ".store", "--exit-code").rc, 0)
	eq(t, ja(t, "", sample, "-F", "zzzz", "--exit-code").rc, 1)
	eq(t, ja(t, "", sample, "-F", "ana", "--exit-code").rc, 0)
	eq(t, ja(t, "", sample, "-q", ".nope").rc, 0) // without the flag, no match is fine
}

// ---------------------------------------------------------------- folders and merging

func testFolder(t *testing.T) string {
	return mkdirFiles(t, map[string]string{
		"a.json":            `{"url":"u1","n":1}`,
		"b.json":            `{"url":"u2","items":[{"id":1,"tag":"x"}]}`,
		"c.jsonl":           "{\"url\":\"u1\"}\n{\"url\":\"u4\"}\n",
		"notes.txt":         "not json",
		"_url_cache.json":   `[{"url":"from-cache"}]`,
		"sub/d.json":        `{"url":"u3"}`,
		"sub/deep/e.ndjson": `{"url":"u5"}`,
	})
}

func TestFolderInput(t *testing.T) {
	dir := testFolder(t)
	// a folder means: every JSON file in it, sorted by name
	r := ja(t, "", dir, "-k", "url")
	eq(t, lines(r.out), []string{"u1", "u2", "u1", "u4"})
	eq(t, lines(r.err), []string{
		"Input: " + filepath.Join(dir, "a.json"), "Input: " + filepath.Join(dir, "b.json"), "Input: " + filepath.Join(dir, "c.jsonl"),
	})
	eq(t, r.rc, 0)
	// -R descends into subfolders
	eq(t, lines(ja(t, "", dir, "-k", "url", "-R", "--quiet").out), []string{"u1", "u2", "u1", "u4", "u3", "u5"})
	// a folder can also come from a stdin list, mixed with files
	eq(t, lines(ja(t, filepath.Join(dir, "sub")+"\n"+filepath.Join(dir, "a.json")+"\n", "-p", "-k", "url", "--quiet").out), []string{"u3", "u1"})
	// cache files are skipped by folder scans but can still be named
	eq(t, lines(ja(t, "", filepath.Join(dir, "_url_cache.json"), "-k", "url").out), []string{"from-cache"})

	empty := t.TempDir()
	r = ja(t, "", empty)
	eq(t, r.rc, 1)
	if !strings.Contains(r.err, "no JSON files in this folder (use -R to include subfolders)") {
		t.Errorf("stderr = %q", r.err)
	}
}

func TestMerge(t *testing.T) {
	dir := testFolder(t)
	// values: one de-duplicated list for the whole folder
	r := ja(t, "", dir, "-k", "url", "-m")
	eq(t, lines(r.out), []string{"u1", "u2", "u4"})
	eq(t, r.err, "")
	eq(t, lines(ja(t, "", dir, "-k", "url", "-m", "-R").out), []string{"u1", "u2", "u4", "u3", "u5"})
	eq(t, lines(ja(t, "", dir, "-k", "url", "-m", "--tally", "--sort", "count").out), []string{"u1\t2", "u2\t1", "u4\t1"})
	eq(t, ja(t, "", dir, "-k", "url", "-m", "-R", "--count").out, "5\n")
	// keys
	eq(t, lines(ja(t, "", dir, "-m").out), []string{"url", "n", "items", "id", "tag"})
	eq(t, lines(ja(t, "", dir, "-m", "--tally", "-n", "1", "--quiet").out), []string{"url\t4"})
	// one table for all inputs
	eq(t, lines(ja(t, "", dir, "-m", "--csv", "-k", "url").out), []string{"url", "u1", "u2", "u1", "u4"})
	// one schema: optional fields are judged across files
	eq(t, lines(ja(t, "", dir, "-m", "-S", "-D", "1").out), []string{".\tobject\t4", ".url\tstring\t4", ".n?\tnumber\t1", ".items?\tarray\t1"})
	// one dashboard
	out := ja(t, "", dir, "-m", "-s").out
	for _, want := range []string{"Files            3", "Documents        4", "Unique keys      5  (8 occurrences)"} {
		if !strings.Contains(out, want) {
			t.Errorf("merged stats missing %q:\n%s", want, out)
		}
	}
	// types from every file
	if ts := ja(t, "", dir, "-m", "--gen", "ts").out; !strings.Contains(ts, "n?: number;") || !strings.Contains(ts, "items?: Item[];") {
		t.Errorf("merged codegen:\n%s", ts)
	}
	// -q applies to each input before merging
	eq(t, lines(ja(t, "", dir, "-m", "-q", ".items[]", "-k", "tag").out), []string{"x"})
	// a single input: -m changes nothing
	eq(t, ja(t, "", sample, "-m").out, ja(t, "", sample).out)
}

func TestMergeSkipsBrokenInputs(t *testing.T) {
	dir := mkdirFiles(t, map[string]string{
		"a.json": `{"url":"u1"}`,
		"b.json": `{"url":"partial","more":`, // truncated
		"c.json": `{"url":"u2"}`,
	})
	r := ja(t, "", dir, "-k", "url", "-m")
	eq(t, lines(r.out), []string{"u1", "u2"}) // nothing from the broken file leaks in
	eq(t, r.rc, 1)
	if !strings.Contains(r.err, "b.json:1:25: unexpected end of input") || !strings.Contains(r.err, "3 inputs: 2 ok · 1 failed ("+filepath.Join(dir, "b.json")+")") {
		t.Errorf("stderr = %q", r.err)
	}
	// without --merge the verdict line is there too
	r = ja(t, "", dir, "--quiet")
	eq(t, lines(r.out), []string{"url", "url"})
	eq(t, r.rc, 1)
	r = ja(t, "", dir)
	if !strings.HasSuffix(r.err, "3 inputs: 2 ok · 1 failed ("+filepath.Join(dir, "b.json")+")\n") {
		t.Errorf("stderr = %q", r.err)
	}
}

func TestManyInputsKeepOrder(t *testing.T) {
	files := map[string]string{}
	var want []string
	for i := 0; i < 60; i++ {
		files[fmt.Sprintf("f%03d.json", i)] = fmt.Sprintf(`{"v":"v%03d"}`, i)
		want = append(want, fmt.Sprintf("v%03d", i))
	}
	dir := mkdirFiles(t, files)
	for _, jobs := range []string{"1", "2", "16"} {
		eq(t, lines(ja(t, "", dir, "-k", "v", "--quiet", "-j", jobs).out), want)
		eq(t, lines(ja(t, "", dir, "-k", "v", "-m", "-j", jobs).out), want)
	}
}

// ---------------------------------------------------------------- decoding

func TestGzipAndUTF16(t *testing.T) {
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write([]byte(`{"zipped":{"ok":true}}`))
	zw.Close()
	dir := mkdirFiles(t, map[string]string{"data.json.gz": gz.String()})
	eq(t, lines(ja(t, "", filepath.Join(dir, "data.json.gz")).out), []string{"zipped", "ok"})
	eq(t, lines(ja(t, "", dir).out), []string{"zipped", "ok"}) // picked up by folder scans
	eq(t, lines(ja(t, gz.String(), "-p").out), []string{"zipped", "ok"})

	// what Windows PowerShell 5 writes with ">"
	utf16le := []byte{0xFF, 0xFE}
	for _, r := range `{"café":"é🍵"}` {
		for _, u := range encodeUTF16(r) {
			utf16le = append(utf16le, byte(u), byte(u>>8))
		}
	}
	p := tmpFile(t, "ps.json", string(utf16le))
	eq(t, ja(t, "", p, "-k", "café").out, "é🍵\n")
	utf16be := []byte{0xFE, 0xFF, 0, '[', 0, '1', 0, ']'}
	eq(t, ja(t, "", tmpFile(t, "be.json", string(utf16be)), "--minify").out, "[1]\n")

	bad := tmpFile(t, "bad.gz", "\x1f\x8b\x08 not really gzip")
	if r := ja(t, "", bad); r.rc != 1 || !strings.Contains(r.err, "gzip:") {
		t.Errorf("rc=%d err=%q", r.rc, r.err)
	}
}

func encodeUTF16(r rune) []uint16 {
	if r < 0x10000 {
		return []uint16{uint16(r)}
	}
	r -= 0x10000
	return []uint16{0xD800 + uint16(r>>10), 0xDC00 + uint16(r&0x3FF)}
}

func TestFormatHints(t *testing.T) {
	for content, want := range map[string]string{
		"PK\x03\x04rest":       "ZIP archive",
		"\x28\xb5\x2f\xfdrest": "Zstandard",
		"BZh91AY":              "bzip2",
		"  <html></html>":      "HTML or XML",
	} {
		r := ja(t, "", tmpFile(t, "x.json", content))
		if r.rc != 1 || !strings.Contains(r.err, "hint: this looks like") || !strings.Contains(r.err, want) {
			t.Errorf("%q: rc=%d err=%q", content, r.rc, r.err)
		}
	}
	// ordinary syntax errors get no hint
	if r := ja(t, "", tmpFile(t, "y.json", `{"a":}`)); strings.Contains(r.err, "hint:") {
		t.Errorf("unexpected hint: %q", r.err)
	}
}

func TestParseArgsNewFlags(t *testing.T) {
	c, err := parseArgs([]string{"d", "-R", "-m", "-w", "a>1", "--where=b==x", "--count", "-r", "--jsonl", "--brief", "--exit-code"})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, []bool{c.recursive, c.merge, c.count, c.raw, c.compact, c.brief, c.exitCode}, []bool{true, true, true, true, true, true, true})
	eq(t, c.query, ".[]") // --where alone selects the items of the root array
	eq(t, c.mode, "query")
	eq(t, len(c.where), 2)
	eq(t, c.selText(), ".[] where a>1 where b==x")
	c, _ = parseArgs([]string{"d", "-q", ".x[]", "-k", "id"})
	eq(t, c.mode, "values") // -k over a selection
	if !strings.Contains(helpText(), "PATH SYNTAX") {
		t.Error("help should document the path syntax")
	}
}
