package main

// Schema inference: --schema lists every structural path with its types,
// --gen turns the inferred schema into TypeScript interfaces or Go structs.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
)

type snode struct {
	types  uint8
	count  int
	objs   int // times this node was an object (to detect optional fields)
	fields map[string]*snode
	order  []string
	elem   *snode
	sample []byte
	sk     Kind
	float  bool
}

type schemaH struct {
	d    []byte
	root *snode
	st   []*snode
}

func (h *schemaH) child(key []byte) *snode {
	if len(h.st) == 0 {
		return h.root
	}
	top := h.st[len(h.st)-1]
	if key == nil {
		if top.elem == nil {
			top.elem = &snode{}
		}
		return top.elem
	}
	n := top.fields[string(key)]
	if n == nil {
		n = &snode{}
		if top.fields == nil {
			top.fields = make(map[string]*snode, 8)
		}
		name := string(key)
		top.fields[name] = n
		top.order = append(top.order, name)
	}
	return n
}

func (h *schemaH) Begin(k Kind, key []byte, off int) {
	n := h.child(key)
	n.count++
	n.types |= 1 << k
	if k == KObj {
		n.objs++
	}
	h.st = append(h.st, n)
}

func (h *schemaH) End(k Kind, key []byte, off, end, n int) { h.st = h.st[:len(h.st)-1] }

func (h *schemaH) Value(k Kind, key []byte, off, end int) {
	n := h.child(key)
	n.count++
	n.types |= 1 << k
	raw := h.d[off:end]
	if n.sample == nil && k != KNull {
		n.sample = sampleOf(raw)
		n.sk = k
	}
	if k == KNum && !n.float && bytes.ContainsAny(raw, ".eE") {
		n.float = true
	}
}

type schemaR struct {
	cfg *config
	w   *bufio.Writer
	h   *schemaH
}

func (r *schemaR) add(src *source) error {
	ds, err := docs(r.cfg, src)
	if err != nil {
		return err
	}
	for _, d := range ds {
		r.h.d, r.h.st = d, r.h.st[:0]
		if _, err := Parse(d, r.h); err != nil {
			return err
		}
	}
	return nil
}

func (r *schemaR) finish() (string, error) {
	if r.cfg.mode == "gen" {
		return renderGen(r.cfg, r.h.root, r.w)
	}
	return renderSchema(r.cfg, r.h.root, r.w)
}

type sline struct {
	path string
	n    *snode
	opt  bool
}

// schemaLines lists the paths of the schema; maxDepth > 0 stops below that
// level (the root is level 0, each member or "[]" adds one).
func schemaLines(n *snode, path string, opt bool, depth, maxDepth int, out *[]sline) {
	p := path
	if p == "" {
		p = "."
	}
	*out = append(*out, sline{p, n, opt})
	if maxDepth > 0 && depth >= maxDepth {
		return
	}
	for _, name := range n.order {
		c := n.fields[name]
		schemaLines(c, string(appendKeySel([]byte(path), []byte(name))), c.count < n.objs, depth+1, maxDepth, out)
	}
	if n.elem != nil {
		ep := path + "[]"
		if path == "" {
			ep = ".[]" // jq style: the root array's items
		}
		schemaLines(n.elem, ep, false, depth+1, maxDepth, out)
	}
}

// kindsOf lists the type names in a bitmask, in display order.
func kindsOf(mask uint8) []string {
	_, plain := typesOf(mask)
	if plain == "" {
		return []string{}
	}
	return strings.Split(plain, "|")
}

