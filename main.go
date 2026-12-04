// jsonAnalytic - explore, search and reshape JSON at native speed.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const version = "2.1.0"

type config struct {
	inputs    []string
	pipe      bool
	recursive bool
	merge     bool
	headers   []string
	timeout   int
	jobs      int

	mode    string
	keys    []string
	query   string
	q       []qseg
	where   []pred
	pattern string
	literal []byte
	re      *regexp.Regexp
	gen     string
	diff    string
	diffSrc *source

	cache        bool
	rk, rv       string
	hasRK, hasRV bool
	sortBy       string
	depth        int
	indent       int
	limit        int
	icase        bool
	count        bool // print just a number
	tally        bool // print value<TAB>count
	raw          bool
	compact      bool
	jsonOut      bool
	brief        bool
	exitCode     bool
	color        string
	quiet        bool
	help, ver    bool
	fromStdin    bool

	// run state
	notes   []string
	matched int  // values found by -q / --find / --grep
	differs bool // --diff found differences
	release func()
}

// hasSel reports whether -q / --where narrow what the modes look at.
func (c *config) hasSel() bool { return c.query != "" }

// selText describes the active selection for summaries and errors.
func (c *config) selText() string {
	s := c.query
	for _, p := range c.where {
		s += " where " + p.src
	}
	return s
}

// note queues a remark for stderr (e.g. "… 120 more keys").
func (c *config) note(format string, args ...any) {
	c.notes = append(c.notes, fmt.Sprintf(format, args...))
}

