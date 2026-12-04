package main

// --stats: a dashboard describing the shape of a document.

import (
	"bufio"
	"fmt"
	"math"
	"sort"
	"strconv"
	"time"
)

type statsH struct {
	d        []byte
	kinds    [6]int64
	depth    int
	maxDepth int
	byDepth  []int64
	keys     map[string]*int
	keyTotal int64

	strBytes int64
	strMax   int

	numMin, numMax, numSum float64
	ints, floats           int64

	arrMax   int
	arrElems int64
	objMax   int
	objKeys  int64
	empties  int64
}

func (h *statsH) see(k Kind, key []byte) {
	h.kinds[k]++
	if h.depth >= len(h.byDepth) {
		h.byDepth = append(h.byDepth, 0)
	}
	h.byDepth[h.depth]++
	if key != nil {
		h.keyTotal++
		if p, ok := h.keys[string(key)]; ok {
			*p++
		} else {
			one := 1
			h.keys[string(key)] = &one
		}
	}
}

func (h *statsH) Begin(k Kind, key []byte, off int) {
	h.see(k, key)
	h.depth++
	if h.depth > h.maxDepth {
		h.maxDepth = h.depth
	}
}

func (h *statsH) End(k Kind, key []byte, off, end, n int) {
	h.depth--
	if n == 0 {
		h.empties++
	}
	if k == KArr {
		h.arrElems += int64(n)
		h.arrMax = max(h.arrMax, n)
	} else {
		h.objKeys += int64(n)
		h.objMax = max(h.objMax, n)
	}
}

func (h *statsH) Value(k Kind, key []byte, off, end int) {
	h.see(k, key)
	switch k {
	case KStr:
		n := end - off - 2
		h.strBytes += int64(n)
		h.strMax = max(h.strMax, n)
	case KNum:
		f, err := strconv.ParseFloat(string(h.d[off:end]), 64)
		if err != nil {
			return
		}
		if h.ints+h.floats == 0 {
			h.numMin, h.numMax = f, f
		}
		h.numMin, h.numMax = math.Min(h.numMin, f), math.Max(h.numMax, f)
		h.numSum += f
		if f == math.Trunc(f) {
			h.ints++
		} else {
			h.floats++
		}
	}
}

type statsR struct {
	cfg   *config
	w     *bufio.Writer
	h     *statsH
	files int
	bytes int64
	roots int
	el    time.Duration
}

func (r *statsR) add(src *source) error {
	ds, err := docs(r.cfg, src)
	if err != nil {
		return err
	}
	t0 := time.Now()
	for _, d := range ds {
		r.h.d = d
		n, err := Parse(d, r.h)
		if err != nil {
			return err
		}
		r.roots += n
	}
	r.el += time.Since(t0)
	r.files++
	r.bytes += int64(len(src.data))
	return nil
}

func (r *statsR) finish() (string, error) {
	cfg, w, h, el, roots, bytesIn := r.cfg, r.w, r.h, r.el, r.roots, r.bytes
	var total int64
	for _, n := range h.kinds {
		total += n
	}
	row := func(label, value string) {
		fmt.Fprintf(w, "  %s%-16s%s %s%s%s\n", P.D, label, P.R, P.B, value, P.R)
	}
	speed := "instant"
	if s := el.Seconds(); s > 0 {
		speed = fmt.Sprintf("%.0f MB/s", float64(bytesIn)/1048576/s)
	}

	w.WriteString(section("Overview"))
	if r.files > 1 {
		row("Files", commas(int64(r.files)))
	}
	row("Size", human(bytesIn)+P.R+P.D+fmt.Sprintf("  (%s bytes)", commas(bytesIn)))
	row("Documents", commas(int64(roots)))
	row("Values", commas(total))
	row("Max depth", strconv.Itoa(h.maxDepth))
	row("Unique keys", commas(int64(len(h.keys)))+P.R+P.D+fmt.Sprintf("  (%s occurrences)", commas(h.keyTotal)))
	row("Scan time", fdur(el)+P.R+P.D+"  ("+speed+")")

	w.WriteString(section("Types"))
	order := []Kind{KStr, KNum, KBool, KNull, KObj, KArr}
	var maxKind int64 = 1
	for _, n := range h.kinds {
		maxKind = max(maxKind, n)
	}
	for _, k := range order {
		n := h.kinds[k]
		pct := 0.0
		if total > 0 {
			pct = float64(n) * 100 / float64(total)
		}
		fmt.Fprintf(w, "  %s%-8s%s %s  %s%10s%s  %s%5.1f%%%s\n",
			kindColor(k), kindName[k], P.R, bar(float64(n)/float64(maxKind), 28),
			P.Num, commas(n), P.R, P.D, pct, P.R)
	}

	w.WriteString(section("Details"))
	if n := h.kinds[KStr]; n > 0 {
		row("Strings", fmt.Sprintf("%s total · avg %d B · longest %s", human(h.strBytes), h.strBytes/n, human(int64(h.strMax))))
	}
	if n := h.ints + h.floats; n > 0 {
		row("Numbers", fmt.Sprintf("min %s · max %s · avg %s · sum %s",
			fnum(h.numMin), fnum(h.numMax), fnum(h.numSum/float64(n)), fnum(h.numSum)))
		row("", fmt.Sprintf("%s integers · %s decimals", commas(h.ints), commas(h.floats)))
	}
	if n := h.kinds[KArr]; n > 0 {
		row("Arrays", fmt.Sprintf("%s items · avg %.1f · largest %s", commas(h.arrElems), float64(h.arrElems)/float64(n), commas(int64(h.arrMax))))
	}
	if n := h.kinds[KObj]; n > 0 {
		row("Objects", fmt.Sprintf("%s members · avg %.1f · largest %s", commas(h.objKeys), float64(h.objKeys)/float64(n), commas(int64(h.objMax))))
	}
	row("Empty {} / []", commas(h.empties))

	if len(h.keys) > 0 {
		type kc struct {
			k string
			n int
		}
		top := make([]kc, 0, len(h.keys))
		for k, n := range h.keys {
			top = append(top, kc{k, *n})
		}
		sort.Slice(top, func(i, j int) bool {
			if top[i].n != top[j].n {
				return top[i].n > top[j].n
			}
			return top[i].k < top[j].k
		})
		limit := cfg.limit
		if limit <= 0 {
			limit = 10
		}
		if len(top) > limit {
			top = top[:limit]
		}
		kw := 3
		for _, t := range top {
			kw = max(kw, width(t.k))
		}
		kw = min(kw, 30)
		w.WriteString(section(fmt.Sprintf("Top %d keys", len(top))))
		for _, t := range top {
			fmt.Fprintf(w, "  %s%s%s %s  %s%10s%s\n", P.Key, padR(fit(t.k, kw), kw), P.R,
				bar(float64(t.n)/float64(top[0].n), 28), P.Num, commas(int64(t.n)), P.R)
		}
	}

	if len(h.byDepth) > 1 {
		w.WriteString(section("Values per depth"))
		var mx int64 = 1
		for _, n := range h.byDepth {
			mx = max(mx, n)
		}
		for d, n := range h.byDepth {
			if d >= 16 {
				fmt.Fprintf(w, "  %s… %d deeper levels%s\n", P.D, len(h.byDepth)-d, P.R)
				break
			}
			fmt.Fprintf(w, "  %s%-8d%s %s  %s%10s%s\n", rainbow[d%len(rainbow)], d, P.R,
				bar(float64(n)/float64(mx), 28), P.Num, commas(n), P.R)
		}
	}
	return fmt.Sprintf("%s values analysed", commas(total)), nil
}
