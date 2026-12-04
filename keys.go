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
		ki.sample = sampleOf(h.d[off:end])
		ki.sk = k
	}
	h.cache.add(key, h.d[off:end])
}

type keysR struct {
	cfg *config
	w   *bufio.Writer
	h   *keysH
}

func (r *keysR) add(src *source) error {
	ds, err := docs(r.cfg, src)
	if err != nil {
		return err
	}
	for _, d := range ds {
		r.h.d = d
		if _, err := Parse(d, r.h); err != nil {
			return err
		}
	}
	return nil
}

func (r *keysR) finish() (string, error) {
	cfg, w, list := r.cfg, r.w, r.h.list
	switch cfg.sortBy {
	case "name":
		sort.SliceStable(list, func(i, j int) bool { return list[i].name < list[j].name })
	case "count":
		sort.SliceStable(list, func(i, j int) bool { return list[i].count > list[j].count })
	}
	all, total := len(list), 0
	for _, ki := range list {
		total += ki.count
	}
	if cfg.count {
		fmt.Fprintf(w, "%d\n", all)
		return "", nil
	}
	show, hidden := clip(all, cfg.limit)
	list = list[:show]
	if hidden > 0 {
		cfg.note("… %s more keys (raise -n to see them)", commas(int64(hidden)))
	}
	switch {
	case cfg.hasRK:
		for _, ki := range list {
			w.WriteString(strings.ReplaceAll(cfg.rk, "\x00", ki.name))
		}
		return "", nil
	case !fancy && cfg.tally:
		for _, ki := range list {
			fmt.Fprintf(w, "%s\t%d\n", ki.name, ki.count)
		}
		return "", nil
	case !fancy:
		for _, ki := range list {
			w.WriteString(ki.name)
			w.WriteByte('\n')
		}
		return "", nil
	}

	kw, maxCount := 3, 1
	for _, ki := range list {
		kw = max(kw, width(ki.name))
		maxCount = max(maxCount, ki.count)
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
	return fmt.Sprintf("%s unique keys · %s occurrences", commas(int64(all)), commas(int64(total))), nil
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

// vrec is one distinct (key, value) pair and how often it was seen.
type vrec struct {
	key, text string
	k         Kind
	n         int
}

type valuesH struct {
	d       []byte
	w       *bufio.Writer
	km      *keyMatcher
	seen    map[string]*vrec
	recs    []*vrec
	scratch []byte
	cbuf    []byte
	total   int
	label   bool
	tmpl    string
	hasTmpl bool
	hold    bool // collect instead of printing as we go (--count, --tally)
	limit   int
	cache   *cacheBuf
}

func (h *valuesH) emit(k Kind, key, raw []byte) {
	h.total++
	h.scratch = append(append(append(h.scratch[:0], key...), 0), raw...)
	if r, ok := h.seen[string(h.scratch)]; ok {
		r.n++
		return
	}
	text := raw
	switch {
	case k == KStr:
		text = unesc(raw[1 : len(raw)-1])
	case k >= KObj:
		h.cbuf = appendCompact(h.cbuf[:0], raw)
		text = h.cbuf
	}
	rec := &vrec{k: k, n: 1}
	h.seen[string(h.scratch)] = rec
	h.recs = append(h.recs, rec)
	if h.hold {
		rec.key, rec.text = string(unesc(key)), string(text)
		return
	}
	if h.limit > 0 && len(h.recs) > h.limit {
		return
	}
	h.print(k, key, text)
}

func (h *valuesH) print(k Kind, key, text []byte) {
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

type valuesR struct {
	cfg *config
	w   *bufio.Writer
	h   *valuesH
}

func newValuesR(cfg *config, w *bufio.Writer, cb *cacheBuf) *valuesR {
	km := newKeyMatcher(cfg.keys, cfg.icase)
	return &valuesR{cfg: cfg, w: w, h: &valuesH{
		w: w, km: km, cache: cb,
		seen:  make(map[string]*vrec, 256),
		label: len(cfg.keys) > 1 || km.hasGlob(),
		tmpl:  cfg.rv, hasTmpl: cfg.hasRV,
		hold: cfg.count || cfg.tally, limit: cfg.limit,
	}}
}

func (r *valuesR) add(src *source) error {
	ds, err := docs(r.cfg, src)
	if err != nil {
		return err
	}
	for _, d := range ds {
		r.h.d = d
		if _, err := Parse(d, r.h); err != nil {
			return err
		}
	}
	return nil
}

func (r *valuesR) finish() (string, error) {
	cfg, w, h := r.cfg, r.w, r.h
	if cfg.count {
		fmt.Fprintf(w, "%d\n", len(h.recs))
		return "", nil
	}
	sum := fmt.Sprintf("%s unique values · %s matches for [%s]",
		commas(int64(len(h.recs))), commas(int64(h.total)), strings.Join(cfg.keys, ", "))
	if cfg.tally {
		renderTally(cfg, w, h.recs, h.label)
		return sum, nil
	}
	if _, hidden := clip(len(h.recs), cfg.limit); hidden > 0 {
		cfg.note("… %s more values (raise -n to see them)", commas(int64(hidden)))
	}
	return sum, nil
}

// renderTally prints "value<TAB>count" (with the key first when several keys
// are involved), honouring --sort and -n.
func renderTally(cfg *config, w *bufio.Writer, recs []*vrec, label bool) {
	switch cfg.sortBy {
	case "name":
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].text < recs[j].text })
	case "count":
		sort.SliceStable(recs, func(i, j int) bool { return recs[i].n > recs[j].n })
	}
	show, hidden := clip(len(recs), cfg.limit)
	recs = recs[:show]
	if hidden > 0 {
		cfg.note("… %s more values (raise -n to see them)", commas(int64(hidden)))
	}
	if !fancy {
		for _, v := range recs {
			if label {
				w.WriteString(v.key + "\t")
			}
			fmt.Fprintf(w, "%s\t%d\n", v.text, v.n)
		}
		return
	}
	maxN := 1
	for _, v := range recs {
		maxN = max(maxN, v.n)
	}
	room := cols() - (2 + 9 + 2 + 12 + 2)
	fmt.Fprintf(w, "  %s%s  %s  VALUE%s\n", P.Head, padL("COUNT", 9), padR("", 12), P.R)
	for _, v := range recs {
		fmt.Fprintf(w, "  %s%s%s  %s  ", P.Num, padL(commas(int64(v.n)), 9), P.R, bar(float64(v.n)/float64(maxN), 12))
		text := oneLine(v.text)
		if label {
			fmt.Fprintf(w, "%s%s%s │ %s", P.Key, v.key, P.Punct, P.R)
			text = fit(text, max(room-width(v.key)-3, 8))
		} else {
			text = fit(text, max(room, 8))
		}
		fmt.Fprintf(w, "%s%s%s\n", kindColor(v.k), text, P.R)
	}
}
