package main

// --table / --csv: render an array of objects (or JSON Lines) as a table.

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

type cell struct {
	s string
	k Kind
	z bool // set
}

type tableH struct {
	d        []byte
	raw      bool // csv: keep full values instead of summaries
	depth    int
	rowDepth int
	inRow    bool
	fixed    bool
	cols     []string
	colIdx   map[string]int
	rows     [][]cell
	cur      []cell
	total    int
	limit    int
	cbuf     []byte
}

func newTableH(d []byte, only []string, raw bool, limit int) *tableH {
	h := &tableH{d: d, raw: raw, rowDepth: -1, colIdx: map[string]int{}, limit: limit}
	for _, c := range only {
		if _, dup := h.colIdx[c]; !dup {
			h.colIdx[c] = len(h.cols)
			h.cols = append(h.cols, c)
		}
	}
	h.fixed = len(only) > 0
	return h
}

func (h *tableH) keep() bool { return h.limit <= 0 || len(h.rows) < h.limit }

func (h *tableH) set(col string, c cell) {
	i, ok := h.colIdx[col]
	if !ok {
		if h.fixed {
			return
		}
		i = len(h.cols)
		h.colIdx[col] = i
		h.cols = append(h.cols, col)
	}
	for len(h.cur) <= i {
		h.cur = append(h.cur, cell{})
	}
	c.z = true
	h.cur[i] = c
}

func (h *tableH) flush() {
	h.total++
	if h.keep() {
		h.rows = append(h.rows, h.cur)
	}
	h.cur = nil
}

func (h *tableH) text(k Kind, raw []byte, n int) string {
	switch {
	case k == KStr:
		s := string(unesc(raw[1 : len(raw)-1]))
		if h.raw {
			return s
		}
		return oneLine(s)
	case k >= KObj:
		if h.raw {
			h.cbuf = appendCompact(h.cbuf[:0], raw)
			return string(h.cbuf)
		}
		if k == KObj {
			return "{" + strconv.Itoa(n) + "}"
		}
		return "[" + strconv.Itoa(n) + "]"
	}
	return string(raw)
}

func (h *tableH) Begin(k Kind, key []byte, off int) {
	d0 := h.depth
	h.depth++
	if h.rowDepth < 0 && d0 == 0 {
		if k == KArr {
			h.rowDepth = 1
			return
		}
		h.rowDepth = 0
	}
	if d0 == h.rowDepth {
		h.inRow = k == KObj
		h.cur = nil
	}
}

func (h *tableH) End(k Kind, key []byte, off, end, n int) {
	h.depth--
	d0 := h.depth
	switch {
	case d0 == h.rowDepth:
		if k != KObj {
			h.set("value", cell{s: h.text(k, h.d[off:end], n), k: k})
		}
		h.inRow = false
		h.flush()
	case d0 == h.rowDepth+1 && h.inRow && key != nil:
		h.set(string(unesc(key)), cell{s: h.text(k, h.d[off:end], n), k: k})
	}
}

func (h *tableH) Value(k Kind, key []byte, off, end int) {
	switch {
	case h.depth == h.rowDepth+1 && h.inRow && key != nil:
		if h.keep() {
			h.set(string(unesc(key)), cell{s: h.text(k, h.d[off:end], 0), k: k})
		}
	case h.depth == h.rowDepth || h.rowDepth < 0:
		h.set("value", cell{s: h.text(k, h.d[off:end], 0), k: k})
		h.flush()
	}
}

type tableR struct {
	cfg *config
	w   *bufio.Writer
	h   *tableH
}

func (r *tableR) add(src *source) error {
	ds, err := docs(r.cfg, src)
	if err != nil {
		return err
	}
	if r.cfg.hasSel() && len(ds) == 0 {
		return fmt.Errorf("query %s matched nothing", r.cfg.selText())
	}
	for _, d := range ds {
		// every document decides again what a row is: the items of an
		// array, or the document itself
		r.h.d, r.h.depth, r.h.rowDepth, r.h.inRow, r.h.cur = d, 0, -1, false, nil
		if _, err := Parse(d, r.h); err != nil {
			return err
		}
	}
	return nil
}

