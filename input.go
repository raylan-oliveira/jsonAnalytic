package main

// Input handling: files, folders, globs, URLs and stdin.
//
// Inputs are loaded a few at a time, ahead of the one being processed, and
// released as soon as they have been scanned. A folder with thousands of
// files therefore never sits in memory all at once.

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

type source struct {
	name    string
	data    []byte
	err     error
	url     bool
	stdin   bool
	pending bool // still has to be loaded
	took    time.Duration
	done    chan struct{}
}

const userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

func isURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

func hostOf(u string) string {
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return p.Host
	}
	return u
}

func ready(name string, data []byte, err error) *source {
	s := &source{name: name, data: data, err: err, done: make(chan struct{})}
	close(s.done)
	return s
}

func lazy(name string) *source {
	return &source{name: name, url: isURL(name), pending: true, done: make(chan struct{})}
}

type loader struct {
	client  *http.Client
	headers []string
}

func (l *loader) load(s *source) {
	defer close(s.done)
	t0 := time.Now()
	if s.url {
		s.data, s.err = l.fetch(s.name)
	} else {
		s.data, s.err = os.ReadFile(s.name)
	}
	if s.err == nil {
		s.data, s.err = decode(s.data)
	}
	s.took = time.Since(t0)
}

func (l *loader) fetch(u string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json, */*;q=0.8")
	for _, h := range l.headers {
		if k, v, ok := strings.Cut(h, ":"); ok {
			req.Header.Set(strings.TrimSpace(k), strings.TrimSpace(v))
		}
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %s", resp.Status)
	}
	return body, nil
}

// decode transparently unpacks gzip and converts UTF-16 (what Windows
// PowerShell writes with ">") to UTF-8.
func decode(b []byte) ([]byte, error) {
	switch {
	case len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b:
		zr, err := gzip.NewReader(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("gzip: %v", err)
		}
		out, err := io.ReadAll(zr)
		if err != nil {
			return nil, fmt.Errorf("gzip: %v", err)
		}
		return decode(out)
	case len(b) >= 2 && len(b)%2 == 0 && ((b[0] == 0xFF && b[1] == 0xFE) || (b[0] == 0xFE && b[1] == 0xFF)):
		le := b[0] == 0xFF
		u := make([]uint16, 0, len(b)/2-1)
		for i := 2; i+1 < len(b); i += 2 {
			if le {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i+1])|uint16(b[i])<<8)
			}
		}
		out := make([]byte, 0, len(u))
		for _, r := range utf16.Decode(u) {
			out = utf8.AppendRune(out, r)
		}
		return out, nil
	}
	return b, nil
}

// formatHint recognises common non-JSON files by their first bytes.
func formatHint(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return "this looks like a ZIP archive, not JSON"
	case bytes.HasPrefix(b, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		return "this looks like Zstandard-compressed data; decompress it first"
	case bytes.HasPrefix(b, []byte("BZh")):
		return "this looks like bzip2-compressed data; decompress it first"
	case bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("<")):
		return "this looks like HTML or XML, not JSON"
	}
	return ""
}

func looksLikeJSON(b []byte) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF}), " \t\r\n")
	if len(b) == 0 {
		return false
	}
	if b[0] == '{' || b[0] == '[' || b[0] == '"' {
		return true
	}
	_, err := Parse(b, nopHandler{}) // bare scalars: 42, true, null
	return err == nil
}

type nopHandler struct{}

func (nopHandler) Begin(Kind, []byte, int)         {}
func (nopHandler) End(Kind, []byte, int, int, int) {}
func (nopHandler) Value(Kind, []byte, int, int)    {}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err != nil || fi.Mode()&os.ModeCharDevice != 0
}

var jsonExts = []string{".json", ".jsonl", ".ndjson", ".geojson", ".json.gz", ".jsonl.gz", ".ndjson.gz"}

// isJSONName decides which files a folder scan picks up. Cache files written
// by -c are skipped so they are never counted twice.
func isJSONName(name string) bool {
	l := strings.ToLower(name)
	if strings.HasSuffix(l, "_cache.json") {
		return false
	}
	for _, e := range jsonExts {
		if strings.HasSuffix(l, e) {
			return true
		}
	}
	return false
}

// listDir returns the JSON files of a folder, sorted by name.
func listDir(dir string, recursive bool) ([]string, error) {
	var out []string
	if recursive {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // unreadable entries are skipped
			}
			if !d.IsDir() && isJSONName(d.Name()) {
				out = append(out, p)
			}
			return nil
		})
		return out, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range ents {
		if !e.IsDir() && isJSONName(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

// expand resolves one command-line input into sources: a URL, a file, every
// JSON file of a folder, or the matches of a glob.
func expand(in string, recursive bool) []*source {
	if isURL(in) {
		return []*source{lazy(in)}
	}
	if fi, err := os.Stat(in); err == nil {
		if !fi.IsDir() {
			return []*source{lazy(in)}
		}
		files, err := listDir(in, recursive)
		if err == nil && len(files) == 0 {
			hint := ""
			if !recursive {
				hint = " (use -R to include subfolders)"
			}
			err = errors.New("no JSON files in this folder" + hint)
		}
		if err != nil {
			return []*source{ready(in, nil, err)}
		}
		out := make([]*source, len(files))
		for i, f := range files {
			out[i] = lazy(f)
		}
		return out
	}
	if strings.ContainsAny(in, "*?[") {
		if m, err := filepath.Glob(in); err == nil && len(m) > 0 {
			var out []*source
			for _, f := range m {
				out = append(out, expand(f, recursive)...)
			}
			return out
		}
	}
	return []*source{lazy(in)}
}

// gather builds the ordered list of sources and starts loading them.
// stdin is nil when nothing is piped in.
func gather(cfg *config, stdin io.Reader) []*source {
	l := &loader{client: &http.Client{Timeout: time.Duration(cfg.timeout) * time.Second}, headers: cfg.headers}
	var srcs []*source
	readStdin := cfg.pipe
	for _, in := range cfg.inputs {
		if in == "-" {
			readStdin = true
			continue
		}
		srcs = append(srcs, expand(in, cfg.recursive)...)
	}
	if len(cfg.inputs) == 0 && stdin != nil {
		readStdin = true
	}
	if readStdin && stdin != nil {
		b, _ := io.ReadAll(stdin)
		b, err := decode(b)
		cfg.fromStdin = true
		if err != nil || looksLikeJSON(b) {
			s := ready("stdin", b, err)
			s.stdin = true
			srcs = append(srcs, s)
		} else {
			b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				srcs = append(srcs, expand(line, cfg.recursive)...)
			}
		}
	}
	if cfg.diff != "" {
		cfg.diffSrc = lazy(cfg.diff)
		go l.load(cfg.diffSrc)
	}

	// Load ahead of the consumer, at most `jobs` inputs at a time. The main
	// loop gives a ticket back after it has finished with each source.
	tickets := make(chan struct{}, max(cfg.jobs, 1))
	cfg.release = func() { <-tickets }
	go func() {
		for _, s := range srcs {
			tickets <- struct{}{}
			if s.pending {
				go l.load(s)
			}
		}
	}()
	return srcs
}
