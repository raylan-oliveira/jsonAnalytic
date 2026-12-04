package main

// Viewing modes: pretty / minify, tree and flat.

import (
	"bufio"
	"fmt"
	"strconv"
	"unicode/utf8"
)

// ---------------------------------------------------------------- pretty

// prettyH re-emits JSON, coloured, either indented or minified (indent < 0).
type prettyH struct {
	d      []byte
	w      *bufio.Writer
	indent int
	noNL   bool
	cnt    []int
}

const spaces = "                                                                "

func (h *prettyH) nl(depth int) {
	if h.indent < 0 {
		return
	}
	h.w.WriteByte('\n')
	n := depth * h.indent
	for n > 0 {
		c := min(n, len(spaces))
		h.w.WriteString(spaces[:c])
		n -= c
	}
}

func (h *prettyH) pre(key []byte) {
	w := h.w
	if n := len(h.cnt); n > 0 {
		if h.cnt[n-1] > 0 {
			w.WriteString(P.Punct + "," + P.R)
		}
		h.cnt[n-1]++
		h.nl(n)
	}
	if key != nil {
		w.WriteString(P.Key)
		w.WriteByte('"')
		w.Write(key)
		w.WriteByte('"')
		w.WriteString(P.Punct + ":" + P.R)
		if h.indent >= 0 {
			w.WriteByte(' ')
		}
	}
}

func (h *prettyH) post() {
	if len(h.cnt) == 0 && !h.noNL {
		h.w.WriteByte('\n')
	}
}

func (h *prettyH) Begin(k Kind, key []byte, off int) {
	h.pre(key)
	if k == KObj {
		h.w.WriteString(P.Punct + "{" + P.R)
	} else {
		h.w.WriteString(P.Punct + "[" + P.R)
	}
	h.cnt = append(h.cnt, 0)
}

func (h *prettyH) End(k Kind, key []byte, off, end, n int) {
	h.cnt = h.cnt[:len(h.cnt)-1]
	if n > 0 {
		h.nl(len(h.cnt))
	}
	if k == KObj {
		h.w.WriteString(P.Punct + "}" + P.R)
	} else {
		h.w.WriteString(P.Punct + "]" + P.R)
	}
	h.post()
}

func (h *prettyH) Value(k Kind, key []byte, off, end int) {
	h.pre(key)
	h.w.WriteString(kindColor(k))
	h.w.Write(h.d[off:end])
	h.w.WriteString(P.R)
	h.post()
}

func modePretty(cfg *config, src *source, w *bufio.Writer) (string, error) {
	indent := cfg.indent
	if cfg.mode == "minify" {
		indent = -1
	}
	h := &prettyH{d: src.data, w: w, indent: indent}
	n, err := Parse(src.data, h)
	if err != nil {
		return "", err
	}
	if n > 1 {
		return fmt.Sprintf("%s documents", commas(int64(n))), nil
	}
	return "valid JSON", nil
}

// ---------------------------------------------------------------- tree

// countH records the child count of every container, in Begin order.
type countH struct {
	counts []int32
	st     []int
}

func (h *countH) Begin(k Kind, key []byte, off int) {
	h.st = append(h.st, len(h.counts))
	h.counts = append(h.counts, 0)
}

func (h *countH) End(k Kind, key []byte, off, end, n int) {
	top := len(h.st) - 1
	h.counts[h.st[top]] = int32(n)
	h.st = h.st[:top]
}

func (h *countH) Value(k Kind, key []byte, off, end int) {}

type tframe struct {
	n, i int
	arr  bool
}

type treeH struct {
	d        []byte
	w        *bufio.Writer
	counts   []int32
	ci       int
	fr       []tframe
	maxDepth int
	skip     int
	lines    int
	strMax   int
}

func (h *treeH) prefix(key []byte) {
	w := h.w
	h.lines++
	n := len(h.fr)
	if n == 0 {
		w.WriteString(P.Accent + "◆ " + P.R)
		return
	}
	for j := 0; j < n-1; j++ {
		f := h.fr[j]
		if f.i >= f.n-1 {
			w.WriteString("   ")
		} else {
			w.WriteString(rainbow[j%len(rainbow)] + "│  ")
		}
	}
	f := h.fr[n-1]
	w.WriteString(rainbow[(n-1)%len(rainbow)])
	if f.i >= f.n-1 {
		w.WriteString("└─ ")
	} else {
		w.WriteString("├─ ")
	}
	if f.arr {
		w.WriteString(P.Idx)
		w.WriteString(strconv.Itoa(f.i))
	} else {
		w.WriteString(P.Key)
		w.Write(key)
	}
	w.WriteString(P.R)
}

