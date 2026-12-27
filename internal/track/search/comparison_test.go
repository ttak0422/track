package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/store"
)

// Opt in with a CLI built from this checkout. Normal tests and Track itself
// need neither a prebuilt binary nor ripgrep. See docs/adr/0089-search-comparison.md.
func TestBodySearchComparison(t *testing.T) {
	cli := os.Getenv("TRACK_COMPARE_CLI")
	if cli == "" {
		t.Skip("set TRACK_COMPARE_CLI to the absolute path of the track binary")
	}
	if !filepath.IsAbs(cli) {
		t.Fatal("TRACK_COMPARE_CLI must be absolute")
	}

	cfg, cases := comparisonVault(t)
	run := func(t *testing.T, args ...string) Page {
		t.Helper()
		out, err := exec.Command(cli, append([]string{"search"}, args...)...).Output()
		if err != nil {
			t.Fatalf("track search %v: %v %s", args, err, out)
		}
		var reply struct {
			Page
			ReadState         store.ReadState `json:"read_state"`
			Pending           bool            `json:"cache_pending"`
			Refreshed, Cached bool
		}
		if err := json.Unmarshal(out, &reply); err != nil || reply.ReadState.Partial || reply.Pending || (!reply.Refreshed && !reply.Cached) {
			t.Fatalf("incomplete CLI response: %s (%v)", out, err)
		}
		return reply.Page
	}
	start := time.Now()
	run(t, "--refresh-only")
	cold := time.Since(start)
	db, err := os.Stat(cfg.DBPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("main database bytes=%d", db.Size())
	unchanged := searchMedian(func() { run(t, "--refresh-only") })

	s, err := store.OpenSearchSnapshot(cfg.DBPath, cfg.LinkFormat)
	if err != nil || s == nil {
		t.Fatalf("open snapshot: %v", err)
	}
	for _, c := range cases {
		t.Run(c.term, func(t *testing.T) {
			candidates := c.compare(t, s, cfg.NoteDir())
			args := []string{"--cached", "--scope", "body", "--query", c.term}
			var page Page
			latency := searchMedian(func() { page = run(t, args...) })
			ids := resultIDs(page.Results)
			if !slices.Equal(ids, candidates[:min(len(candidates), DefaultLimit)]) || page.Truncated != (len(candidates) > DefaultLimit) {
				t.Fatalf("CLI page %v (truncated=%v) does not follow SQLite order and limit", ids, page.Truncated)
			}
			kept := 0
			for _, id := range ids {
				if slices.Contains(c.want, id) {
					kept++
				}
			}
			t.Logf("CLI candidates=%d visible=%d retained=%d median=%v", len(candidates), len(ids), kept, latency)
			if page.Truncated {
				all := run(t, append(args, "--limit", strconv.Itoa(len(candidates)))...)
				if all.Truncated || !slices.Equal(resultIDs(all.Results), candidates) {
					t.Fatal("a wider retry failed to recover the complete candidate list")
				}
			}
		})
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Keep writes outside the timed interval and verify each publication.
	original, err := os.ReadFile(cfg.NotePath(1))
	if err != nil {
		t.Fatal(err)
	}
	var edits []time.Duration
	for i := 0; i < 11; i++ {
		word := fmt.Sprintf("revision%02d", i)
		if err := os.WriteFile(cfg.NotePath(1), append(original, word+"\n"...), 0600); err != nil {
			t.Fatal(err)
		}
		ts := time.Unix(1800000000+int64(i), 0)
		if err := os.Chtimes(cfg.NotePath(1), ts, ts); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		run(t, "--refresh-only")
		edits = append(edits, time.Since(start))
		if got := resultIDs(run(t, "--cached", "--scope", "body", "--query", word).Results); !slices.Equal(got, []int64{1}) {
			t.Fatalf("stale edit %d: %v", i, got)
		}
	}
	slices.Sort(edits)
	t.Logf("refresh-only cold=%v unchanged=%v one-edit=%v", cold, unchanged, edits[len(edits)/2])
}

const comparisonPages = 1024

type bodySample struct {
	term, line string
	every      int64
	exact      bool
	want       []int64
}

func comparisonVault(t *testing.T) (*config.Config, []bodySample) {
	t.Helper()
	// A TRACK_VAULT override alone would still search registered vaults.
	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "TRACK_") {
			t.Setenv(name, "")
		}
	}
	root := t.TempDir()
	t.Setenv("TRACK_CONFIG", filepath.Join(root, "config.yml"))
	t.Setenv("TRACK_CACHE_DIR", filepath.Join(root, "cache"))
	t.Setenv("TRACK_VAULT", filepath.Join(root, "vault"))
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.EnsureVaultSkeleton(); err != nil {
		t.Fatal(err)
	}

	// Generate the expected IDs independently of the three matchers. More
	// recent pages have higher IDs. Use unrelated filler of varying lengths
	// so BM25 and recency have meaningful opportunities to disagree.
	cases := []bodySample{
		{term: "京", line: "東京都の地図", every: 4},
		{term: "検索", line: "検索の条件", every: 5},
		{term: "備忘録", line: "日次備忘録の共有", every: 9},
		{term: "承認済み", line: "承認済み", every: 31, exact: true},
		{term: "未発見", every: comparisonPages + 1},
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	totalBytes := 0
	for id := int64(comparisonPages); id >= 1; id-- {
		body := strings.Repeat("Track の作業メモを Neovim で開き、変更履歴と実行ログを確認しました。\n", 12+int(id%11))
		for i := range cases {
			c := &cases[i]
			if id%c.every == 0 {
				body += c.line + "\n"
				c.want = append(c.want, id)
			} else if c.exact && id%3 == 0 {
				// Frequent substrings outrank genuine whole-line hits.
				body += strings.Repeat("承認済み一覧\n", 3)
			}
		}
		totalBytes += len(body)
		write(cfg.NotePath(id), body)
		write(cfg.MetadataPath(id), fmt.Sprintf("version: 10\ntitle: Page %d\n", id))
		ts := time.Unix(1700000000+id, 0)
		if err := os.Chtimes(cfg.NotePath(id), ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d pages, %d body bytes", comparisonPages, totalBytes)
	return cfg, cases
}

func (c bodySample) compare(t *testing.T, s *store.Store, dir string) []int64 {
	t.Helper()
	query := store.SearchQuery{Text: c.term}
	groups := store.BodyGroups(c.term)
	// All terms are uncased Japanese. The exact case is a whole line,
	// not an extra search operator in the CLI.
	exactLine := func(body string) bool { return strings.Contains("\n"+body+"\n", "\n"+c.term+"\n") }
	sqlite := func() []int64 {
		var rows []store.SearchResult
		var err error
		if store.BodyQueryUsesFTS(c.term) {
			rows, err = s.SearchBodyFTS(query, comparisonPages)
		} else {
			rows, err = s.ScanCachedLiteral(query, comparisonPages)
		}
		if err != nil {
			t.Fatal(err)
		}
		return resultIDs(rows)
	}
	candidates := sqlite()
	measure := func(name string, get func() []int64) {
		t.Helper()
		var ids []int64
		median := searchMedian(func() { ids = get() })
		first := slices.Clone(ids[:min(10, len(ids))])
		overlap := 0
		for _, id := range first {
			if slices.Contains(c.want[:min(10, len(c.want))], id) {
				overlap++
			}
		}
		slices.Sort(ids)
		slices.Reverse(ids)
		if !slices.Equal(ids, c.want) {
			t.Fatalf("%s %s: got %v, want %v", name, c.term, ids, c.want)
		}
		t.Logf("%s n=%d top10-overlap=%d first=%v median=%v", name, len(ids), overlap, first, median)
	}
	measure("sqlite", func() []int64 {
		ids := sqlite()
		if !c.exact {
			return ids
		}
		return slices.DeleteFunc(ids, func(id int64) bool {
			body, err := s.CachedBody(id)
			if err != nil {
				t.Fatal(err)
			}
			return !exactLine(body)
		})
	})
	measure("go", func() []int64 {
		rows, err := s.ScanCachedBodies(query, comparisonPages, func(body string) bool {
			if c.exact {
				return exactLine(body)
			}
			return bodyMatchesAnyGroup(body, groups)
		})
		if err != nil {
			t.Fatal(err)
		}
		return resultIDs(rows)
	})
	measure("rg", func() []int64 { return ripgrepIDs(t, dir, c.term, c.exact) })
	return candidates
}

func resultIDs(rows []store.SearchResult) []int64 {
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.NoteID
	}
	return ids
}

func searchMedian(run func()) time.Duration {
	run() // untimed warm-up
	var times [11]time.Duration
	for i := range times {
		start := time.Now()
		run()
		times[i] = time.Since(start)
	}
	slices.Sort(times[:])
	return times[len(times)/2]
}

func ripgrepIDs(t *testing.T, dir, term string, exact bool) []int64 {
	t.Helper()
	args := []string{"--no-config", "--no-ignore", "--hidden", "--fixed-strings", "--case-sensitive", "--files-with-matches", "--null", "--glob", "*.md"}
	if exact {
		args = append(args, "--line-regexp")
	}
	cmd := exec.Command("rg", append(args, "--", term, ".")...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for name := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(string(name)), ".md"), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// ripgrep's parallel traversal has no relevance order. Use the same
	// tie-break as the cached Go scan, which is descending ID in this corpus.
	slices.Sort(ids)
	slices.Reverse(ids)
	return ids
}
