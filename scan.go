package main

// A single-pass, zero-allocation JSON scanner.
//
// It never builds a DOM: it walks the raw bytes once and reports what it sees
// to a Handler using offsets into the original buffer. Every mode of the tool
// (keys, tree, stats, query, ...) is just a different Handler.

import (
	"bytes"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

type Kind uint8

const (
	KNull Kind = iota
	KBool
	KNum
	KStr
	KObj
	KArr
)

var kindName = [...]string{"null", "bool", "number", "string", "object", "array"}

// Handler receives scan events. key is the raw member name (without quotes,
// escapes untouched) and is nil for array elements and root values.
// Offsets index into the buffer given to Parse; strings include their quotes.
type Handler interface {
	Begin(k Kind, key []byte, off int)
	End(k Kind, key []byte, off, end, n int)
	Value(k Kind, key []byte, off, end int)
}

type SyntaxError struct {
	Off int
	Msg string
}

func (e *SyntaxError) Error() string { return e.Msg }

const maxDepth = 10000

type scanner struct {
	d     []byte
	i     int
	h     Handler
	depth int
}

// Parse scans every top-level value in d (plain JSON, JSON Lines or
// concatenated JSON) and returns how many root values it found.
func Parse(d []byte, h Handler) (int, error) {
	s := scanner{d: d, h: h}
	if len(d) >= 3 && d[0] == 0xEF && d[1] == 0xBB && d[2] == 0xBF {
		s.i = 3
	}
	roots := 0
	for {
		s.ws()
		if s.i >= len(d) {
			break
		}
		if err := s.value(nil); err != nil {
			return roots, err
		}
		roots++
	}
	if roots == 0 {
		return 0, &SyntaxError{0, "empty input (no JSON value found)"}
	}
	return roots, nil
}

func (s *scanner) fail(msg string) error { return &SyntaxError{s.i, msg} }

func (s *scanner) ws() {
	d, i := s.d, s.i
	for i < len(d) {
		c := d[i]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			i++
			continue
		}
		break
	}
	s.i = i
}

// str consumes a string; s.i must be on the opening quote.
func (s *scanner) str() error {
	d := s.d
	i := s.i + 1
	// short strings: plain byte loop
	lim := i + 24
	if lim > len(d) {
		lim = len(d)
	}
	for i < lim {
		c := d[i]
		if c == '"' {
			s.i = i + 1
			return nil
		}
		if c == '\\' {
			i += 2
			continue
		}
		i++
	}
	// long strings: vectorised search
	for i < len(d) {
		j := bytes.IndexByte(d[i:], '"')
		if j < 0 {
			break
		}
		i += j
		n := 0
		for k := i - 1; k > s.i && d[k] == '\\'; k-- {
			n++
		}
		if n&1 == 0 {
			s.i = i + 1
			return nil
		}
		i++
	}
	return s.fail("unterminated string")
}

func (s *scanner) value(key []byte) error {
	d := s.d
	if s.i >= len(d) {
		return s.fail("unexpected end of input")
	}
	c := d[s.i]
	switch c {
	case '{':
		start := s.i
		s.i++
		if s.depth++; s.depth > maxDepth {
			return s.fail("nesting too deep")
		}
		s.h.Begin(KObj, key, start)
		n := 0
		s.ws()
		if s.i < len(d) && d[s.i] == '}' {
			s.i++
		} else {
			for {
				s.ws()
				if s.i >= len(d) || d[s.i] != '"' {
					return s.fail("expected a string key")
				}
				ks := s.i + 1
				if err := s.str(); err != nil {
					return err
				}
				ke := s.i - 1
				s.ws()
				if s.i >= len(d) || d[s.i] != ':' {
					return s.fail("expected ':' after key")
				}
				s.i++
				s.ws()
				if err := s.value(d[ks:ke]); err != nil {
					return err
				}
				n++
				s.ws()
				if s.i >= len(d) {
					return s.fail("unexpected end of input inside object")
				}
				if d[s.i] == ',' {
					s.i++
					continue
				}
				if d[s.i] == '}' {
					s.i++
					break
				}
				return s.fail("expected ',' or '}'")
			}
		}
		s.depth--
		s.h.End(KObj, key, start, s.i, n)
		return nil
	case '[':
		start := s.i
		s.i++
		if s.depth++; s.depth > maxDepth {
			return s.fail("nesting too deep")
		}
		s.h.Begin(KArr, key, start)
		n := 0
		s.ws()
		if s.i < len(d) && d[s.i] == ']' {
			s.i++
		} else {
			for {
				s.ws()
				if err := s.value(nil); err != nil {
					return err
				}
				n++
				s.ws()
				if s.i >= len(d) {
					return s.fail("unexpected end of input inside array")
				}
				if d[s.i] == ',' {
					s.i++
					continue
				}
				if d[s.i] == ']' {
					s.i++
					break
				}
				return s.fail("expected ',' or ']'")
			}
		}
		s.depth--
		s.h.End(KArr, key, start, s.i, n)
		return nil
	case '"':
		start := s.i
		if err := s.str(); err != nil {
			return err
		}
		s.h.Value(KStr, key, start, s.i)
		return nil
	case 't':
		if bytes.HasPrefix(d[s.i:], []byte("true")) {
			s.h.Value(KBool, key, s.i, s.i+4)
			s.i += 4
			return nil
		}
	case 'f':
		if bytes.HasPrefix(d[s.i:], []byte("false")) {
			s.h.Value(KBool, key, s.i, s.i+5)
			s.i += 5
			return nil
		}
	case 'n':
		if bytes.HasPrefix(d[s.i:], []byte("null")) {
			s.h.Value(KNull, key, s.i, s.i+4)
			s.i += 4
			return nil
		}
	default:
		if c == '-' || (c >= '0' && c <= '9') {
			start := s.i
			i := s.i + 1
			for i < len(d) {
				x := d[i]
				if (x >= '0' && x <= '9') || x == '.' || x == 'e' || x == 'E' || x == '+' || x == '-' {
					i++
					continue
				}
				break
			}
			if c == '-' && i == start+1 {
				return s.fail("invalid number")
			}
			s.i = i
			s.h.Value(KNum, key, start, i)
			return nil
		}
	}
	if c < 0x20 || c > 0x7e {
		return s.fail(fmt.Sprintf("unexpected byte 0x%02x", c))
	}
	return s.fail(fmt.Sprintf("unexpected character '%c'", c))
}