func renderSchema(cfg *config, root *snode, w *bufio.Writer) (string, error) {
	var lines []sline
	schemaLines(root, "", false, 0, cfg.depth, &lines)
	all := len(lines)
	if cfg.count {
		fmt.Fprintf(w, "%d\n", all)
		return "", nil
	}
	show, hidden := clip(all, cfg.limit)
	lines = lines[:show]
	if hidden > 0 {
		cfg.note("… %s more paths (raise -n to see them)", commas(int64(hidden)))
	}
	if cfg.jsonOut {
		type row struct {
			Path     string   `json:"path"`
			Types    []string `json:"types"`
			Count    int      `json:"count"`
			Optional bool     `json:"optional"`
		}
		rows := make([]row, len(lines))
		for i, l := range lines {
			rows[i] = row{l.path, kindsOf(l.n.types), l.n.count, l.opt}
		}
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		return "", enc.Encode(rows)
	}
	if !fancy {
		for _, l := range lines {
			_, pt := typesOf(l.n.types)
			opt := ""
			if l.opt {
				opt = "?"
			}
			fmt.Fprintf(w, "%s%s\t%s\t%d\n", l.path, opt, pt, l.n.count)
		}
		return "", nil
	}
	pw, tw := 4, 5
	for _, l := range lines {
		pw = max(pw, width(l.path)+1)
		_, pt := typesOf(l.n.types)
		tw = max(tw, len(pt))
	}
	pw, tw = min(pw, 52), min(tw, 30)
	room := cols() - (2 + pw + 2 + tw + 2 + 9 + 2)
	fmt.Fprintf(w, "  %s%s  %s  %s", P.Head, padR("PATH", pw), padR("TYPES", tw), padL("COUNT", 9))
	if room >= 8 {
		w.WriteString("  SAMPLE")
	}
	w.WriteString(P.R + "\n")
	for _, l := range lines {
		ct, pt := typesOf(l.n.types)
		p := fit(l.path, pw-1)
		opt := " "
		if l.opt {
			opt = P.Warn + "?" + P.R
		}
		fmt.Fprintf(w, "  %s%s%s%s%s  %s%s  %s%s%s",
			P.Path, p, P.R, opt, strings.Repeat(" ", max(pw-1-width(p), 0)),
			ct, strings.Repeat(" ", max(tw-len(pt), 0)),
			P.Num, padL(commas(int64(l.n.count)), 9), P.R)
		if room >= 8 && l.n.sample != nil {
			fmt.Fprintf(w, "  %s%s%s", kindColor(l.n.sk), fit(string(l.n.sample), room), P.R)
		}
		w.WriteByte('\n')
	}
	return fmt.Sprintf("%s paths  %s(? = optional field)%s", commas(int64(all)), P.Warn, P.D), nil
}

// ---------------------------------------------------------------- codegen

type gen struct {
	lang  string
	decls []string
	names map[string]int
}

func pascal(s string) string {
	var b strings.Builder
	up := true
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			up = true
			continue
		}
		if up {
			b.WriteRune(unicode.ToUpper(r))
			up = false
		} else {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" || unicode.IsDigit([]rune(out)[0]) {
		out = "F" + out
	}
	return out
}

func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies") && len(s) > 3:
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss") && len(s) > 1:
		return s[:len(s)-1]
	}
	return s + "Item"
}

func (g *gen) unique(name string) string {
	g.names[name]++
	if n := g.names[name]; n > 1 {
		return fmt.Sprintf("%s%d", name, n)
	}
	return name
}

const (
	mNull = 1 << KNull
	mBool = 1 << KBool
	mNum  = 1 << KNum
	mStr  = 1 << KStr
	mObj  = 1 << KObj
	mArr  = 1 << KArr
)

func (g *gen) tsType(n *snode, hint string) string {
	var parts []string
	if n.types&mStr != 0 {
		parts = append(parts, "string")
	}
	if n.types&mNum != 0 {
		parts = append(parts, "number")
	}
	if n.types&mBool != 0 {
		parts = append(parts, "boolean")
	}
	if n.types&mObj != 0 {
		parts = append(parts, g.tsDecl(n, hint))
	}
	if n.types&mArr != 0 {
		et := "unknown"
		if n.elem != nil {
			et = g.tsType(n.elem, singular(hint))
		}
		if strings.Contains(et, " | ") {
			et = "(" + et + ")"
		}
		parts = append(parts, et+"[]")
	}
	if n.types&mNull != 0 {
		parts = append(parts, "null")
	}
	if len(parts) == 0 {
		return "unknown"
	}
	return strings.Join(parts, " | ")
}

