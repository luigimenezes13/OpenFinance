//go:build devauth

package api

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	gocmp "github.com/google/go-cmp/cmp"

	"github.com/luigimenezes13/OpenFinance/src/internal/ledger"
	"github.com/luigimenezes13/OpenFinance/src/internal/mockbank"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres"
	"github.com/luigimenezes13/OpenFinance/src/internal/postgres/postgrestest"
	"github.com/luigimenezes13/OpenFinance/src/internal/user"
)

var update = flag.Bool("update", false, "record the answers instead of comparing them")

// step is one request of a script. {name} in request, body and exec is an id
// that an earlier step saved.
type step struct {
	name    string
	as      string            // user that sends the request
	header  string            // Authorization, instead of as
	request string            // method and path
	body    string            // sent as JSON
	save    map[string]string // name to a field of the answer, like "rules.0.id"
	exec    string            // SQL to run instead of a request
	changed bool              // src answers differently on purpose
}

// TestContract proves that src answers like deprecated. The answers in
// testdata/contract came from the deprecated binary. A step marked as changed
// has two answers, one for each version, and they must differ.
//
// To record deprecated again, or to check the recordings, run its devauth
// binary with the mock provider on a new database and set CONTRACT_URL and
// CONTRACT_DATABASE_URL. Add -update to record.
func TestContract(t *testing.T) {
	a := startAPI(t, "CONTRACT_URL", mockbank.Bank{})
	for _, script := range scripts {
		t.Run(script.name, func(t *testing.T) { a.run(t, script.name, script.steps) })
	}
}

// testAPI is one of the versions, with its database.
type testAPI struct {
	url        string
	db         *sql.DB
	deprecated bool
}

// startAPI starts src with the provider. With CONTRACT_URL it starts nothing,
// and returns the deprecated API at the URL in the variable env.
func startAPI(t *testing.T, env string, provider ledger.Provider) testAPI {
	t.Helper()
	time.Local = time.UTC // the answers show the time zone of the process

	if os.Getenv("CONTRACT_URL") != "" {
		url := os.Getenv(env)
		if url == "" {
			t.Fatalf("%s is not set", env)
		}
		return testAPI{url, openDeprecated(t), true}
	}

	db := postgrestest.New(t)
	srv := httptest.NewServer(newServer(t, db, provider).Handler(nil))
	t.Cleanup(srv.Close)
	return testAPI{srv.URL, db, false}
}

func newServer(t *testing.T, db *sql.DB, provider ledger.Provider) *Server {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	verify, err := user.NewVerifier("client-id", log)
	if err != nil {
		t.Fatalf("user.NewVerifier() error = %v", err)
	}
	return NewServer(ledger.NewStore(db), user.NewStore(db, verify), provider, nil, db.PingContext, log)
}

// run compares the answers of the steps with testdata/contract.
func (a testAPI) run(t *testing.T, name string, steps []step) {
	t.Helper()
	p := &player{url: a.url, db: a.db, saved: map[string]string{}, seen: map[string]string{}}
	same, changed := p.play(t, steps)

	path := filepath.Join("testdata", "contract", name)
	compare(t, path+".txt", same, *update && a.deprecated)
	if a.deprecated {
		compare(t, path+".changed.deprecated.txt", changed, *update)
		return
	}
	compare(t, path+".changed.src.txt", changed, *update)
	requireChanged(t, changed, path+".changed.deprecated.txt")
}

