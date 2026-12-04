package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// fancy is true when colours / rich layout are enabled.
var fancy bool

// isTTY is true when stdout is an interactive terminal.
var isTTY bool

type palette struct {
	R, B, D                          string // reset, bold, dim
	Key, Str, Num, Bool, Null, Punct string
	Accent, Good, Warn, Bad          string
	Path, Idx, Hit, Head             string
}

// P holds the active palette; every field is "" when colours are off, so
// writers can use it unconditionally.
var P palette

var rainbow = []string{""}

type rgb [3]int

var (
	cTeal  = rgb{148, 226, 213}
	cBlue  = rgb{137, 180, 250}
	cMauve = rgb{203, 166, 247}
	cPink  = rgb{245, 194, 231}
	cPeach = rgb{250, 179, 135}
)

func fg(c rgb) string { return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c[0], c[1], c[2]) }

func setColors(on bool) {
	fancy = on
	if !on {
		P = palette{}
		rainbow = []string{""}
		return
	}
	P = palette{
		R: "\x1b[0m", B: "\x1b[1m", D: fg(rgb{108, 112, 134}),
		Key:    fg(cBlue),
		Str:    fg(rgb{166, 227, 161}),
		Num:    fg(cPeach),
		Bool:   fg(cMauve),
		Null:   fg(rgb{243, 139, 168}),
		Punct:  fg(rgb{127, 132, 156}),
		Accent: fg(cTeal),
		Good:   fg(rgb{166, 227, 161}),
		Warn:   fg(rgb{249, 226, 175}),
		Bad:    fg(rgb{243, 139, 168}),
		Path:   fg(rgb{180, 190, 254}),
		Idx:    fg(rgb{116, 199, 236}),
		Hit:    "\x1b[1;38;2;30;30;46;48;2;249;226;175m",
		Head:   "\x1b[1m" + fg(cPink),
	}
	rainbow = []string{
		fg(rgb{243, 139, 168}), fg(cPeach), fg(rgb{249, 226, 175}),
		fg(rgb{166, 227, 161}), fg(cTeal), fg(cBlue), fg(cMauve),
	}
}

func kindColor(k Kind) string {
	switch k {
	case KStr:
		return P.Str
	case KNum:
		return P.Num
	case KBool:
		return P.Bool
	case KNull:
		return P.Null
	}
	return P.Punct
}

func lerp(a, b rgb, t float64) rgb {
	return rgb{
		a[0] + int(float64(b[0]-a[0])*t),
		a[1] + int(float64(b[1]-a[1])*t),
		a[2] + int(float64(b[2]-a[2])*t),
	}
}

// multiLerp interpolates across several colour stops.
func multiLerp(stops []rgb, t float64) rgb {
	if len(stops) == 1 {
		return stops[0]
	}
	if t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	x := t * float64(len(stops)-1)
	i := int(x)
	return lerp(stops[i], stops[i+1], x-float64(i))
}

var brand = []rgb{cTeal, cBlue, cMauve, cPink}

// grad paints s with a horizontal gradient.
func grad(s string, stops ...rgb) string {
	if !fancy {
		return s
	}
	if len(stops) == 0 {
		stops = brand
	}
	n := utf8.RuneCountInString(s)
	var b strings.Builder
	i := 0
	for _, r := range s {
		t := 0.0
		if n > 1 {
			t = float64(i) / float64(n-1)
		}
		if r != ' ' {
			b.WriteString(fg(multiLerp(stops, t)))
		}
		b.WriteRune(r)
		i++
	}
	b.WriteString(P.R)
	return b.String()
}

var eighths = []string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// bar renders a horizontal bar exactly w cells wide.
func bar(frac float64, w int) string {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	units := int(frac*float64(w)*8 + 0.5)
	if units == 0 && frac > 0 {
		units = 1
	}
	full, part := units/8, units%8
	var b strings.Builder
	for i := 0; i < full; i++ {
		if fancy {
			b.WriteString(fg(multiLerp(brand, float64(i)/float64(max(w-1, 1)))))
		}
		b.WriteString("█")
	}
	used := full
	if part > 0 && full < w {
		if fancy {
			b.WriteString(fg(multiLerp(brand, float64(full)/float64(max(w-1, 1)))))
		}
		b.WriteString(eighths[part])
		used++
	}
	b.WriteString(P.R)
	b.WriteString(strings.Repeat(" ", w-used))
	return b.String()
}

