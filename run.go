package main

// Runners connect a mode to its inputs.
//
// A runner receives sources one at a time (add) and renders when asked
// (finish). Normally every input gets its own runner; with --merge a single
// runner receives every input, so keys, values, statistics, schemas and tables
// describe the whole set of files as if it were one document.

import "bufio"

type runner interface {
	add(src *source) error
	finish() (string, error)
}

// modeFn is a mode that prints as it scans and has nothing to aggregate.
type modeFn func(*config, *source, *bufio.Writer) (string, error)

var streaming = map[string]modeFn{
	"tree": modeTree, "pretty": modePretty, "minify": modePretty, "flat": modeFlat,
	"query": modeQuery, "find": modeFind, "diff": modeDiff,
}

// mergeable lists the modes whose output can describe several inputs at once.
var mergeable = map[string]bool{
	"keys": true, "values": true, "stats": true, "schema": true, "gen": true, "table": true, "csv": true,
}

type fnRunner struct {
	fn  modeFn
	cfg *config
	w   *bufio.Writer
	sum string
}

func (r *fnRunner) add(src *source) error {
	s, err := r.fn(r.cfg, src, r.w)
	r.sum = s
	return err
}

func (r *fnRunner) finish() (string, error) { return r.sum, nil }

func newRunner(cfg *config, w *bufio.Writer, cb *cacheBuf) runner {
	switch cfg.mode {
	case "keys":
		return &keysR{cfg: cfg, w: w, h: &keysH{m: make(map[string]*keyInfo, 64), cache: cb}}
	case "values":
		return newValuesR(cfg, w, cb)
	case "stats":
		return &statsR{cfg: cfg, w: w, h: &statsH{keys: make(map[string]*int, 64)}}
	case "schema", "gen":
		return &schemaR{cfg: cfg, w: w, h: &schemaH{root: &snode{}}}
	case "table", "csv":
		return &tableR{cfg: cfg, w: w, h: newTableH(nil, cfg.keys, cfg.mode == "csv", cfg.limit)}
	}
	return &fnRunner{fn: streaming[cfg.mode], cfg: cfg, w: w}
}

// docs returns what a mode should scan in src: the whole document, or the
// values chosen by -q / --where.
func docs(cfg *config, src *source) ([][]byte, error) {
	if !cfg.hasSel() {
		return [][]byte{src.data}, nil
	}
	return selectRaw(src.data, cfg.q, cfg.where)
}

// sampleOf keeps a short private copy of a value, so it stays valid after the
// input buffer it came from is released.
func sampleOf(raw []byte) []byte {
	if len(raw) > 160 {
		raw = raw[:160]
	}
	return append([]byte(nil), raw...)
}

// clip applies -n to a list length, returning how many to show and how many
// are left out.
func clip(total, limit int) (show, hidden int) {
	if limit > 0 && total > limit {
		return limit, total - limit
	}
	return total, 0
}