// prepTmpl compiles a -rk / -rv template: {key}, {value} and \1 become the
// placeholder, \n and \t become real control characters.
func prepTmpl(t string) string {
	return strings.NewReplacer(`\\`, `\`, `\1`, "\x00", "{key}", "\x00", "{value}", "\x00", `\n`, "\n", `\t`, "\t").Replace(t)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] == '\\' || s[i] == '"' {
			return false
		}
	}
	return true
}

func isFlag(s string) bool { return len(s) > 1 && s[0] == '-' }

func parseArgs(args []string) (*config, error) {
	c := &config{timeout: 30, jobs: 8, indent: 2, color: "auto"}
	explicit := ""
	setMode := func(m string) error {
		if explicit != "" && explicit != m {
			return fmt.Errorf("choose a single mode: --%s conflicts with --%s", explicit, m)
		}
		explicit = m
		return nil
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !isFlag(a) {
			c.inputs = append(c.inputs, a)
			continue
		}
		name, inline, hasInline := a, "", false
		if strings.HasPrefix(a, "--") {
			name, inline, hasInline = strings.Cut(a, "=")
		}
		val := func() (string, error) {
			if hasInline {
				return inline, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("option %s needs a value", name)
			}
			i++
			return args[i], nil
		}
		num := func() (int, error) {
			v, err := val()
			if err != nil {
				return 0, err
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return 0, fmt.Errorf("option %s needs a non-negative number, got %q", name, v)
			}
			return n, nil
		}
		multi := func() []string {
			var out []string
			if hasInline {
				out = append(out, inline)
			}
			for i+1 < len(args) && !isFlag(args[i+1]) {
				i++
				out = append(out, args[i])
			}
			return out
		}
		var err error
		switch name {
		case "-i", "--input", "--input_":
			c.inputs = append(c.inputs, multi()...)
		case "-p", "-P", "-pipe", "--pipe", "--PIPE":
			c.pipe = true
		case "-R", "--recursive":
			c.recursive = true
		case "-m", "--merge":
			c.merge = true
		case "-k", "--keys", "--keys_search":
			c.keys = append(c.keys, multi()...)
			if len(c.keys) == 0 {
				return nil, fmt.Errorf("option %s needs at least one key", name)
			}
		case "-c", "--cache", "--create_cache":
			c.cache = true
			switch {
			case hasInline:
				c.cache = inline != "false"
			case i+1 < len(args) && (args[i+1] == "true" || args[i+1] == "false"):
				i++
				c.cache = args[i] == "true"
			}
		case "-rk", "--regex_key", "--regex-key":
			var v string
			if v, err = val(); err == nil {
				c.rk, c.hasRK = prepTmpl(v), v != "false"
			}
		case "-rv", "--regex_value", "--regex-value":
			var v string
			if v, err = val(); err == nil {
				c.rv, c.hasRV = prepTmpl(v), v != "false"
			}
		case "-t", "--tree":
			err = setMode("tree")
		case "-s", "--stats":
			err = setMode("stats")
		case "-S", "--schema", "--paths":
			err = setMode("schema")
		case "-f", "--flat":
			err = setMode("flat")
		case "--pretty":
			err = setMode("pretty")
		case "--minify":
			err = setMode("minify")
		case "-T", "--table":
			err = setMode("table")
		case "--csv":
			err = setMode("csv")
		case "-q", "--query":
			if c.query, err = val(); err == nil {
				c.q, err = parseQuery(c.query)
			}
		case "-w", "--where":
			var v string
			if v, err = val(); err == nil {
				var p pred
				if p, err = parseWhere(v); err == nil {
					c.where = append(c.where, p)
				}
			}
		case "-g", "--grep":
			if c.pattern, err = val(); err == nil {
				c.literal = nil
				err = setMode("find")
			}
		case "-F", "--find":
			if c.pattern, err = val(); err == nil {
				c.literal = nil
				if isASCII(c.pattern) && c.pattern != "" {
					c.literal = []byte(strings.ToLower(c.pattern))
				}
				c.pattern = "(?i)" + regexp.QuoteMeta(c.pattern)
				err = setMode("find")
			}
		case "--gen":
			if c.gen, err = val(); err == nil {
				switch c.gen {
				case "ts", "typescript":
					c.gen = "ts"
				case "go", "golang":
					c.gen = "go"
				default:
					return nil, fmt.Errorf("--gen supports 'ts' or 'go', got %q", c.gen)
				}
				err = setMode("gen")
			}
		case "-d", "--diff":
			if c.diff, err = val(); err == nil {
				err = setMode("diff")
			}
		case "-H", "--header":
			var v string
			if v, err = val(); err == nil {
				c.headers = append(c.headers, v)
			}
		case "--timeout":
			c.timeout, err = num()
		case "-j", "--jobs":
			c.jobs, err = num()
		case "--sort":
			if c.sortBy, err = val(); err == nil && c.sortBy != "name" && c.sortBy != "count" {
				err = fmt.Errorf("--sort supports 'name' or 'count', got %q", c.sortBy)
			}
		case "-D", "--depth":
			c.depth, err = num()
		case "--indent":
			c.indent, err = num()
		case "-n", "--limit":
			c.limit, err = num()
		case "-I", "--ignore-case":
			c.icase = true
		case "--count":
			c.count = true
		case "--tally":
			c.tally = true
		case "-r", "--raw":
			c.raw = true
		case "--compact", "--jsonl":
			c.compact = true
		case "--json":
			c.jsonOut = true
		case "--brief":
			c.brief = true
		case "--exit-code":
			c.exitCode = true
		case "--color", "--colour":
			if c.color, err = val(); err == nil && c.color != "auto" && c.color != "always" && c.color != "never" {
				err = fmt.Errorf("--color supports auto, always or never, got %q", c.color)
			}
		case "--no-color":
			c.color = "never"
		case "--quiet":
			c.quiet = true
		case "-h", "--help", "-?":
			c.help = true
		case "-v", "-V", "--version":
			c.ver = true
		default:
			return nil, fmt.Errorf("unknown option %s (see --help)", a)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(c.where) > 0 && c.query == "" {
		c.query = ".[]" // --where alone filters the items of the root array
		c.q, _ = parseQuery(c.query)
	}
	c.mode = explicit
	if c.mode == "" {
		switch {
		case len(c.keys) > 0:
			c.mode = "values"
		case c.query != "":
			c.mode = "query"
		default:
			c.mode = "keys"
		}
	}
	if c.mode == "find" {
		p := c.pattern
		if c.icase && !strings.HasPrefix(p, "(?i)") {
			p = "(?i)" + p
		}
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("invalid regular expression: %v", err)
		}
		c.re = re
	}
	if c.tally && c.mode != "keys" && c.mode != "values" && c.mode != "query" {
		return nil, fmt.Errorf("--tally works with the key list, -k and -q")
	}
	if c.jsonOut && c.mode != "schema" {
		return nil, fmt.Errorf("--json is only available with --schema")
	}
	return c, nil
}

func helpText() string {
	h, a, d, k, r := P.Head, P.Accent, P.D, P.Key, P.R
	opt := func(flags, desc string) string {
		return fmt.Sprintf("  %s%-26s%s %s\n", k, flags, r, desc)
	}
	var b strings.Builder
	b.WriteString("\n" + logo())
	fmt.Fprintf(&b, "  %sExplore, search and reshape JSON at native speed%s  %sv%s%s\n", d, r, a, version, r)
	fmt.Fprintf(&b, "\n%sUSAGE%s\n  ja [options] <file | folder | glob | URL | -> ...\n  cat list.txt | ja -p [options]\n", h, r)
	fmt.Fprintf(&b, "\n%sINPUT%s\n", h, r)
	b.WriteString(opt("-i, --input X...", "files, folders, globs or URLs (also accepted without -i)"))
	b.WriteString(opt("-R, --recursive", "include subfolders when an input is a folder"))
	b.WriteString(opt("-m, --merge", "treat all inputs as one: a single result for the whole set"))
	b.WriteString(opt("-p, --pipe", "read stdin: raw JSON, or a list of files/URLs (one per line)"))
	b.WriteString(opt("-H, --header 'K: V'", "extra HTTP header (repeatable)"))
	b.WriteString(opt("    --timeout SEC", "HTTP timeout (default 30)"))
	b.WriteString(opt("-j, --jobs N", "inputs loaded in parallel (default 8)"))
	fmt.Fprintf(&b, "\n%sMODES%s %s(default: list every unique key)%s\n", h, r, d, r)
	b.WriteString(opt("-k, --keys K...", "unique values of the given keys (globs allowed: 'user*')"))
	b.WriteString(opt("-t, --tree", "tree view (limit with --depth)"))
	b.WriteString(opt("-s, --stats", "statistics dashboard"))
	b.WriteString(opt("-S, --schema", "every path with its types, counts and optional fields"))
	b.WriteString(opt("-f, --flat", "one 'path = value' line per leaf (grep friendly)"))
	b.WriteString(opt("-q, --query PATH", "select values by path (see PATH SYNTAX)"))
	b.WriteString(opt("-F, --find TEXT", "case-insensitive text search in keys and values"))
	b.WriteString(opt("-g, --grep REGEX", "regex search in keys and values"))
	b.WriteString(opt("-T, --table", "array of objects / JSON Lines as a table (-k picks columns)"))
	b.WriteString(opt("    --csv", "same data as CSV"))
	b.WriteString(opt("    --pretty, --minify", "re-format the document"))
	b.WriteString(opt("    --gen ts|go", "generate TypeScript interfaces or Go structs"))
	b.WriteString(opt("-d, --diff OTHER", "structural diff against another file or URL"))
	fmt.Fprintf(&b, "\n%sSELECT AND COUNT%s\n", h, r)
	b.WriteString(opt("-w, --where 'PATH OP VAL'", "keep only selected items matching: == != < <= > >= ~=regex"))
	b.WriteString(opt("    --count", "print only how many (keys, values, matches, leaves, rows)"))
	b.WriteString(opt("    --tally", "print value<TAB>count for keys, -k values or -q results"))
	b.WriteString(opt("-n, --limit N", "show at most N items (keys, values, matches, rows, top keys)"))
	b.WriteString(opt("-r, --raw", "-q prints strings without quotes or escapes"))
	b.WriteString(opt("    --compact, --jsonl", "-q prints one compact JSON value per line"))
	b.WriteString(opt("    --sort name|count", "sort the key list or a --tally"))
	fmt.Fprintf(&b, "\n%sOPTIONS%s\n", h, r)
	b.WriteString(opt("-c, --cache [true|false]", "write every key/value pair to *_cache.json"))
	b.WriteString(opt("-rk, --regex_key TPL", "template per key:   -rk 'key={key}\\n'"))
	b.WriteString(opt("-rv, --regex_value TPL", "template per value: -rv '{value};'"))
	b.WriteString(opt("-I, --ignore-case", "case-insensitive -k and --grep"))
	b.WriteString(opt("-D, --depth N", "max depth for --tree and --schema"))
	b.WriteString(opt("    --json", "--schema as JSON"))
	b.WriteString(opt("    --brief", "--diff prints only the totals"))
	b.WriteString(opt("    --exit-code", "exit 1 when -q/-F/-g find nothing or --diff finds differences"))
	b.WriteString(opt("    --indent N", "indent for --pretty and -q (default 2)"))
	b.WriteString(opt("    --color MODE", "auto | always | never  (NO_COLOR is honoured)"))
	b.WriteString(opt("    --quiet", "no headers, summaries or notes"))
	b.WriteString(opt("-h, --help   -v, --version", ""))
	fmt.Fprintf(&b, "\n%sPATH SYNTAX%s %s(-q and the left side of --where)%s\n", h, r, d, r)
	for _, e := range [][2]string{
		{".a.b", "member b of member a"},
		{".a[0]", "item 0 of an array"},
		{".a[]  .a[*]  .a.*", "every child of a: array items or object members, one level"},
		{"..x", "every x at any depth"},
		{`.["x.y"]  .a["odd key"]`, "names with dots, spaces or brackets need [\"...\"]"},
	} {
		fmt.Fprintf(&b, "  %s%-26s%s %s\n", k, e[0], r, e[1])
	}
	fmt.Fprintf(&b, "\n%sEXAMPLES%s\n", h, r)
	for _, e := range [][2]string{
		{"ja data.json", "list all keys"},
		{"ja data.json -k name url", "unique values of name and url"},
		{"ja ./folder -k url -m", "every url in every JSON file of a folder"},
		{"ja data.json -q '.users[]' --count", "how many users?"},
		{"ja data.json -q '.users[].role' --tally", "users per role"},
		{"ja data.json -q '.items[]' -w 'price>100' -T", "filter, then tabulate"},
		{"ja https://api.github.com/users/octocat -t", "fetch and show as a tree"},
		{"ja logs.jsonl -F error", "search JSON Lines"},
		{"ja a.json -d b.json --brief", "what changed?"},
		{"cat list_urls.txt | ja -p -s -m", "one dashboard for many URLs"},
	} {
		fmt.Fprintf(&b, "  %s%-46s%s %s# %s%s\n", a, e[0], r, d, e[1], r)
	}
	b.WriteString("\n")
	return b.String()
}

// reportError prints err; syntax errors get a line/column and a snippet.
func reportError(ew io.Writer, src *source, err error) {
	var fe *fileError
	if errors.As(err, &fe) {
		src, err = fe.src, fe.err
	}
	var se *SyntaxError
	if !errors.As(err, &se) || src == nil {
		name := ""
		if src != nil {
			name = src.name + ": "
		}
		fmt.Fprintf(ew, "%s✗ %s%v%s\n", P.Bad, name, err, P.R)
		return
	}
	d := src.data
	line, col := lineCol(d, se.Off)
	fmt.Fprintf(ew, "%s✗ %s:%d:%d: %s%s\n", P.Bad, src.name, line, col, se.Msg, P.R)
	off := min(se.Off, len(d))
	ls := bytes.LastIndexByte(d[:off], '\n') + 1
	le := len(d)
	if i := bytes.IndexByte(d[off:], '\n'); i >= 0 {
		le = off + i
	}
	if off-ls > 60 {
		ls = off - 60
	}
	if le-off > 40 {
		le = off + 40
	}
	snip := strings.Map(func(r rune) rune {
		if r < 0x20 {
			return ' '
		}
		return r
	}, string(bytes.ToValidUTF8(d[ls:le], []byte("?"))))
	caret := width(string(bytes.ToValidUTF8(d[ls:off], []byte("?"))))
	fmt.Fprintf(ew, "  %s│%s %s\n  %s│%s %s%s^%s\n", P.D, P.R, snip, P.D, P.R, strings.Repeat(" ", caret), P.Bad, P.R)
	if hint := formatHint(d); hint != "" && se.Off < 4 {
		fmt.Fprintf(ew, "  %shint: %s%s\n", P.Warn, hint, P.R)
	}
}

// run is the whole program; it is separated from main so tests can drive it.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer, tty bool) int {
	cfg, err := parseArgs(args)
	isTTY = tty
	color := tty
	if os.Getenv("NO_COLOR") != "" {
		color = false
	}
	if os.Getenv("FORCE_COLOR") != "" || os.Getenv("CLICOLOR_FORCE") != "" {
		color = true
	}
	if cfg != nil {
		switch cfg.color {
		case "always":
			color = true
		case "never":
			color = false
		}
	}
	setColors(color)
	w := bufio.NewWriterSize(stdout, 256<<10)
	defer w.Flush()

	if err != nil {
		fmt.Fprintf(stderr, "%s✗ %v%s\n", P.Bad, err, P.R)
		return 2
	}
	if cfg.ver {
		fmt.Fprintf(w, "jsonAnalytic %s\n", version)
		return 0
	}
	if cfg.help || (len(cfg.inputs) == 0 && stdin == nil) {
		w.WriteString(helpText())
		return 0
	}

	srcs := gather(cfg, stdin)
	if len(srcs) == 0 {
		fmt.Fprintf(stderr, "%s✗ no input: give a file, a folder, a URL or pipe something in (see --help)%s\n", P.Bad, P.R)
		return 2
	}
	var cb *cacheBuf
	if cfg.cache && (cfg.mode == "keys" || cfg.mode == "values") {
		cb = &cacheBuf{}
	}
	merged := cfg.merge && mergeable[cfg.mode] && len(srcs) > 1
	chrome := fancy && !cfg.quiet
	plainHeaders := !fancy && !merged && len(srcs) > 1 && !cfg.quiet && !cfg.hasRK && !cfg.hasRV

	// notes flushes queued remarks ("… 40 more keys") to stderr.
	notes := func() {
		w.Flush()
		if !cfg.quiet {
			for _, n := range cfg.notes {
				fmt.Fprintf(stderr, "%s%s%s\n", P.D, n, P.R)
			}
		}
		cfg.notes = cfg.notes[:0]
	}
	footer := func(sum string, bytesIn int64, el time.Duration, inputs int) {
		if !chrome || sum == "" {
			return
		}
		extra := ""
		if inputs > 1 {
			extra = fmt.Sprintf(" · %s inputs · %s", commas(int64(inputs)), human(bytesIn))
		}
		speed := ""
		if sec := el.Seconds(); sec > 0 && bytesIn >= 1<<20 {
			speed = fmt.Sprintf(" · %.0f MB/s", float64(bytesIn)/1048576/sec)
		}
		fmt.Fprintf(w, "%s✓%s %s%s%s · %s%s%s\n", P.Good, P.R, P.D, sum, extra, fdur(el), speed, P.R)
	}

	var (
		shared  runner // the single runner used by --merge
		failed  []string
		okCount int
		allIn   int64
		allEl   time.Duration
	)
	for _, s := range srcs {
		<-s.done
		func() {
			defer cfg.release()
			if s.err != nil {
				reportError(stderr, s, s.err)
				failed = append(failed, s.name)
				return
			}
			if merged {
				// a broken file must not leave half of itself in the totals
				if _, err := Parse(s.data, nopHandler{}); err != nil {
					w.Flush()
					reportError(stderr, s, err)
					failed = append(failed, s.name)
					return
				}
			} else if chrome {
				extra := human(int64(len(s.data)))
				if s.url {
					extra += " · fetched in " + fdur(s.took)
				}
				fmt.Fprintf(w, "\n%s▌%s %s%s%s  %s%s%s\n", P.Accent, P.R, P.B, grad(s.name), P.R, P.D, extra, P.R)
			} else if plainHeaders {
				w.Flush()
				fmt.Fprintf(stderr, "Input: %s\n", s.name)
			}
			scb := cb
			if strings.HasSuffix(s.name, "_cache.json") {
				scb = nil // never build a cache out of a cache
			}
			r := shared
			if r == nil {
				r = newRunner(cfg, w, scb)
				if merged {
					shared = r
				}
			}
			t0 := time.Now()
			err := r.add(s)
			sum := ""
			if err == nil && !merged {
				sum, err = r.finish()
			}
			el := time.Since(t0)
			allIn += int64(len(s.data))
			allEl += el
			if err != nil {
				w.Flush()
				reportError(stderr, s, err)
				failed = append(failed, s.name)
				return
			}
			okCount++
			if !merged {
				footer(sum, int64(len(s.data)), el, 1)
				notes()
			}
		}()
		s.data = nil // let the buffer go before the next input is scanned
		w.Flush()
	}
	if merged && shared != nil {
		t0 := time.Now()
		sum, err := shared.finish()
		if err != nil {
			w.Flush()
			reportError(stderr, nil, err)
			failed = append(failed, "merged output")
		} else {
			footer(sum, allIn, allEl+time.Since(t0), okCount)
		}
		notes()
	}
	if cb != nil && cb.n > 0 {
		w.Flush()
		writeCache(stderr, cfg, cb, srcs)
	}
	if len(srcs) > 1 && !cfg.quiet && (len(failed) > 0 || chrome) {
		w.Flush()
		line := fmt.Sprintf("%d inputs: %d ok", len(srcs), okCount)
		if len(failed) > 0 {
			names := failed
			more := ""
			if len(names) > 5 {
				more = fmt.Sprintf(", … %d more", len(names)-5)
				names = names[:5]
			}
			line += fmt.Sprintf(" · %d failed (%s%s)", len(failed), strings.Join(names, ", "), more)
		}
		fmt.Fprintf(stderr, "%s%s%s\n", P.D, line, P.R)
	}
	switch {
	case len(failed) > 0:
		return 1
	case cfg.exitCode && cfg.mode == "diff" && cfg.differs:
		return 1
	case cfg.exitCode && (cfg.mode == "query" || cfg.mode == "find") && cfg.matched == 0:
		return 1
	}
	return 0
}

func main() {
	tty := initTerm()
	var stdin io.Reader // nil when stdin is an interactive terminal
	if !stdinIsTTY() {
		stdin = os.Stdin
	}
	os.Exit(run(os.Args[1:], stdin, os.Stdout, os.Stderr, tty))
}
