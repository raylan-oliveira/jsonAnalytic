package main

// --diff: structural comparison of two documents, leaf by leaf.
//
// Objects are compared by member name. Arrays of scalars (enum lists, tags,
// ...) are aligned with a longest-common-subsequence, so a value inserted in
// the middle is reported as one addition instead of shifting every later
// index. Arrays that hold objects or arrays are compared by position.

import (
	"bufio"
	"fmt"
)

type dleaf struct {
	path, val string
	arr       string // parent array path, when the leaf is a direct array item
	inArr     bool
}

type ddoc struct {
	leaves []dleaf
	m      map[string]int   // path -> index in leaves
	arrs   map[string][]int // arrays made only of scalars -> their leaves
	mixed  map[string]bool  // arrays that also hold containers
}

type diffH struct {
	d   []byte
	p   pathT
	doc *ddoc
}

// parentArr returns the path of the enclosing array, if the value being
// visited is a direct array item. It must be called before p.sel.
func (h *diffH) parentArr() (string, bool) {
	n := len(h.p.fr)
	if n == 0 || !h.p.fr[n-1].arr {
		return "", false
	}
	return string(h.p.buf[:h.p.fr[n-1].plen]), true
}

func (h *diffH) leaf(val string, arr string, inArr bool) int {
	path := string(h.p.bytes())
	i := len(h.doc.leaves)
	h.doc.leaves = append(h.doc.leaves, dleaf{path, val, arr, inArr})
	h.doc.m[path] = i
	return i
}

func (h *diffH) Begin(k Kind, key []byte, off int) {
	if par, in := h.parentArr(); in {
		h.doc.mixed[par] = true
	}
	h.p.sel(key)
	h.p.push(k == KArr)
}

func (h *diffH) End(k Kind, key []byte, off, end, n int) {
	h.p.pop()
	if n == 0 {
		if k == KObj {
			h.leaf("{}", "", false)
		} else {
			h.leaf("[]", "", false)
		}
	}
}

func (h *diffH) Value(k Kind, key []byte, off, end int) {
	par, in := h.parentArr()
	h.p.sel(key)
	i := h.leaf(string(h.d[off:end]), par, in)
	if in {
		h.doc.arrs[par] = append(h.doc.arrs[par], i)
	}
	h.p.adv()
}

func flatten(d []byte) (*ddoc, error) {
	doc := &ddoc{m: map[string]int{}, arrs: map[string][]int{}, mixed: map[string]bool{}}
	if _, err := Parse(d, &diffH{d: d, doc: doc}); err != nil {
		return nil, err
	}
	for par := range doc.mixed {
		delete(doc.arrs, par)
	}
	return doc, nil
}

type diffResult struct{ added, removed, changed, same int }

type differ struct {
	w     *bufio.Writer
	quiet bool
	r     diffResult
}

func (d *differ) del(l dleaf) {
	d.r.removed++
	if !d.quiet {
		fmt.Fprintf(d.w, "%s- %s%s = %s%s\n", P.Bad, l.path, P.Punct, P.Bad, l.val+P.R)
	}
}

func (d *differ) add(l dleaf) {
	d.r.added++
	if !d.quiet {
		fmt.Fprintf(d.w, "%s+ %s%s = %s%s\n", P.Good, l.path, P.Punct, P.Good, l.val+P.R)
	}
}

func (d *differ) chg(a, b dleaf) {
	d.r.changed++
	if !d.quiet {
		fmt.Fprintf(d.w, "%s~ %s%s = %s%s%s → %s%s%s\n", P.Warn, a.path, P.Punct, P.Bad, a.val, P.Punct, P.Good, b.val, P.R)
	}
}

// maxLCS bounds the alignment table; bigger arrays fall back to positions.
const maxLCS = 4_000_000

