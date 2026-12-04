package main

// Searching modes: path queries (-q), filters (--where) and text / regex
// search (--find, --grep).

import (
	"bufio"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------- query

type qkind uint8

const (
	qKey   qkind = iota // .name  ["name"]
	qIndex              // [3]
	qAny                // .*  []  [*]   (every child: array items and object members)
	qRec                // ..  (any depth)
)

type qseg struct {
	kind qkind
	key  string
	idx  int
}

// parseQuery compiles a jq-like path: .a.b[0].c  .users[].name  ..id  .*.x
func parseQuery(s string) ([]qseg, error) {
	var q []qseg
	i := 0
	bad := func(msg string) ([]qseg, error) {
		return nil, fmt.Errorf("invalid query %q at position %d: %s", s, i+1, msg)
	}
	ident := func() string {
		st := i
		for i < len(s) && s[i] != '.' && s[i] != '[' {
			i++
		}
		return s[st:i]
	}
	if s == "" || s == "." {
		return q, nil
	}
	if s[0] != '.' && s[0] != '[' {
		s = "." + s
	}
	for i < len(s) {
		switch s[i] {
		case '.':
			i++
			if i < len(s) && s[i] == '.' {
				i++
				q = append(q, qseg{kind: qRec})
				if i < len(s) && s[i] == '[' {
					continue
				}
			}
			if i >= len(s) {
				if len(q) > 0 && q[len(q)-1].kind == qRec {
					return q, nil
				}
				return bad("expected a key after '.'")
			}
			if s[i] == '[' {
				continue
			}
			name := ident()
			switch name {
			case "":
				return bad("empty key")
			case "*":
				q = append(q, qseg{kind: qAny})
			default:
				q = append(q, qseg{kind: qKey, key: name})
			}
		case '[':
			i++
			end := strings.IndexByte(s[i:], ']')
			if end < 0 {
				return bad("missing ']'")
			}
			in := s[i : i+end]
			if len(in) >= 2 && (in[0] == '"' || in[0] == '\'') {
				// quoted keys may contain ']' - find the real closing quote
				c := strings.IndexByte(s[i+1:], in[0])
				if c < 0 {
					return bad("unterminated quoted key")
				}
				q = append(q, qseg{kind: qKey, key: s[i+1 : i+1+c]})
				i += c + 2
				if i >= len(s) || s[i] != ']' {
					return bad("missing ']'")
				}
				i++
				continue
			}
			i += end + 1
			switch in {
			case "", "*":
				q = append(q, qseg{kind: qAny})
			default:
				n, err := strconv.Atoi(in)
				if err != nil || n < 0 {
					return bad("index must be a non-negative number, * or a quoted key")
				}
				q = append(q, qseg{kind: qIndex, idx: n})
			}
		default:
			return bad("expected '.' or '['")
		}
	}
	return q, nil
}

func qmatch(q []qseg, s []seg) bool {
	if len(q) == 0 {
		return len(s) == 0
	}
	if q[0].kind == qRec {
		for i := 0; i <= len(s); i++ {
			if qmatch(q[1:], s[i:]) {
				return true
			}
		}
		return false
	}
	if len(s) == 0 {
		return false
	}
	switch q[0].kind {
	case qKey:
		if s[0].key == nil || string(s[0].key) != q[0].key {
			return false
		}
	case qIndex:
		if s[0].key != nil || s[0].idx != q[0].idx {
			return false
		}
	}
	return qmatch(q[1:], s[1:])
}

type queryH struct {
	d      []byte
	w      *bufio.Writer
	p      pathT
	q      []qseg
	where  []pred
	m      []bool
	hits   int
	indent int
	limit  int
	raw    bool
	silent bool             // count only
	on     func(raw []byte) // optional: capture instead of print
}

func (h *queryH) emit(k Kind, raw []byte) {
	for i := range h.where {
		if !h.where[i].ok(raw) {
			return
		}
	}
	h.hits++
	if h.on != nil {
		h.on(raw)
		return
	}
	if h.silent || (h.limit > 0 && h.hits > h.limit) {
		return
	}
	w := h.w
	if h.raw && k < KObj {
		if k == KStr {
			w.Write(unesc(raw[1 : len(raw)-1]))
		} else {
			w.Write(raw)
		}
		w.WriteByte('\n')
		return
	}
	if fancy && !h.raw {
		w.WriteString(P.Path)
		w.Write(h.p.bytes())
		w.WriteString(P.R)
		if k >= KObj && h.indent >= 0 {
			w.WriteByte('\n')
		} else {
			w.WriteString(P.Punct + " = " + P.R)
		}
	}
	Parse(raw, &prettyH{d: raw, w: w, indent: h.indent})
}

func (h *queryH) Begin(k Kind, key []byte, off int) {
	h.p.sel(key)
	h.m = append(h.m, qmatch(h.q, h.p.segs))
	h.p.push(k == KArr)
}

func (h *queryH) End(k Kind, key []byte, off, end, n int) {
	top := len(h.m) - 1
	matched := h.m[top]
	h.m = h.m[:top]
	h.p.pop()
	if matched {
		h.emit(k, h.d[off:end])
	}
}

func (h *queryH) Value(k Kind, key []byte, off, end int) {
	h.p.sel(key)
	if qmatch(h.q, h.p.segs) {
		h.emit(k, h.d[off:end])
	}
	h.p.adv()
}

func modeQuery(cfg *config, src *source, w *bufio.Writer) (string, error) {
	indent := cfg.indent
	if cfg.compact {
		indent = -1
	}
	h := &queryH{d: src.data, w: w, q: cfg.q, where: cfg.where, indent: indent,
		limit: cfg.limit, raw: cfg.raw, silent: cfg.count}
	var recs []*vrec
	if cfg.tally {
		seen := map[string]*vrec{}
		var buf []byte
		h.on = func(raw []byte) {
			if r, ok := seen[string(raw)]; ok {
				r.n++
				return
			}
			r := &vrec{k: KObj, n: 1}
			switch {
			case raw[0] == '"':
				r.k, r.text = KStr, string(unesc(raw[1:len(raw)-1]))
			case raw[0] == '{' || raw[0] == '[':
				buf = appendCompact(buf[:0], raw)
				r.text = string(buf)
			default:
				r.k, r.text = KNum, string(raw)
			}
			seen[string(raw)] = r
			recs = append(recs, r)
		}
	}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	cfg.matched += h.hits
	if cfg.tally {
		if cfg.count { // both flags: how many distinct values
			fmt.Fprintf(w, "%d\n", len(recs))
			return "", nil
		}
		renderTally(cfg, w, recs, false)
		return fmt.Sprintf("%s distinct values · %s matches for %s", commas(int64(len(recs))), commas(int64(h.hits)), cfg.selText()), nil
	}
	if cfg.count {
		fmt.Fprintf(w, "%d\n", h.hits)
		return "", nil
	}
	if _, hidden := clip(h.hits, cfg.limit); hidden > 0 {
		cfg.note("… %s more matches (raise -n to see them)", commas(int64(hidden)))
	}
	return fmt.Sprintf("%s matches for %s", commas(int64(h.hits)), cfg.selText()), nil
}

// selectRaw returns the raw values selected by the query and filters.
func selectRaw(d []byte, q []qseg, where []pred) ([][]byte, error) {
	var out [][]byte
	h := &queryH{d: d, q: q, where: where, on: func(raw []byte) { out = append(out, raw) }}
	_, err := Parse(d, h)
	return out, err
}

// ---------------------------------------------------------------- where

// pred is one --where condition: PATH OP LITERAL, evaluated on each selected
// value. The path is relative to that value.
type pred struct {
	src string
	q   []qseg
	op  string
	lit string
	num float64
	isN bool
	re  *regexp.Regexp
}

var whereOps = []string{"==", "!=", "<=", ">=", "~=", "<", ">", "="}

func parseWhere(s string) (pred, error) {
	p := pred{src: s}
	at, op := -1, ""
	for i := 0; i < len(s) && at < 0; i++ {
		for _, o := range whereOps {
			if strings.HasPrefix(s[i:], o) {
				at, op = i, o
				break
			}
		}
	}
	if at <= 0 {
		return p, fmt.Errorf("invalid --where %q: expected PATH OP VALUE, with OP one of == != < <= > >= ~=", s)
	}
	q, err := parseQuery(strings.TrimSpace(s[:at]))
	if err != nil {
		return p, err
	}
	lit := strings.TrimSpace(s[at+len(op):])
	if n := len(lit); n >= 2 {
		if c := lit[0]; (c == '"' || c == '\'' || (c == '/' && op == "~=")) && lit[n-1] == c {
			lit = lit[1 : n-1]
		}
	}
	if op == "=" {
		op = "=="
	}
	p.q, p.op, p.lit = q, op, lit
	if f, err := strconv.ParseFloat(lit, 64); err == nil {
		p.num, p.isN = f, true
	}
	if op == "~=" {
		if p.re, err = regexp.Compile(lit); err != nil {
			return p, fmt.Errorf("invalid --where regex: %v", err)
		}
	}
	return p, nil
}

// ok reports whether the item satisfies the condition. A comparison holds
// when any value at PATH satisfies it; != holds when none equals the literal.
func (p *pred) ok(item []byte) bool {
	vals, _ := selectRaw(item, p.q, nil)
	if p.op == "!=" {
		for _, v := range vals {
			if p.cmp(v, "==") {
				return false
			}
		}
		return true
	}
	for _, v := range vals {
		if p.cmp(v, p.op) {
			return true
		}
	}
	return false
}

func (p *pred) cmp(raw []byte, op string) bool {
	if len(raw) == 0 {
		return false
	}
	text := string(raw)
	isStr := raw[0] == '"'
	if isStr {
		text = string(unesc(raw[1 : len(raw)-1]))
	}
	if op == "~=" {
		return p.re.MatchString(text)
	}
	if p.isN && !isStr {
		if f, err := strconv.ParseFloat(text, 64); err == nil {
			switch op {
			case "==":
				return f == p.num
			case "<":
				return f < p.num
			case "<=":
				return f <= p.num
			case ">":
				return f > p.num
			case ">=":
				return f >= p.num
			}
		}
	}
	switch op {
	case "==":
		return text == p.lit
	case "<":
		return text < p.lit
	case "<=":
		return text <= p.lit
	case ">":
		return text > p.lit
	case ">=":
		return text >= p.lit
	}
	return false
}

// ---------------------------------------------------------------- find

type findH struct {
	d     []byte
	w     *bufio.Writer
	p     pathT
	re    *regexp.Regexp
	hits  int
	limit int
	quiet bool // count only
	memo  map[string]bool
	lit   []byte // lower-case ASCII literal for the --find fast path
}

// containsFold reports whether b contains the lower-case ASCII pattern p,
// ignoring ASCII case. It avoids the regex engine for plain text searches.
func containsFold(b, p []byte) bool {
	n := len(p)
	if n == 0 {
		return true
	}
	c0, u0 := p[0], p[0]
	if c0 >= 'a' && c0 <= 'z' {
		u0 = c0 - 32
	}
	for i := 0; i+n <= len(b); i++ {
		if x := b[i]; x != c0 && x != u0 {
			continue
		}
		j := 1
		for ; j < n; j++ {
			y := b[i+j]
			if y >= 'A' && y <= 'Z' {
				y += 32
			}
			if y != p[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

// keyHit reports whether a member name matches; results are memoised since
// documents repeat the same few keys millions of times.
func (h *findH) keyHit(key []byte) bool {
	if key == nil {
		return false
	}
	if v, ok := h.memo[string(key)]; ok {
		return v
	}
	v := h.re.Match(key)
	h.memo[string(key)] = v
	return v
}

func (h *findH) hl(text []byte, base string) {
	w := h.w
	if !fancy {
		w.Write(text)
		return
	}
	last := 0
	for _, l := range h.re.FindAllIndex(text, 16) {
		if l[1] == l[0] {
			continue
		}
		w.WriteString(base)
		w.Write(text[last:l[0]])
		w.WriteString(P.Hit)
		w.Write(text[l[0]:l[1]])
		w.WriteString(P.R)
		last = l[1]
	}
	w.WriteString(base)
	w.Write(text[last:])
	w.WriteString(P.R)
}

// hit counts a match and reports whether it should be printed.
func (h *findH) hit() bool {
	h.hits++
	return !h.quiet && (h.limit <= 0 || h.hits <= h.limit)
}

func (h *findH) Begin(k Kind, key []byte, off int) {
	h.p.sel(key)
	if h.keyHit(key) && h.hit() {
		h.hl(h.p.bytes(), P.Path)
		if k == KObj {
			h.w.WriteString(P.Punct + " = {…}" + P.R + "\n")
		} else {
			h.w.WriteString(P.Punct + " = […]" + P.R + "\n")
		}
	}
	h.p.push(k == KArr)
}

func (h *findH) End(k Kind, key []byte, off, end, n int) { h.p.pop() }

func (h *findH) Value(k Kind, key []byte, off, end int) {
	h.p.sel(key)
	raw := h.d[off:end]
	body := raw
	if k == KStr {
		body = raw[1 : len(raw)-1]
	}
	keyHit := h.keyHit(key)
	var valHit bool
	if h.lit != nil {
		valHit = containsFold(body, h.lit)
	} else {
		valHit = h.re.Match(body)
	}
	if (keyHit || valHit) && h.hit() {
		w := h.w
		if keyHit {
			h.hl(h.p.bytes(), P.Path)
		} else {
			w.WriteString(P.Path)
			w.Write(h.p.bytes())
			w.WriteString(P.R)
		}
		w.WriteString(P.Punct + " = " + P.R)
		if k == KStr {
			w.WriteString(P.Str + `"`)
			h.hl(body, P.Str)
			w.WriteString(P.Str + `"` + P.R)
		} else {
			h.hl(body, kindColor(k))
		}
		w.WriteByte('\n')
	}
	h.p.adv()
}

func modeFind(cfg *config, src *source, w *bufio.Writer) (string, error) {
	h := &findH{d: src.data, w: w, re: cfg.re, memo: make(map[string]bool, 64), lit: cfg.literal,
		limit: cfg.limit, quiet: cfg.count}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	cfg.matched += h.hits
	if cfg.count {
		fmt.Fprintf(w, "%d\n", h.hits)
		return "", nil
	}
	if _, hidden := clip(h.hits, cfg.limit); hidden > 0 {
		cfg.note("… %s more matches (raise -n to see them)", commas(int64(hidden)))
	}
	return fmt.Sprintf("%s matches for %q", commas(int64(h.hits)), cfg.pattern), nil
}
