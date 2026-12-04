package main

// Input handling: files, globs, URLs (fetched in parallel) and stdin.

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type source struct {
	name  string
	data  []byte
	err   error
	url   bool
	stdin bool
	took  time.Duration
	done  chan struct{}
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

func ready(name string, data []byte) *source {
	s := &source{name: name, data: data, done: make(chan struct{})}
	close(s.done)
	return s
}

type loader struct {
	client  *http.Client
	headers []string
	sem     chan struct{}
}

func newLoader(cfg *config) *loader {
	return &loader{
		client:  &http.Client{Timeout: time.Duration(cfg.timeout) * time.Second},
		headers: cfg.headers,
		sem:     make(chan struct{}, max(cfg.jobs, 1)),
	}
}

// start begins loading name in the background.
func (l *loader) start(name string) *source {
	s := &source{name: name, url: isURL(name), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		t0 := time.Now()
		if s.url {
			l.sem <- struct{}{}
			s.data, s.err = l.fetch(name)
			<-l.sem
		} else {
			s.data, s.err = os.ReadFile(name)
		}
		s.took = time.Since(t0)
	}()
	return s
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

// expand resolves one command-line input into file names / URLs.
func expand(in string) []string {
	if isURL(in) || !strings.ContainsAny(in, "*?[") {
		return []string{in}
	}
	if _, err := os.Stat(in); err == nil {
		return []string{in}
	}
	if m, err := filepath.Glob(in); err == nil && len(m) > 0 {
		return m
	}
	return []string{in}
}

// gather builds the ordered list of sources and starts loading them.
// stdin is nil when nothing is piped in.
func gather(cfg *config, stdin io.Reader) []*source {
	l := newLoader(cfg)
	var srcs []*source
	readStdin := cfg.pipe
	for _, in := range cfg.inputs {
		if in == "-" {
			readStdin = true
			continue
		}
		for _, name := range expand(in) {
			srcs = append(srcs, l.start(name))
		}
	}
	if len(cfg.inputs) == 0 && stdin != nil {
		readStdin = true
	}
	if readStdin && stdin != nil {
		b, _ := io.ReadAll(stdin)
		cfg.fromStdin = true
		if looksLikeJSON(b) {
			s := ready("stdin", b)
			s.stdin = true
			srcs = append(srcs, s)
		} else {
			b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				for _, name := range expand(line) {
					srcs = append(srcs, l.start(name))
				}
			}
		}
	}
	if cfg.diff != "" {
		cfg.diffSrc = l.start(cfg.diff)
	}
	return srcs
}