func openDeprecated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), os.Getenv("CONTRACT_DATABASE_URL"))
	if err != nil {
		t.Fatalf("open CONTRACT_DATABASE_URL: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// player sends the steps of one script.
type player struct {
	url   string
	db    *sql.DB
	saved map[string]string // name to id
	seen  map[string]string // uuid to its number
}

// play returns the answers as text, one block for each step.
func (p *player) play(t *testing.T, steps []step) (same, changed []string) {
	t.Helper()
	for _, s := range steps {
		if s.exec != "" {
			if _, err := p.db.ExecContext(t.Context(), p.fill(s.exec)); err != nil {
				t.Fatalf("step %q: %v", s.name, err)
			}
			continue
		}
		block := p.send(t, s)
		if s.changed {
			changed = append(changed, block)
			continue
		}
		same = append(same, block)
	}
	return same, changed
}

func (p *player) send(t *testing.T, s step) string {
	t.Helper()
	method, path, _ := strings.Cut(s.request, " ")
	r, err := http.NewRequestWithContext(t.Context(), method, p.url+p.fill(path), strings.NewReader(p.fill(s.body)))
	if err != nil {
		t.Fatalf("step %q: %v", s.name, err)
	}
	auth := s.header
	if s.as != "" {
		auth = "Bearer " + s.as + "@example.com"
	}
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}

	res, err := http.DefaultTransport.RoundTrip(r) // does not follow redirects
	if err != nil {
		t.Fatalf("step %q: %v", s.name, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("step %q: %v", s.name, err)
	}
	for name, field := range s.save {
		p.saved[name] = find(t, body, field)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n%s", s.name, s.request)
	if auth != "" {
		fmt.Fprintf(&b, " (%s)", auth)
	}
	if s.body != "" {
		fmt.Fprintf(&b, "\n%s", s.body)
	}
	fmt.Fprintf(&b, "\n%d %s", res.StatusCode, res.Header.Get("Content-Type"))
	for _, name := range []string{"Allow", "Location"} {
		if v := res.Header.Get(name); v != "" {
			fmt.Fprintf(&b, "\n%s: %s", name, v)
		}
	}
	fmt.Fprintf(&b, "\n%s", p.normalize(string(body)))
	return b.String()
}

func (p *player) fill(s string) string {
	for name, id := range p.saved {
		s = strings.ReplaceAll(s, "{"+name+"}", id)
	}
	return s
}

// find returns the text at a path of object fields and array indexes.
func find(t *testing.T, body []byte, path string) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("find(%s, %q): %v", body, path, err)
	}
	for key := range strings.SplitSeq(path, ".") {
		switch node := v.(type) {
		case map[string]any:
			v = node[key]
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i >= len(node) {
				t.Fatalf("find(%s, %q): no index %q", body, path, key)
			}
			v = node[i]
		}
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("find(%s, %q) = %v, want a text", body, path, v)
	}
	return s
}

var (
	uuidPattern    = regexp.MustCompile(`[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}`)
	successPattern = regexp.MustCompile(`(?m)^20[01] `)
	timePattern    = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)`)
)

// normalize replaces what changes between runs: each uuid by its order of
// appearance, and each recent date by how many days ago it was.
func (p *player) normalize(body string) string {
	if body == "" {
		return "(no body)"
	}
	body = uuidPattern.ReplaceAllStringFunc(body, func(id string) string {
		if p.seen[id] == "" {
			p.seen[id] = fmt.Sprintf("<uuid %d>", len(p.seen)+1)
		}
		return p.seen[id]
	})
	body = timePattern.ReplaceAllStringFunc(body, func(s string) string {
		at, err := time.Parse(time.RFC3339, s)
		days := time.Since(at).Round(24*time.Hour) / (24 * time.Hour)
		if err != nil || days < 0 || days > 10 {
			return s
		}
		zone := s[strings.LastIndexAny(s, "Z+-"):]
		return fmt.Sprintf("<%d days ago, %s>", days, zone)
	})
	return strings.ReplaceAll(body, "\n", `\n`)
}

func compare(t *testing.T, path string, got []string, record bool) {
	t.Helper()
	if record {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			os.Remove(path)
			return
		}
		if err := os.WriteFile(path, []byte(strings.Join(got, "\n\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if diff := gocmp.Diff(lines(readBlocks(t, path)), lines(got)); diff != "" {
		t.Errorf("answers differ from %s (-recorded +got):\n%s", path, diff)
	}
}

// requireChanged fails when a step marked as changed has no recording from
// deprecated, or has the same answer there.
func requireChanged(t *testing.T, changed []string, path string) {
	t.Helper()
	old := readBlocks(t, path)
	if len(old) != len(changed) {
		t.Fatalf("%s has %d answers, want %d", path, len(old), len(changed))
	}
	for i, block := range changed {
		name := func(s string) string { return cmp.Or(strings.Split(s, "\n")[0], s) }
		if name(old[i]) != name(block) {
			t.Errorf("%s has %q, want %q", path, name(old[i]), name(block))
		}
		if old[i] == block {
			t.Errorf("%q is marked as changed, and both versions answer the same", name(block))
		}
	}
}

func readBlocks(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n\n")
}

func lines(blocks []string) []string {
	return strings.Split(strings.Join(blocks, "\n\n"), "\n")
}
