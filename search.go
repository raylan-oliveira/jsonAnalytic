package main

// Searching modes: path queries (-q) and text / regex search (--find, --grep).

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
	qKey    qkind = iota // .name  ["name"]
	qIndex               // [3]
	qAnyIdx              // [] [*]
	qAny                 // .*
	qRec                 // ..  (any depth)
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
				q = append(q, qseg{kind: qAnyIdx})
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
	case qAnyIdx:
		if s[0].key != nil {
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
	m      []bool
	hits   int
	indent int
	on     func(raw []byte) // optional: capture instead of print
}

func (h *queryH) emit(k Kind, raw []byte) {
	h.hits++
	if h.on != nil {
		h.on(raw)
		return
	}
	w := h.w
	if fancy {
		w.WriteString(P.Path)
		w.Write(h.p.bytes())
		w.WriteString(P.R)
		if k >= KObj {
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

func modeQuery(cfg *config, src *source, w *bufio.Writer, _ *cacheBuf) (string, error) {
	h := &queryH{d: src.data, w: w, q: cfg.q, indent: cfg.indent}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s matches for %s", commas(int64(h.hits)), cfg.query), nil
}

// selectRaw returns the raw values selected by the query (used by --table).
func selectRaw(d []byte, q []qseg) ([][]byte, error) {
	var out [][]byte
	h := &queryH{d: d, q: q, on: func(raw []byte) { out = append(out, raw) }}
	_, err := Parse(d, h)
	return out, err
}

// ---------------------------------------------------------------- find

type findH struct {
	d    []byte
	w    *bufio.Writer
	p    pathT
	re   *regexp.Regexp
	hits int
	memo map[string]bool
	lit  []byte // lower-case ASCII literal for the --find fast path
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

func (h *findH) Begin(k Kind, key []byte, off int) {
	h.p.sel(key)
	if h.keyHit(key) {
		h.hits++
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
	if keyHit || valHit {
		h.hits++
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

func modeFind(cfg *config, src *source, w *bufio.Writer, _ *cacheBuf) (string, error) {
	h := &findH{d: src.data, w: w, re: cfg.re, memo: make(map[string]bool, 64), lit: cfg.literal}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s matches for %q", commas(int64(h.hits)), cfg.pattern), nil
}
