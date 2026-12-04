package main

// Default modes, inherited from the original jsonAnalytic:
//   keys   - list every unique key
//   values - list the unique values of the chosen keys (-k)
// plus the "cache" file that stores every key/value pair seen.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

// ---------------------------------------------------------------- cache

// cacheBuf accumulates {"key":value} pairs. A nil *cacheBuf is a no-op.
type cacheBuf struct {
	buf []byte
	n   int
}

func (c *cacheBuf) add(key, raw []byte) {
	if c == nil {
		return
	}
	if c.n > 0 {
		c.buf = append(c.buf, ',', '\n')
	}
	c.buf = append(c.buf, `    {"`...)
	c.buf = append(c.buf, key...)
	c.buf = append(c.buf, '"', ':')
	c.buf = appendCompact(c.buf, raw)
	c.buf = append(c.buf, '}')
	c.n++
}

func (c *cacheBuf) bytes() []byte {
	out := make([]byte, 0, len(c.buf)+8)
	out = append(out, '[', '\n')
	out = append(out, c.buf...)
	if c.n > 0 {
		out = append(out, '\n')
	}
	return append(out, ']', '\n')
}

// cacheFileName reproduces the naming rules of the original tool.
func cacheFileName(cfg *config, srcs []*source) string {
	name := "_file"
	switch {
	case len(cfg.keys) > 0:
		name = "_" + strings.Join(cfg.keys, "_")
	case len(srcs) == 1 && srcs[0].stdin, len(srcs) > 1 && cfg.fromStdin:
		name = "_stdin"
	case len(srcs) >= 1 && srcs[0].url:
		name = "_" + hostOf(srcs[0].name)
	case len(srcs) >= 1:
		name = "_" + strings.TrimSuffix(srcs[0].name, ".json")
	}
	name = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 50 {
		name = string(r[:50])
	}
	return name + "_cache.json"
}

func writeCache(ew io.Writer, cfg *config, cb *cacheBuf, srcs []*source) {
	name := cacheFileName(cfg, srcs)
	if _, err := os.Stat(name); err == nil {
		fmt.Fprintf(ew, "%s[%s] exist... Not created!%s\n", P.Warn, name, P.R)
		return
	}
	if err := os.WriteFile(name, cb.bytes(), 0o644); err != nil {
		fmt.Fprintf(ew, "%scache: %v%s\n", P.Bad, err, P.R)
		return
	}
	fmt.Fprintf(ew, "%s[%s] create!%s %s(%s pairs)%s\n", P.Good, name, P.R, P.D, commas(int64(cb.n)), P.R)
}

// ---------------------------------------------------------------- keys

type keyInfo struct {
	name   string
	count  int
	types  uint8
	sample []byte
	sk     Kind
}

type keysH struct {
	d     []byte
	m     map[string]*keyInfo
	list  []*keyInfo
	cache *cacheBuf
}

func (h *keysH) note(k Kind, key []byte) *keyInfo {
	ki := h.m[string(key)]
	if ki == nil {
		name := string(unesc(key))
		ki = &keyInfo{name: name}
		h.m[string(key)] = ki
		h.list = append(h.list, ki)
	}
	ki.count++
	ki.types |= 1 << k
	return ki
}

func (h *keysH) Begin(k Kind, key []byte, off int) {
	if key != nil {
		h.note(k, key)
	}
}

func (h *keysH) End(k Kind, key []byte, off, end, n int) {
	if key != nil {
		h.cache.add(key, h.d[off:end])
	}
}

func (h *keysH) Value(k Kind, key []byte, off, end int) {
	if key == nil {
		return
	}
	ki := h.note(k, key)
	if ki.sample == nil {
		ki.sample = h.d[off:end]
		ki.sk = k
	}
	h.cache.add(key, h.d[off:end])
}

func modeKeys(cfg *config, src *source, w *bufio.Writer, cb *cacheBuf) (string, error) {
	h := &keysH{d: src.data, m: make(map[string]*keyInfo, 64), cache: cb}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	list := h.list
	switch cfg.sortBy {
	case "name":
		sort.SliceStable(list, func(i, j int) bool { return list[i].name < list[j].name })
	case "count":
		sort.SliceStable(list, func(i, j int) bool { return list[i].count > list[j].count })
	}
	if cfg.hasRK {
		for _, ki := range list {
			w.WriteString(strings.ReplaceAll(cfg.rk, "\x00", ki.name))
		}
		return "", nil
	}
	if !fancy {
		for _, ki := range list {
			w.WriteString(ki.name)
			w.WriteByte('\n')
		}
		return "", nil
	}

	kw, maxCount, total := 3, 1, 0
	for _, ki := range list {
		kw = max(kw, width(ki.name))
		maxCount = max(maxCount, ki.count)
		total += ki.count
	}
	kw = min(kw, 36)
	tw := 5
	for _, ki := range list {
		_, p := typesOf(ki.types)
		tw = max(tw, len(p))
	}
	tw = min(tw, 28)
	const bw = 12
	room := cols() - (2 + kw + 2 + 9 + 2 + bw + 2 + tw + 2)
	fmt.Fprintf(w, "  %s%s  %s  %s  %s", P.Head, padR("KEY", kw), padL("COUNT", 9), padR("", bw), padR("TYPES", tw))
	if room >= 8 {
		w.WriteString("  SAMPLE")
	}
	w.WriteString(P.R + "\n")
	for _, ki := range list {
		ct, pt := typesOf(ki.types)
		fmt.Fprintf(w, "  %s%s%s  %s%s%s  %s  %s%s",
			P.Key, padR(fit(oneLine(ki.name), kw), kw), P.R,
			P.Num, padL(commas(int64(ki.count)), 9), P.R,
			bar(float64(ki.count)/float64(maxCount), bw),
			ct, strings.Repeat(" ", max(tw-len(pt), 0)))
		if room >= 8 && ki.sample != nil {
			fmt.Fprintf(w, "  %s%s%s", kindColor(ki.sk), fit(string(ki.sample), room), P.R)
		}
		w.WriteByte('\n')
	}
	return fmt.Sprintf("%s unique keys · %s occurrences", commas(int64(len(list))), commas(int64(total))), nil
}