// lineCol converts a byte offset to 1-based line/column.
func lineCol(d []byte, off int) (line, col int) {
	if off > len(d) {
		off = len(d)
	}
	line = 1 + bytes.Count(d[:off], []byte{'\n'})
	col = off - bytes.LastIndexByte(d[:off], '\n')
	return
}

// unesc decodes JSON escapes of a string body (no surrounding quotes).
// It returns the input untouched when there is nothing to decode.
func unesc(s []byte) []byte {
	if bytes.IndexByte(s, '\\') < 0 {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			out = append(out, c)
			continue
		}
		i++
		switch s[i] {
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case 'r':
			out = append(out, '\r')
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case '/', '\\', '"':
			out = append(out, s[i])
		case 'u':
			if i+4 >= len(s) {
				out = append(out, '\\', 'u')
				continue
			}
			r, ok := hex4(s[i+1 : i+5])
			if !ok {
				out = append(out, '\\', 'u')
				continue
			}
			i += 4
			if utf16.IsSurrogate(r) && i+6 < len(s) && s[i+1] == '\\' && s[i+2] == 'u' {
				if r2, ok := hex4(s[i+3 : i+7]); ok {
					if dec := utf16.DecodeRune(r, r2); dec != utf8.RuneError {
						r = dec
						i += 6
					}
				}
			}
			out = utf8.AppendRune(out, r)
		default:
			out = append(out, '\\', s[i])
		}
	}
	return out
}

func hex4(b []byte) (rune, bool) {
	var r rune
	for _, c := range b {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			r |= rune(c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return r, true
}

// appendCompact appends raw JSON to dst with insignificant whitespace removed.
func appendCompact(dst, raw []byte) []byte {
	if len(raw) == 0 || (raw[0] != '{' && raw[0] != '[') {
		return append(dst, raw...)
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch c {
		case ' ', '\n', '\r', '\t':
		case '"':
			j := i + 1
			for j < len(raw) && raw[j] != '"' {
				if raw[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(raw) {
				j = len(raw) - 1
			}
			dst = append(dst, raw[i:j+1]...)
			i = j
		default:
			dst = append(dst, c)
		}
	}
	return dst
}

// ---------------------------------------------------------------- paths

type seg struct {
	key []byte // nil => array index
	idx int
}

type pframe struct {
	arr  bool
	idx  int
	plen int
}

// pathT tracks the jq-style path (.a.b[0].c) of the value being visited.
type pathT struct {
	buf  []byte
	fr   []pframe
	segs []seg
}

// sel must be called first in Begin/Value: it makes buf/segs describe the
// value about to be visited.
func (p *pathT) sel(key []byte) {
	n := len(p.fr)
	if n == 0 {
		p.buf = p.buf[:0]
		p.segs = p.segs[:0]
		return
	}
	f := &p.fr[n-1]
	p.buf = p.buf[:f.plen]
	if f.arr {
		if f.plen == 0 {
			p.buf = append(p.buf, '.')
		}
		p.buf = append(p.buf, '[')
		p.buf = appendInt(p.buf, f.idx)
		p.buf = append(p.buf, ']')
		p.segs = append(p.segs[:n-1], seg{idx: f.idx})
	} else {
		p.buf = appendKeySel(p.buf, key)
		p.segs = append(p.segs[:n-1], seg{key: key, idx: -1})
	}
}

func (p *pathT) push(arr bool) { p.fr = append(p.fr, pframe{arr: arr, plen: len(p.buf)}) }

// pop closes the current container; afterwards buf is that container's path.
func (p *pathT) pop() {
	n := len(p.fr) - 1
	p.buf = p.buf[:p.fr[n].plen]
	p.fr = p.fr[:n]
	p.segs = p.segs[:n]
	p.adv()
}

// adv moves to the next sibling.
func (p *pathT) adv() {
	if n := len(p.fr); n > 0 {
		p.fr[n-1].idx++
	}
}

func (p *pathT) bytes() []byte {
	if len(p.buf) == 0 {
		return []byte{'.'}
	}
	return p.buf
}

func appendInt(b []byte, n int) []byte {
	if n < 10 {
		return append(b, byte('0'+n))
	}
	var t [20]byte
	i := len(t)
	for n > 0 {
		i--
		t[i] = byte('0' + n%10)
		n /= 10
	}
	return append(b, t[i:]...)
}

func isIdent(k []byte) bool {
	if len(k) == 0 {
		return false
	}
	for i, c := range k {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c >= 0x80:
		case c >= '0' && c <= '9':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func appendKeySel(b, key []byte) []byte {
	if isIdent(key) {
		b = append(b, '.')
		return append(b, key...)
	}
	if len(b) == 0 {
		b = append(b, '.')
	}
	b = append(b, '[', '"')
	b = append(b, key...)
	return append(b, '"', ']')
}
