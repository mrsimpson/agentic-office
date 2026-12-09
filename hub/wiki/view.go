package wiki

import (
	"bytes"
	"math"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/mrsimpson/agentic-office/hub/artifacts/check"
)

// The weights of the fields in the search, and the parameters of BM25.
const (
	weightTitle   = 3.0
	weightTags    = 2.0
	weightSummary = 2.0
	weightText    = 1.0
	bm25K1        = 1.2
	bm25B         = 0.75
)

// entry is an artifact of the index.
type entry struct {
	path    string
	desc    check.Description
	sources []string           // the cited sources as clean paths
	terms   map[string]float64 // weighted frequency of each word
	length  float64            // weighted length of the fields
}

// view is the derived view of one repository. It is not safe for concurrent use; the service
// guards it.
type view struct {
	files    map[string]bool   // every file of the repository
	dirs     map[string]int    // every directory with the number of files below it
	entries  map[string]*entry // the described artifacts that are not stubs
	postings map[string]map[string]float64
	totalLen float64
	// ingested holds the ingested date of each target (dec-ingest-state), by ingestKey; ingestAt
	// maps the path of an ingest state to its key.
	ingested map[string]time.Time
	ingestAt map[string]string
}

func newView() *view {
	return &view{files: map[string]bool{}, dirs: map[string]int{}, entries: map[string]*entry{},
		postings: map[string]map[string]float64{}, ingested: map[string]time.Time{}, ingestAt: map[string]string{}}
}

// ingestKey is the key of a target of an ingest state: a session, or a source without a session.
func ingestKey(session, source string) string {
	if session != "" {
		return "session\x00" + session
	}
	return "source\x00" + source
}

// ingestedUntil returns the ingested date that covers a source: the one of its session, or its
// own for a source without a session. It is zero when there is none.
func (v *view) ingestedUntil(e *entry) time.Time {
	if e.desc.Session != "" {
		return v.ingested[ingestKey(e.desc.Session, "")]
	}
	return v.ingested[ingestKey("", e.path)]
}

// queued reports whether a source is in the ingest queue: the hub wrote it at or after the
// ingested date that covers it, or no ingested date covers it. A source without a time counts as
// written at the start of time.
func (v *view) queued(e *entry) bool {
	if !e.desc.Source {
		return false
	}
	until := v.ingestedUntil(e)
	if until.IsZero() {
		return true
	}
	written, _ := time.Parse(time.RFC3339Nano, e.desc.Time)
	return !until.After(written)
}

// set puts the file at p with its content into the view.
func (v *view) set(p string, content []byte) {
	if !v.files[p] {
		v.files[p] = true
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			v.dirs[d]++
		}
	}
	v.drop(p)
	d, ok := check.Describe(p, content)
	if !ok || d.Stub {
		return
	}
	if d.IsIngestState() {
		// An ingest state is not in the index or the search; it only decides the queue.
		if until, err := time.Parse(time.RFC3339Nano, d.IngestedUntil); err == nil {
			k := ingestKey(d.IngestSession, d.IngestSource)
			v.ingested[k], v.ingestAt[p] = until, k
		}
		return
	}
	e := &entry{path: p, desc: d, terms: map[string]float64{}}
	for _, s := range d.Sources {
		e.sources = append(e.sources, cleanPath(s))
	}
	add := func(text string, w float64) {
		for _, t := range words(text) {
			e.terms[t] += w
			e.length += w
		}
	}
	add(d.Title, weightTitle)
	add(strings.Join(d.Tags, " "), weightTags)
	add(d.Summary, weightSummary)
	add(string(bodyOf(p, content)), weightText)
	for t, f := range e.terms {
		if v.postings[t] == nil {
			v.postings[t] = map[string]float64{}
		}
		v.postings[t][p] = f
	}
	v.totalLen += e.length
	v.entries[p] = e
}

// remove takes the file at p out of the view.
func (v *view) remove(p string) {
	if v.files[p] {
		delete(v.files, p)
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			if v.dirs[d]--; v.dirs[d] <= 0 {
				delete(v.dirs, d)
			}
		}
	}
	v.drop(p)
}

// drop takes the entry of p out of the index and the search, and an ingest state at p out of the
// view.
func (v *view) drop(p string) {
	if k, ok := v.ingestAt[p]; ok {
		delete(v.ingestAt, p)
		delete(v.ingested, k)
	}
	e := v.entries[p]
	if e == nil {
		return
	}
	for t := range e.terms {
		delete(v.postings[t], p)
		if len(v.postings[t]) == 0 {
			delete(v.postings, t)
		}
	}
	v.totalLen -= e.length
	delete(v.entries, p)
}

// exists reports whether p is a file of the repository or a directory with files.
func (v *view) exists(p string) bool { return v.files[p] || v.dirs[p] > 0 }

// sorted returns the entries ordered by path.
func (v *view) sorted() []*entry {
	out := make([]*entry, 0, len(v.entries))
	for _, e := range v.entries {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b *entry) int { return strings.Compare(a.path, b.path) })
	return out
}

// hit is a result of a search.
type hit struct {
	e     *entry
	score float64
}

// search ranks the entries that contain a word of the query with BM25 over the weighted fields.
func (v *view) search(query []string) []hit {
	n := float64(len(v.entries))
	if n == 0 {
		return nil
	}
	avg := v.totalLen / n
	if avg <= 0 {
		avg = 1
	}
	scores := map[string]float64{}
	for _, t := range query {
		post := v.postings[t]
		if len(post) == 0 {
			continue
		}
		df := float64(len(post))
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for p, f := range post {
			norm := bm25K1 * (1 - bm25B + bm25B*v.entries[p].length/avg)
			scores[p] += idf * f * (bm25K1 + 1) / (f + norm)
		}
	}
	hits := make([]hit, 0, len(scores))
	for p, s := range scores {
		hits = append(hits, hit{v.entries[p], s})
	}
	slices.SortFunc(hits, func(a, b hit) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return strings.Compare(a.e.path, b.e.path)
	})
	return hits
}

// words splits a text into its words: runs of letters and digits, in lower case.
func words(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// queryWords returns the words of a query, each once.
func queryWords(q string) []string {
	ws := words(q)
	slices.Sort(ws)
	return slices.Compact(ws)
}

// bodyOf returns the content of a file without the front matter of a Markdown file.
func bodyOf(p string, content []byte) []byte {
	if path.Ext(p) != ".md" {
		return content
	}
	rest, ok := bytes.CutPrefix(content, []byte("---\n"))
	if !ok {
		if rest, ok = bytes.CutPrefix(content, []byte("---\r\n")); !ok {
			return content
		}
	}
	for off := 0; off < len(rest); {
		end := bytes.IndexByte(rest[off:], '\n')
		line := rest[off:]
		next := len(rest)
		if end >= 0 {
			line, next = rest[off:off+end], off+end+1
		}
		if string(bytes.TrimRight(line, "\r")) == "---" {
			return rest[next:]
		}
		off = next
	}
	return content
}

// cleanPath returns a path from the top of the repository in its clean form.
func cleanPath(p string) string {
	return strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(p)), "/")
}
