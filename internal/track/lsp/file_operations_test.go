package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/editorview"
	"github.com/ttak0422/track/internal/track/note"
	protocol "typefox.dev/lsp"
)

func moveFixture(t *testing.T) (*Server, protocol.FileRename) {
	t.Helper()
	srv, _ := setupServer(t)
	srv.cfg.SplitDocuments = true
	for _, dir := range []string{srv.cfg.NoteDir(), srv.cfg.RecordDir()} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	for id, body := range map[int64]string{
		100: "[page](200.md#heading) [other](../record/300.md) ![asset](../assets/image.png) [self](100.md)",
		200: "closed [moved](100.md)",
		300: "[moved](../page/100.md)",
	} {
		path := srv.cfg.NotePath(id)
		if id == 300 {
			path = srv.cfg.RecordPath(id)
		}
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		if err := note.WriteMetadata(srv.cfg.MetadataPath(id), note.Metadata{Title: filepath.Base(path)}); err != nil {
			t.Fatal(err)
		}
	}
	return srv, protocol.FileRename{OldURI: uriFromPath(srv.cfg.NotePath(100)), NewURI: uriFromPath(srv.cfg.RecordPath(100))}
}

func TestWillRenameFilesRebasesLinksFromUnsavedBuffers(t *testing.T) {
	srv, move := moveFixture(t)
	t.Setenv(editorview.Env, filepath.Join(t.TempDir(), "view"))
	entry, err := editorview.Ensure(srv.cfg, config.KindNote, 200, "Source #%")
	if err != nil {
		t.Fatal(err)
	}
	alias := uriFromPath(entry.EditorPath)
	srv.docs[alias] = "日本 [see](<100.md?q=1#Here> \"title\")\n[remote](https://example.org/100.md)\n[wrong](../assets/100.md)\n`[code](100.md)`\n![image](100.md)\n[[id:100]]"
	srv.docs[move.OldURI], err = srv.documentText(move.OldURI)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(srv.cfg.MetadataPath(100))
	if err != nil {
		t.Fatal(err)
	}
	resp := navRequest(t, srv, "workspace/willRenameFiles", protocol.RenameFilesParams{Files: []protocol.FileRename{move}})
	if resp.Error != nil {
		t.Fatal(resp.Error)
	}
	changes := resp.Result.(*workspaceEdit).Changes
	if len(changes) != 3 {
		t.Fatalf("unexpected file count: %+v", changes)
	}
	closed := srv.uriForPath(srv.notePath(config.KindNote, 300))
	if edits := changes[documentURI(closed)]; len(edits) != 1 || edits[0].NewText != "100.md" {
		t.Fatalf("wrong edit for a record linking to the moved note: %+v", edits)
	}
	out := changes[documentURI(move.OldURI)]
	if len(out) != 1 || out[0].NewText != "../page/200.md" || out[0].Range != newRange(0, 7, 0, 13) {
		t.Fatalf("outbound path edits: %+v", out)
	}
	in := changes[documentURI(alias)]
	start := strings.Index(srv.docs[alias], "100.md")
	if len(in) != 1 || in[0].NewText != "../record/100.md" || in[0].Range != newRange(0, start, 0, start+6) {
		t.Fatalf("inbound edit should preserve label, query, fragment, title: %+v", in)
	}
	after, err := os.ReadFile(srv.cfg.MetadataPath(100))
	if err != nil || string(after) != string(before) {
		t.Fatalf("metadata changed: %v", err)
	}
	if body, err := os.ReadFile(srv.cfg.NotePath(200)); err != nil || string(body) != "closed [moved](100.md)" {
		t.Fatalf("willRename wrote source: %s %v", body, err)
	}
}

func TestWillRenameFilesBatchAndIgnoredPaths(t *testing.T) {
	srv, move := moveFixture(t)
	raw := func(files ...protocol.FileRename) json.RawMessage {
		p, _ := json.Marshal(protocol.RenameFilesParams{Files: files})
		return p
	}
	second := protocol.FileRename{OldURI: uriFromPath(srv.cfg.NotePath(200)), NewURI: uriFromPath(srv.cfg.RecordPath(200))}
	result, err := srv.willRenameFiles(raw(move, second))
	if err != nil {
		t.Fatal(err)
	}
	changes := result.(*workspaceEdit).Changes
	if len(changes) != 1 || len(changes[documentURI(uriFromPath(srv.cfg.RecordPath(300)))]) != 1 {
		t.Fatalf("paths between two moved notes must stay intact: %+v", changes)
	}
	for _, ignored := range []protocol.FileRename{
		{OldURI: move.OldURI, NewURI: uriFromPath(srv.cfg.RecordPath(555))},
		{OldURI: move.OldURI, NewURI: uriFromPath(filepath.Join(t.TempDir(), "record", "100.md"))},
		{OldURI: move.OldURI, NewURI: uriFromPath(srv.cfg.JournalPath("100"))},
		{OldURI: move.OldURI, NewURI: "file://remote/100.md"},
		{OldURI: move.OldURI, NewURI: move.OldURI},
	} {
		if got, err := srv.willRenameFiles(raw(ignored)); got != nil || err != nil {
			t.Fatalf("unexpected edits for %+v: %+v %v", ignored, got, err)
		}
	}
	if err := os.WriteFile(srv.cfg.RecordPath(100), []byte("occupied"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.willRenameFiles(raw(move)); err == nil {
		t.Fatal("accepted occupied destination")
	}
}

func TestDidRenameFilesPreservesOpenIdentityAndRefreshesIndex(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "canonical", true: "alias"}[alias], func(t *testing.T) {
			srv, move := moveFixture(t)
			params, _ := json.Marshal(protocol.RenameFilesParams{Files: []protocol.FileRename{move}})
			if _, err := srv.willRenameFiles(params); err != nil {
				t.Fatal(err)
			}
			owner, wantURI := move.OldURI, move.NewURI
			if alias {
				t.Setenv(editorview.Env, filepath.Join(t.TempDir(), "view"))
				entry, err := editorview.Ensure(srv.cfg, config.KindNote, 100, "100.md")
				if err != nil {
					t.Fatal(err)
				}
				owner = uriFromPath(entry.EditorPath)
				wantURI = owner
			}
			srv.docs[owner] = "unsaved #tag"
			srv.versions[owner] = 4
			if _, err := srv.documentOwner(owner); err != nil {
				t.Fatal(err)
			}
			if err := srv.didRenameFiles(params); err == nil {
				t.Fatal("accepted unobserved move")
			}
			meta, err := os.ReadFile(srv.cfg.MetadataPath(100))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(srv.cfg.NotePath(100), srv.cfg.RecordPath(100)); err != nil {
				t.Fatal(err)
			}
			if warns := srv.handleNotification(rpcMessage{Method: "workspace/didRenameFiles", Params: params}); len(warns) != 0 {
				t.Fatalf("warning: %s", warns[0].Params)
			}
			if owner, err := srv.documentOwner(move.NewURI); err != nil || owner != wantURI || srv.docs[owner] != "unsaved #tag" || srv.versions[owner] != 4 {
				t.Fatalf("lost open identity: got %q want %q, %v", owner, wantURI, err)
			}
			if refs, err := srv.store.Backlinks(100); err != nil || len(refs) != 0 {
				t.Fatalf("obsolete backlinks survive move: %+v %v", refs, err)
			}
			if got, err := os.ReadFile(srv.cfg.MetadataPath(100)); err != nil || string(got) != string(meta) {
				t.Fatalf("sidecar changed on move: %v", err)
			}
		})
	}
}