func (h *treeH) adv() {
	if n := len(h.fr); n > 0 {
		h.fr[n-1].i++
	}
}

func (h *treeH) Begin(k Kind, key []byte, off int) {
	cnt := int(h.counts[h.ci])
	h.ci++
	if h.skip > 0 {
		h.skip++
		return
	}
	h.prefix(key)
	w := h.w
	if len(h.fr) > 0 {
		w.WriteByte(' ')
	}
	o, c := "{", "}"
	if k == KArr {
		o, c = "[", "]"
	}
	collapsed := h.maxDepth > 0 && len(h.fr) >= h.maxDepth && cnt > 0
	w.WriteString(P.Punct + o)
	if collapsed {
		w.WriteString("…")
	}
	w.WriteString(P.D + strconv.Itoa(cnt) + P.Punct + c + P.R + "\n")
	if collapsed {
		h.skip = 1
		return
	}
	h.fr = append(h.fr, tframe{n: cnt, arr: k == KArr})
}

func (h *treeH) End(k Kind, key []byte, off, end, n int) {
	if h.skip > 0 {
		h.skip--
		if h.skip == 0 {
			h.adv()
		}
		return
	}
	h.fr = h.fr[:len(h.fr)-1]
	h.adv()
}

func (h *treeH) Value(k Kind, key []byte, off, end int) {
	if h.skip > 0 {
		return
	}
	h.prefix(key)
	w := h.w
	if len(h.fr) > 0 {
		w.WriteString(P.Punct + ": " + P.R)
	}
	raw := h.d[off:end]
	w.WriteString(kindColor(k))
	if k == KStr && len(raw) > h.strMax {
		cut := h.strMax
		for cut > 0 && !utf8.RuneStart(raw[cut]) {
			cut--
		}
		if cut > 1 && raw[cut-1] == '\\' {
			cut--
		}
		w.Write(raw[:cut])
		w.WriteString("…\"" + P.D + " (" + human(int64(len(raw)-2)) + ")")
	} else {
		w.Write(raw)
	}
	w.WriteString(P.R + "\n")
	h.adv()
}

func modeTree(cfg *config, src *source, w *bufio.Writer) (string, error) {
	ds, err := docs(cfg, src)
	if err != nil {
		return "", err
	}
	nodes, boxes := 0, 0
	for _, d := range ds {
		ch := &countH{}
		if _, err := Parse(d, ch); err != nil {
			return "", err
		}
		h := &treeH{d: d, w: w, counts: ch.counts, maxDepth: cfg.depth, strMax: 120}
		Parse(d, h)
		nodes += h.lines
		boxes += len(ch.counts)
	}
	return fmt.Sprintf("%s nodes · %s containers", commas(int64(nodes)), commas(int64(boxes))), nil
}

// ---------------------------------------------------------------- flat

// flatH reports every leaf (scalars and empty containers) with its path.
type flatH struct {
	d    []byte
	p    pathT
	emit func(path []byte, k Kind, raw []byte)
}

func (h *flatH) Begin(k Kind, key []byte, off int) {
	h.p.sel(key)
	h.p.push(k == KArr)
}

func (h *flatH) End(k Kind, key []byte, off, end, n int) {
	h.p.pop()
	if n == 0 {
		if k == KObj {
			h.emit(h.p.bytes(), k, []byte("{}"))
		} else {
			h.emit(h.p.bytes(), k, []byte("[]"))
		}
	}
}

func (h *flatH) Value(k Kind, key []byte, off, end int) {
	h.p.sel(key)
	h.emit(h.p.bytes(), k, h.d[off:end])
	h.p.adv()
}

func modeFlat(cfg *config, src *source, w *bufio.Writer) (string, error) {
	n := 0
	h := &flatH{d: src.data, emit: func(path []byte, k Kind, raw []byte) {
		n++
		if cfg.count || (cfg.limit > 0 && n > cfg.limit) {
			return
		}
		w.WriteString(P.Path)
		w.Write(path)
		w.WriteString(P.Punct + " = " + kindColor(k))
		w.Write(raw)
		w.WriteString(P.R + "\n")
	}}
	if _, err := Parse(src.data, h); err != nil {
		return "", err
	}
	if cfg.count {
		fmt.Fprintf(w, "%d\n", n)
		return "", nil
	}
	if _, hidden := clip(n, cfg.limit); hidden > 0 {
		cfg.note("… %s more leaves (raise -n to see them)", commas(int64(hidden)))
	}
	return fmt.Sprintf("%s leaves", commas(int64(n))), nil
}
