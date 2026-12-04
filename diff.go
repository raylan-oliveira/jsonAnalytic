package main

// --diff: structural comparison of two documents, leaf by leaf.

import (
	"bufio"
	"fmt"
)

type flatDoc struct {
	order []string
	m     map[string]string
	kinds map[string]Kind
}

func flatten(d []byte) (*flatDoc, error) {
	f := &flatDoc{m: map[string]string{}, kinds: map[string]Kind{}}
	h := &flatH{d: d, emit: func(path []byte, k Kind, raw []byte) {
		p := string(path)
		if _, dup := f.m[p]; !dup {
			f.order = append(f.order, p)
		}
		f.m[p] = string(raw)
		f.kinds[p] = k
	}}
	if _, err := Parse(d, h); err != nil {
		return nil, err
	}
	return f, nil
}

type diffResult struct{ added, removed, changed, same int }

func diffDocs(a, b *flatDoc, w *bufio.Writer) diffResult {
	var r diffResult
	for _, p := range a.order {
		av := a.m[p]
		bv, ok := b.m[p]
		switch {
		case !ok:
			r.removed++
			fmt.Fprintf(w, "%s- %s%s = %s%s\n", P.Bad, p, P.Punct, P.Bad, av+P.R)
		case av != bv:
			r.changed++
			fmt.Fprintf(w, "%s~ %s%s = %s%s%s → %s%s%s\n", P.Warn, p, P.Punct, P.Bad, av, P.Punct, P.Good, bv, P.R)
		default:
			r.same++
		}
	}
	for _, p := range b.order {
		if _, ok := a.m[p]; !ok {
			r.added++
			fmt.Fprintf(w, "%s+ %s%s = %s%s\n", P.Good, p, P.Punct, P.Good, b.m[p]+P.R)
		}
	}
	return r
}

func modeDiff(cfg *config, src *source, w *bufio.Writer, _ *cacheBuf) (string, error) {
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
	r := diffDocs(a, b, w)
	if r.added+r.removed+r.changed == 0 {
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
