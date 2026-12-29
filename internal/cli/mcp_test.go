package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run the real command router on pipes, including startup and EOF handling.
func TestMCPProcess(t *testing.T) {
	if os.Getenv("TRACK_TEST_MCP") == "1" {
		os.Exit(Run(os.Args[slices.Index(os.Args, "--")+1:]))
	}
}

func mcpProcess(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestMCPProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "TRACK_TEST_MCP=1")
	return cmd
}

type mcpTestClient struct {
	t       *testing.T
	ctx     context.Context
	session *mcp.ClientSession
}

func connectMCP(t *testing.T, args ...string) mcpTestClient {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := mcpProcess(args...)
	cmd.Stderr = os.Stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "track-test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil {
			t.Error(err)
		}
	})
	return mcpTestClient{t, ctx, session}
}

func (c mcpTestClient) call(name string, args map[string]any) map[string]any {
	c.t.Helper()
	out, err := c.session.CallTool(c.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || out.IsError || len(out.Content) != 1 {
		c.t.Fatalf("%s %v: %+v, %v", name, args, out, err)
	}
	text := out.Content[0].(*mcp.TextContent).Text
	result := decodeJSON(c.t, text)
	structured, err := json.Marshal(out.StructuredContent)
	if err != nil || !reflect.DeepEqual(result, decodeJSON(c.t, string(structured))) {
		c.t.Fatalf("%s text differs from structured content: %s vs %v", name, text, out.StructuredContent)
	}
	return result
}

func (c mcpTestClient) reject(name string, args map[string]any, want string) {
	c.t.Helper()
	out, err := c.session.CallTool(c.ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil || !out.IsError || out.StructuredContent != nil || len(out.Content) != 1 {
		c.t.Fatalf("expected %s %v to fail as a tool error; got %+v, %v", name, args, out, err)
	}
	message := out.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(message, want) || strings.Contains(message, os.Getenv("TRACK_VAULT")) {
		c.t.Fatalf("%s %v: unexpected diagnostic %q", name, args, message)
	}
}

func TestMCPStartupDiagnostics(t *testing.T) {
	t.Setenv("TRACK_CONFIG", filepath.Join(t.TempDir(), "absent.yml"))
	t.Setenv("TRACK_VAULT", t.TempDir())
	for _, args := range [][]string{
		{"--vault", "missing", "mcp"}, {"mcp", "--vault", "missing"},
		{"mcp", "--vault="}, {"mcp", "--vault", "a", "--vault", "b"},
		{"mcp", "--path", "/tmp"}, {"mcp", "extra"},
	} {
		var stderr bytes.Buffer
		cmd := mcpProcess(args...)
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err == nil || len(out) != 0 || stderr.Len() == 0 {
			t.Fatalf("%v: stdout %q, stderr %q, err %v", args, out, stderr.String(), err)
		}
	}
}

func TestMCPReadOnlyContract(t *testing.T) {
	root := t.TempDir()
	legacy := "Old body\n\n<!--track\ntitle: Legacy\n-->\n"
	path := linkFixture(t, root, "note/11.md", legacy)
	cache := filepath.Join(t.TempDir(), "no-index")
	t.Setenv("TRACK_CONFIG", filepath.Join(t.TempDir(), "absent.yml"))
	t.Setenv("TRACK_CACHE_DIR", cache)
	t.Setenv("TRACK_VAULT", root)
	c := connectMCP(t, "mcp")
	list, err := c.session.ListTools(c.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		a := tool.Annotations
		if a == nil || !a.ReadOnlyHint || a.OpenWorldHint == nil || *a.OpenWorldHint || tool.OutputSchema == nil {
			t.Fatalf("unexpected tool contract: %+v", tool)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"backlinks", "cite", "inspect_note", "resolve", "search"}) {
		t.Fatalf("tool list: %v", names)
	}
	if _, err := c.session.CallTool(c.ctx, &mcp.CallToolParams{Name: "capture", Arguments: map[string]any{"body": "should not be written"}}); err == nil || !strings.Contains(err.Error(), "unknown tool") {
		t.Fatalf("unregistered write: %v", err)
	}
	c.reject("search", map[string]any{"query": "Old"}, "cache_pending")
	c.reject("resolve", map[string]any{"term": "Legacy"}, "cache_pending")
	c.reject("backlinks", map[string]any{"note_id": 11}, "cache_pending")
	if got := c.call("cite", map[string]any{"note_id": 11}); got["body"] != legacy || got["title"] != "Legacy" || got["pinned"] != false || got["version"] != nil {
		t.Fatalf("exact legacy bytes: %v", got)
	}
	if got := c.call("inspect_note", map[string]any{"note_id": 11}); got["body"] != nil || len(got["versions"].([]any)) != 0 {
		t.Fatalf("legacy inspection: %v", got)
	}
	for _, args := range []map[string]any{
		{"version": ""}, {"version": nil}, {"version": "../../outside"}, {"heading": ""}, {"page": 0}, {"level": 0}, {"start_line": 0}, {"block": ""},
		{"path": path}, {"vault": "other"}, {"note_id": 0}, {"expected_content_hash": ""},
	} {
		if _, ok := args["note_id"]; !ok {
			args["note_id"] = 11
		}
		c.reject("cite", args, "validating")
	}
	c.reject("search", map[string]any{"query": "test", "limit": 51}, "validating")
	c.reject("inspect_note", map[string]any{"note_id": 11, "heading_offset": -1}, "validating")
	assertLinkFile(t, path, legacy)
	for _, absent := range []string{filepath.Join(root, ".track"), cache} {
		if _, err := os.Stat(absent); !os.IsNotExist(err) {
			t.Fatalf("unexpected creation of %s: %v", absent, err)
		}
	}
}

func TestMCPUsesOnlySelectedPublishedIndex(t *testing.T) {
	work, peer, cache := t.TempDir(), t.TempDir(), t.TempDir()
	registry := map[string]string{"work": work, "peer": peer}
	run := func(name string, args ...string) {
		t.Helper()
		if out, code := runWithRegistryCache(t, cache, peer, registry, append([]string{"--vault", name}, args...)...); code != 0 {
			t.Fatalf("%v: %v", args, out)
		}
	}
	target := linkDocument(t, work, "record", "101", "Delta work", "indexed words\n")
	linkDocument(t, work, "page", "102", "One", "[[Delta work]]")
	linkDocument(t, work, "page", "103", "Two", "[[Delta work]]")
	linkDocument(t, peer, "note", "101", "Delta peer", "[[work:Delta work]]")
	run("work", "reindex", "--full")
	run("peer", "reindex", "--full")
	t.Setenv("TRACK_VAULT", peer)
	c := connectMCP(t, "--vault", "work", "mcp")
	got := c.call("search", map[string]any{"query": "Delta", "scope": "title"})
	rows := got["results"].([]any)
	if got["cached"] != true || got["partial"] != false || got["truncated"] != false || len(rows) != 1 || rows[0].(map[string]any)["title"] != "Delta work" || rows[0].(map[string]any)["path"] != nil {
		t.Fatalf("selected results: %v", got)
	}
	c.reject("resolve", map[string]any{"term": "peer:Delta peer"}, "cross-vault")
	if r := c.call("resolve", map[string]any{"term": "work:Delta work"}); r["note_id"] != float64(101) || r["found"] != true {
		t.Fatalf("selected resolution: %v", r)
	}
	if r := c.call("resolve", map[string]any{"term": "Delta peer"}); r["found"] != false || r["note_id"] != nil {
		t.Fatalf("peer resolution: %v", r)
	}
	var ids []int
	for i := 0; i < 2; i++ {
		r := c.call("backlinks", map[string]any{"note_id": 101, "limit": 1, "offset": i})
		if r["external"] != nil || r["truncated"] != (i == 0) || len(r["backlinks"].([]any)) != 1 {
			t.Fatalf("local links: %v", r)
		}
		ids = append(ids, int(r["backlinks"].([]any)[0].(map[string]any)["note_id"].(float64)))
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []int{102, 103}) {
		t.Fatalf("backlinks: %v", ids)
	}
	if err := os.WriteFile(target, []byte("edited outside Track\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := c.call("cite", map[string]any{"note_id": 101}); r["body"] != "edited outside Track\n" {
		t.Fatalf("working body: %v", r)
	}
	query := map[string]any{"query": "indexed words", "scope": "body", "kind": "record"}
	if r := c.call("search", query); len(r["results"].([]any)) != 1 || r["results"].([]any)[0].(map[string]any)["snippet"] != "indexed words" {
		t.Fatalf("old snapshot: %v", r)
	}
	run("work", "search", "--refresh-only")
	if r := c.call("search", query); len(r["results"].([]any)) != 0 {
		t.Fatalf("refresh not visible to next request: %v", r)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	run("work", "search", "--refresh-only")
	r := c.call("search", map[string]any{"query": "Delta", "limit": 1})
	raw, _ := json.Marshal(r)
	if r["partial"] != true || r["cache_used"] != true || bytes.Contains(raw, []byte(work)) {
		t.Fatalf("partial cache: %s", raw)
	}
	c.reject("cite", map[string]any{"note_id": 101}, "missing")
}

func TestMCPInspectAndCite(t *testing.T) {
	root, cache := t.TempDir(), t.TempDir()
	registry := map[string]string{"work": root}
	const original = "# Plan\r\n## Result\r\nfirst  \r\n### Detail\r\nnested\r\n## Result\r\nsecond\r\n"
	path := linkDocument(t, root, "page", "101", "Plan", original)
	attachment := linkFixture(t, root, "input.bin", "\x00\xff")
	save := func(at string) map[string]any {
		t.Helper()
		out, code := runWithRegistryCache(t, cache, root, registry,
			"source", "save", "--id", "101", "--source", "https://example.org/plan",
			"--format", "text/markdown", "--at", at, "--original", attachment)
		if code != 0 {
			t.Fatalf("save: %v", out)
		}
		return out["record"].(map[string]any)
	}
	saved := save("2026-12-27T10:00:00Z")
	version := saved["version"].(string)
	const edited = "## Revision\n\nnew result ^ref\n\n\fsecond page\n"
	if err := os.WriteFile(path, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	save("2026-12-28T10:00:00Z")
	c := connectMCP(t, "mcp", "--vault=work")
	current := c.call("inspect_note", map[string]any{"note_id": 101, "limit": 1})
	next := c.call("inspect_note", map[string]any{"note_id": 101, "version_offset": 1, "limit": 1})
	first := current["versions"].([]any)[0].(map[string]any)
	second := next["versions"].([]any)[0].(map[string]any)
	if current["pinned"] != false || current["line_count"] != float64(5) || current["versions_truncated"] != true || next["versions_truncated"] != false || first["version"] == second["version"] {
		t.Fatalf("version pages: %v, %v", current, next)
	}
	for _, summary := range []map[string]any{first, second} {
		if len(summary) != 3 || summary["version"] == nil || summary["content_hash"] == nil || summary["recorded_at"] == nil {
			t.Fatalf("unexpected summary: %v", summary)
		}
	}
	pinned := c.call("inspect_note", map[string]any{"note_id": 101, "version": version, "heading_offset": 1, "limit": 1})
	section := pinned["headings"].([]any)[0].(map[string]any)
	if pinned["pinned"] != true || pinned["content_hash"] != saved["content_hash"] || pinned["body"] != nil || pinned["headings_truncated"] != true ||
		section["heading"] != "Result" || section["start_line"] != float64(2) || section["end_line"] != float64(5) {
		t.Fatalf("pinned outline: %v", pinned)
	}
	c.reject("cite", map[string]any{"note_id": 101, "version": version, "heading": "Result"}, "exactly once")
	quote := c.call("cite", map[string]any{"note_id": 101, "version": version, "start_line": section["start_line"], "end_line": section["end_line"], "expected_content_hash": pinned["content_hash"]})
	if quote["body"] != "## Result\r\nfirst  \r\n### Detail\r\nnested\r\n" || quote["version"] != version || quote["pinned"] != true || quote["content_hash"] != saved["content_hash"] {
		t.Fatalf("pinned lines: %v", quote)
	}
	for _, tc := range []struct {
		key   string
		value any
		want  string
	}{
		{"heading", "Revision", edited},
		{"block", "ref", "new result ^ref\n"},
		{"page", 2, "second page\n"},
	} {
		if got := c.call("cite", map[string]any{"note_id": 101, tc.key: tc.value}); got["body"] != tc.want {
			t.Fatalf("%s: %v", tc.key, got)
		}
	}
	c.reject("cite", map[string]any{"note_id": 101, "start_line": 1}, "range")
	c.reject("cite", map[string]any{"note_id": 101, "heading": "Revision", "block": "ref"}, "only one")
	c.reject("cite", map[string]any{"note_id": 101, "version": strings.Repeat("0", 64)}, "missing")
	if err := os.WriteFile(path, []byte("line one\n"+strings.Repeat("x", 64<<10)), 0600); err != nil {
		t.Fatal(err)
	}
	c.reject("cite", map[string]any{"note_id": 101, "expected_content_hash": current["content_hash"]}, "content_changed")
	c.reject("cite", map[string]any{"note_id": 101}, "64 KiB")
	if got := c.call("cite", map[string]any{"note_id": 101, "start_line": 1, "end_line": 1}); got["body"] != "line one\n" {
		t.Fatalf("narrowed quote: %v", got)
	}
	linkFixture(t, root, ".track/sources/101/"+version+"/original", "corrupted")
	c.reject("cite", map[string]any{"note_id": 101, "version": version}, "invalid")
	c.reject("inspect_note", map[string]any{"note_id": 101}, "verify")
}

func TestMCPRejectsEscapingSymlinks(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	secret := linkFixture(t, outside, "file.md", "version: 1\ntitle: Other vault\n")
	linkDocument(t, root, "page", "1", "Local", "body")
	linkFixture(t, root, "page/2.md", "another body")
	for _, rel := range []string{"page/3.md", ".track/notes/2.yaml", ".track/sources"} {
		dst := secret
		if rel == ".track/sources" {
			dst = outside
		}
		if err := os.Symlink(dst, filepath.Join(root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TRACK_CONFIG", filepath.Join(t.TempDir(), "absent.yml"))
	t.Setenv("TRACK_VAULT", root)
	t.Setenv("TRACK_CACHE_DIR", t.TempDir())
	c := connectMCP(t, "mcp")
	for _, id := range []int{2, 3} {
		c.reject("cite", map[string]any{"note_id": id}, "unreadable")
		c.reject("inspect_note", map[string]any{"note_id": id}, "unreadable")
	}
	c.reject("inspect_note", map[string]any{"note_id": 1}, "verify")
}

func TestMCPDocumentIdentity(t *testing.T) {
	root := t.TempDir()
	linkFixture(t, root, ".track/config.yml", "extensions: [.md, .markdown]\n")
	linkFixture(t, root, "page/201.markdown", "page body")
	linkFixture(t, root, ".track/notes/201.yaml", "version: 10\ntitle: 'Notes: Index'\nflags: [CONFIDENTIAL]\n")
	linkDocument(t, root, "journal", "20261228", "Journal", "journal body")
	if out, code := runIn(t, root, "search", "--refresh-only"); code != 0 {
		t.Fatal(out)
	}
	c := connectMCP(t, "mcp")
	r := c.call("resolve", map[string]any{"term": "Notes: Index"})
	if r["found"] != true || r["note_id"] != float64(201) {
		t.Fatalf("literal colon: %v", r)
	}
	if r := c.call("cite", map[string]any{"note_id": 201}); r["body"] != "page body" || !reflect.DeepEqual(r["flags"], []any{"CONFIDENTIAL"}) {
		t.Fatalf("configured extension and flags: %v", r)
	}
	if r := c.call("cite", map[string]any{"note_id": 20261228}); r["body"] != "journal body" {
		t.Fatalf("journal: %v", r)
	}
	linkFixture(t, root, "record/201.md", "conflicting owner")
	c.reject("cite", map[string]any{"note_id": 201}, "invalid")
}