func (r *tableR) finish() (string, error) {
	cfg, w, h := r.cfg, r.w, r.h
	if len(h.cols) == 0 {
		return "", fmt.Errorf("nothing tabular here: expected an array of objects (try -q to select one)")
	}
	if cfg.count {
		fmt.Fprintf(w, "%d\n", h.total)
		return "", nil
	}
	if cfg.mode == "csv" {
		cw := csv.NewWriter(w)
		cw.Write(h.cols)
		rec := make([]string, len(h.cols))
		for _, r := range h.rows {
			for i := range rec {
				rec[i] = ""
				if i < len(r) {
					rec[i] = r[i].s
				}
			}
			cw.Write(rec)
		}
		cw.Flush()
		return "", cw.Error()
	}
	hidden := renderTable(w, h.cols, h.rows)
	sum := fmt.Sprintf("%s rows × %d columns", commas(int64(h.total)), len(h.cols))
	if h.total > len(h.rows) {
		sum += fmt.Sprintf(" · showing first %s", commas(int64(len(h.rows))))
		cfg.note("… %s more rows (raise -n to see them)", commas(int64(h.total-len(h.rows))))
	}
	if hidden > 0 {
		sum += fmt.Sprintf(" · %d columns hidden (widen the terminal or pick some with -k)", hidden)
	}
	return sum, nil
}

// renderTable draws a boxed table and returns how many columns did not fit.
func renderTable(w *bufio.Writer, cols []string, rows [][]cell) int {
	nc := len(cols)
	wd := make([]int, nc)
	for i, c := range cols {
		wd[i] = max(width(c), 1)
	}
	for _, r := range rows {
		for i := range r {
			if x := width(r[i].s); x > wd[i] {
				wd[i] = x
			}
		}
	}
	capW := 60
	if isTTY {
		capW = 44
	}
	for i := range wd {
		wd[i] = min(wd[i], capW)
	}
	shown := nc
	if isTTY {
		tw := cols_()
		total := func() int {
			t := 1
			for i := 0; i < shown; i++ {
				t += wd[i] + 3
			}
			return t
		}
		for total() > tw {
			mi := 0
			for i := 1; i < shown; i++ {
				if wd[i] > wd[mi] {
					mi = i
				}
			}
			if wd[mi] > 8 {
				wd[mi]--
				continue
			}
			if shown > 1 {
				shown--
				continue
			}
			break
		}
	}
	line := func(l, m, r string) {
		w.WriteString(P.Punct + l)
		for i := 0; i < shown; i++ {
			w.WriteString(strings.Repeat("─", wd[i]+2))
			if i < shown-1 {
				w.WriteString(m)
			}
		}
		w.WriteString(r + P.R + "\n")
	}
	sep := P.Punct + "│" + P.R
	line("╭", "┬", "╮")
	w.WriteString(sep)
	for i := 0; i < shown; i++ {
		w.WriteString(" " + P.Head + padR(fit(cols[i], wd[i]), wd[i]) + P.R + " " + sep)
	}
	w.WriteByte('\n')
	line("├", "┼", "┤")
	for _, r := range rows {
		w.WriteString(sep)
		for i := 0; i < shown; i++ {
			var c cell
			if i < len(r) {
				c = r[i]
			}
			s := fit(c.s, wd[i])
			switch {
			case !c.z:
				s = padR("", wd[i])
			case c.k == KNum:
				s = padL(s, wd[i])
			default:
				s = padR(s, wd[i])
			}
			w.WriteString(" " + kindColor(c.k) + s + P.R + " " + sep)
		}
		w.WriteByte('\n')
	}
	line("╰", "┴", "╯")
	return nc - shown
}

// cols_ exists only so renderTable can use a parameter named cols.
func cols_() int { return cols() }