// array aligns two scalar arrays and reports insertions and removals.
func (d *differ) array(a, b *ddoc, ai, bi []int) {
	n, m := len(ai), len(bi)
	if n*m > maxLCS {
		for i := 0; i < max(n, m); i++ {
			switch {
			case i >= n:
				d.add(b.leaves[bi[i]])
			case i >= m:
				d.del(a.leaves[ai[i]])
			case a.leaves[ai[i]].val != b.leaves[bi[i]].val:
				d.chg(a.leaves[ai[i]], b.leaves[bi[i]])
			default:
				d.r.same++
			}
		}
		return
	}
	// lcs[i][j] = length of the LCS of a[i:] and b[j:]
	lcs := make([]int32, (n+1)*(m+1))
	at := func(i, j int) int32 { return lcs[i*(m+1)+j] }
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a.leaves[ai[i]].val == b.leaves[bi[j]].val {
				lcs[i*(m+1)+j] = at(i+1, j+1) + 1
			} else {
				lcs[i*(m+1)+j] = max(at(i+1, j), at(i, j+1))
			}
		}
	}
	var dels, adds []int
	flush := func() {
		if len(dels) == len(adds) { // same size: values were replaced in place
			for k := range dels {
				d.chg(a.leaves[dels[k]], b.leaves[adds[k]])
			}
		} else {
			for _, x := range dels {
				d.del(a.leaves[x])
			}
			for _, x := range adds {
				d.add(b.leaves[x])
			}
		}
		dels, adds = dels[:0], adds[:0]
	}
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a.leaves[ai[i]].val == b.leaves[bi[j]].val:
			flush()
			d.r.same++
			i++
			j++
		case j >= m || (i < n && at(i+1, j) >= at(i, j+1)):
			dels = append(dels, ai[i])
			i++
		default:
			adds = append(adds, bi[j])
			j++
		}
	}
	flush()
}

func diffDocs(a, b *ddoc, w *bufio.Writer, quiet bool) diffResult {
	d := &differ{w: w, quiet: quiet}
	aligned := map[string]bool{}
	for _, l := range a.leaves {
		if l.inArr {
			ai, okA := a.arrs[l.arr]
			bi, okB := b.arrs[l.arr]
			if okA && okB {
				if !aligned[l.arr] {
					aligned[l.arr] = true
					d.array(a, b, ai, bi)
				}
				continue
			}
		}
		j, ok := b.m[l.path]
		switch {
		case !ok:
			d.del(l)
		case l.val != b.leaves[j].val:
			d.chg(l, b.leaves[j])
		default:
			d.r.same++
		}
	}
	for _, l := range b.leaves {
		if l.inArr && aligned[l.arr] {
			continue
		}
		if _, ok := a.m[l.path]; !ok {
			d.add(l)
		}
	}
	return d.r
}

func modeDiff(cfg *config, src *source, w *bufio.Writer) (string, error) {
	a, err := flatten(src.data)
	if err != nil {
		return "", err
	}
	other := cfg.diffSrc
	<-other.done
	if other.err != nil {
		return "", fmt.Errorf("%s: %v", other.name, other.err)
	}
	b, err := flatten(other.data)
	if err != nil {
		return "", &fileError{other, err}
	}
	r := diffDocs(a, b, w, cfg.brief)
	if r.added+r.removed+r.changed > 0 {
		cfg.differs = true
	}
	if cfg.brief {
		fmt.Fprintf(w, "%d changed · %d added · %d removed · %d unchanged\n", r.changed, r.added, r.removed, r.same)
		return "", nil
	}
	if !cfg.differs {
		fmt.Fprintf(w, "%s✓ identical%s\n", P.Good, P.R)
	}
	return fmt.Sprintf("%s → %s:  %s+%d added%s  %s-%d removed%s  %s~%d changed%s  %s=%d unchanged",
		src.name, other.name, P.Good, r.added, P.D, P.Bad, r.removed, P.D, P.Warn, r.changed, P.D, P.D, r.same), nil
}

// fileError attaches a parse error to the source it belongs to.
type fileError struct {
	src *source
	err error
}

func (e *fileError) Error() string { return e.err.Error() }