func (g *gen) tsDecl(n *snode, hint string) string {
	name := g.unique(pascal(hint))
	slot := len(g.decls)
	g.decls = append(g.decls, "")
	var b strings.Builder
	fmt.Fprintf(&b, "export interface %s {\n", name)
	for _, f := range n.order {
		c := n.fields[f]
		fname := f
		if !isIdent([]byte(f)) {
			fname = `"` + f + `"`
		}
		opt := ""
		if c.count < n.objs {
			opt = "?"
		}
		fmt.Fprintf(&b, "  %s%s: %s;\n", fname, opt, g.tsType(c, f))
	}
	b.WriteString("}\n")
	g.decls[slot] = b.String()
	return name
}

func (g *gen) goType(n *snode, hint string, optional bool) string {
	kinds := n.types &^ mNull
	nullable := n.types&mNull != 0 || optional
	var base string
	switch kinds {
	case mStr:
		base = "string"
	case mNum:
		base = "int64"
		if n.float {
			base = "float64"
		}
	case mBool:
		base = "bool"
	case mObj:
		base = g.goDecl(n, hint)
	case mArr:
		if n.elem == nil {
			return "[]any"
		}
		return "[]" + g.goType(n.elem, singular(hint), false)
	default:
		return "any"
	}
	if nullable {
		return "*" + base
	}
	return base
}

func (g *gen) goDecl(n *snode, hint string) string {
	name := g.unique(pascal(hint))
	slot := len(g.decls)
	g.decls = append(g.decls, "")
	type field struct{ name, typ, tag string }
	var fs []field
	used := map[string]bool{}
	nw, tw := 0, 0
	for _, f := range n.order {
		c := n.fields[f]
		opt := c.count < n.objs
		fn := pascal(f)
		for used[fn] {
			fn += "_"
		}
		used[fn] = true
		tag := f
		if opt {
			tag += ",omitempty"
		}
		fl := field{fn, g.goType(c, f, opt), "`json:\"" + tag + "\"`"}
		nw, tw = max(nw, len(fl.name)), max(tw, len(fl.typ))
		fs = append(fs, fl)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "type %s struct {\n", name)
	for _, f := range fs {
		fmt.Fprintf(&b, "\t%-*s %-*s %s\n", nw, f.name, tw, f.typ, f.tag)
	}
	b.WriteString("}\n")
	g.decls[slot] = b.String()
	return name
}

func generate(root *snode, lang string) string {
	g := &gen{lang: lang, names: map[string]int{}}
	var head string
	if lang == "go" {
		if root.types&^mNull == mObj {
			g.goDecl(root, "Root")
		} else {
			g.names["Root"] = 1
			head = "type Root = " + g.goType(root, "Root", false) + "\n"
		}
	} else {
		if root.types == mObj {
			g.tsDecl(root, "Root")
		} else {
			g.names["Root"] = 1
			head = "export type Root = " + g.tsType(root, "Root") + ";\n"
		}
	}
	parts := g.decls
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, "\n")
}

func renderGen(cfg *config, root *snode, w *bufio.Writer) (string, error) {
	code := generate(root, cfg.gen)
	if !fancy {
		w.WriteString(code)
		return "", nil
	}
	// light syntax colouring
	kw := map[string]bool{"export": true, "interface": true, "type": true, "struct": true}
	for _, line := range strings.SplitAfter(code, "\n") {
		words := strings.SplitAfter(line, " ")
		for i, word := range words {
			t := strings.TrimSpace(word)
			switch {
			case kw[t]:
				w.WriteString(P.Bool + word + P.R)
			case strings.HasPrefix(t, "`"):
				w.WriteString(P.D + word + P.R)
			case i > 0 && kw[strings.TrimSpace(words[i-1])]:
				w.WriteString(P.Warn + word + P.R)
			case strings.HasSuffix(t, ":") || strings.HasSuffix(t, "?:"):
				w.WriteString(P.Key + word + P.R)
			default:
				w.WriteString(P.Accent + word + P.R)
			}
		}
	}
	return fmt.Sprintf("%d %s types generated", len(strings.Split(strings.TrimSpace(code), "\n\n")), cfg.gen), nil
}