// ---------------------------------------------------------------- values

// keyMatcher matches member names against exact names or glob patterns.
type keyMatcher struct {
	pats  []string
	glob  []bool
	icase bool
	memo  map[string]bool
}

func newKeyMatcher(pats []string, icase bool) *keyMatcher {
	m := &keyMatcher{icase: icase, memo: make(map[string]bool, 64)}
	for _, p := range pats {
		if icase {
			p = strings.ToLower(p)
		}
		m.pats = append(m.pats, p)
		m.glob = append(m.glob, strings.ContainsAny(p, "*?["))
	}
	return m
}

func (m *keyMatcher) hasGlob() bool {
	for _, g := range m.glob {
		if g {
			return true
		}
	}
	return false
}

func (m *keyMatcher) match(key []byte) bool {
	if v, ok := m.memo[string(key)]; ok {
		return v
	}
	name := string(unesc(key))
	if m.icase {
		name = strings.ToLower(name)
	}
	r := false
	for i, p := range m.pats {
		if m.glob[i] {
			r, _ = path.Match(p, name)
		} else {
			r = p == name
		}
		if r {
			break
		}
	}
	m.memo[string(key)] = r
	return r
}

type valuesH struct {
	d       []byte
	w       *bufio.Writer
	km      *keyMatcher
	seen    map[string]struct{}
	scratch []byte
	cbuf    []byte
	total   int
	uniq    int
	label   bool
	tmpl    string
	hasTmpl bool
	cache   *cacheBuf
}

func (h *valuesH) emit(k Kind, key, raw []byte) {
	h.total++
	h.scratch = append(append(append(h.scratch[:0], key...), 0), raw...)
	if _, ok := h.seen[string(h.scratch)]; ok {
		return
	}
	h.seen[string(h.scratch)] = struct{}{}
	h.uniq++
	text := raw
	switch {
	case k == KStr:
		text = unesc(raw[1 : len(raw)-1])
	case k >= KObj:
		h.cbuf = appendCompact(h.cbuf[:0], raw)
		text = h.cbuf
	}
	w := h.w
	if h.hasTmpl {
		w.WriteString(strings.ReplaceAll(h.tmpl, "\x00", string(text)))
		return
	}
	if !fancy {
		w.Write(text)
		w.WriteByte('\n')
		return
	}
	if h.label {
		w.WriteString(P.Key)
		w.Write(key)
		w.WriteString(P.Punct + " │ " + P.R)
	}
	if k >= KObj {
		Parse(text, &prettyH{d: text, w: w, indent: -1, noNL: true})
	} else {
		w.WriteString(kindColor(k))
		w.Write(text)
		w.WriteString(P.R)
	}
	w.WriteByte('\n')
}

func (h *valuesH) Begin(k Kind, key []byte, off int) {}

func (h *valuesH) End(k Kind, key []byte, off, end, n int) {
	if key == nil {
		return
	}
	if h.km.match(key) {
		h.emit(k, key, h.d[off:end])
	}
	h.cache.add(key, h.d[off:end])
}

func (h *valuesH) Value(k Kind, key []byte, off, end int) {
	if key == nil {
		return
	}
	if h.km.match(key) {
		h.emit(k, key, h.d[off:end])
	}
	h.cache.add(key, h.d[off:end])
}

func modeValues(cfg *config, src *source, w *bufio.Writer, cb *cacheBuf) (string, error) {
	km := newKeyMatcher(cfg.keys, cfg.icase)
	h := &valuesH{
		d: src.data, w: w, km: km, cache: cb,
		seen:  make(map[string]struct{}, 256),
		label: len(cfg.keys) > 1 || km.hasGlob(),
		tmpl:  cfg.rv, hasTmpl: cfg.hasRV,
	}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	return fmt.Sprintf("%s unique values · %s matches for [%s]",
		commas(int64(h.uniq)), commas(int64(h.total)), strings.Join(cfg.keys, ", ")), nil
}