// section returns a gradient section heading.
func section(title string) string {
	w := min(cols(), 72)
	fill := w - width(title) - 5
	if fill < 3 {
		fill = 3
	}
	return "\n" + grad("━━ "+title+" "+strings.Repeat("━", fill)) + "\n"
}

func cols() int {
	if w := termWidth(); w > 20 {
		return w
	}
	if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n > 20 {
		return n
	}
	return 100
}

func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := false
	if n < 0 {
		neg = true
		s = s[1:]
	}
	if len(s) <= 3 {
		if neg {
			return "-" + s
		}
		return s
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	pre := len(s) % 3
	if pre > 0 {
		b.WriteString(s[:pre])
	}
	for i := pre; i < len(s); i += 3 {
		if b.Len() > 0 && !(neg && b.Len() == 1) {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func human(n int64) string {
	const k = 1024.0
	f := float64(n)
	switch {
	case f < k:
		return fmt.Sprintf("%d B", n)
	case f < k*k:
		return fmt.Sprintf("%.1f KB", f/k)
	case f < k*k*k:
		return fmt.Sprintf("%.1f MB", f/k/k)
	}
	return fmt.Sprintf("%.2f GB", f/k/k/k)
}

func fdur(d time.Duration) string {
	switch {
	case d <= 0:
		return "<1ms"
	case d < time.Millisecond:
		return fmt.Sprintf("%dµs", d.Microseconds())
	case d < time.Second:
		return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000)
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func fnum(f float64) string {
	if f == float64(int64(f)) && f > -1e15 && f < 1e15 {
		return commas(int64(f))
	}
	return strconv.FormatFloat(f, 'g', 6, 64)
}

func runeW(r rune) int {
	switch {
	case r < 0x20:
		return 0
	case r < 0x300:
		return 1
	case r <= 0x36F: // combining marks
		return 0
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	case r == 0x200B || r == 0x200D || r == 0xFE0F:
		return 0
	}
	return 1
}

// width is the number of terminal cells s occupies (no ANSI codes expected).
func width(s string) int {
	n := 0
	for _, r := range s {
		n += runeW(r)
	}
	return n
}

// fit truncates s to at most w cells, adding an ellipsis when cut.
func fit(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if width(s) <= w {
		return s
	}
	n := 0
	for i, r := range s {
		rw := runeW(r)
		if n+rw > w-1 {
			return s[:i] + "…"
		}
		n += rw
	}
	return s
}

func padR(s string, w int) string {
	if d := w - width(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return s
}

func padL(s string, w int) string {
	if d := w - width(s); d > 0 {
		return strings.Repeat(" ", d) + s
	}
	return s
}

// oneLine replaces control characters so s is safe inside a table/row.
func oneLine(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) < 0 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}

// typesOf renders a kind bitmask, returning the coloured and plain forms.
func typesOf(mask uint8) (colored, plain string) {
	var cb, pb strings.Builder
	for k := KStr; ; {
		if mask&(1<<k) != 0 {
			if pb.Len() > 0 {
				cb.WriteString(P.Punct + "|" + P.R)
				pb.WriteByte('|')
			}
			cb.WriteString(kindColor(k) + kindName[k] + P.R)
			pb.WriteString(kindName[k])
		}
		// order: string, number, bool, object, array, null
		switch k {
		case KStr:
			k = KNum
		case KNum:
			k = KBool
		case KBool:
			k = KObj
		case KObj:
			k = KArr
		case KArr:
			k = KNull
		default:
			return cb.String(), pb.String()
		}
	}
}

var logoGlyphs = map[rune][3]string{
	'j': {"  ╻", "  ┃", "┗━┛"},
	's': {"┏━┓", "┗━┓", "┗━┛"},
	'o': {"┏━┓", "┃ ┃", "┗━┛"},
	'n': {"┏┓╻", "┃┗┫", "╹ ╹"},
	'a': {"┏━┓", "┣━┫", "╹ ╹"},
	'l': {"╻  ", "┃  ", "┗━╸"},
	'y': {"╻ ╻", "┗┳┛", " ╹ "},
	't': {"╺┳╸", " ┃ ", " ╹ "},
	'i': {"╻", "┃", "╹"},
	'c': {"┏━╸", "┃  ", "┗━╸"},
}

func logo() string {
	var rows [3]string
	for _, r := range "jsonanalytic" {
		g := logoGlyphs[r]
		for i := range rows {
			rows[i] += g[i] + " "
		}
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString("  " + grad(r) + "\n")
	}
	return b.String()
}
