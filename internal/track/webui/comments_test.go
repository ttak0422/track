package webui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/ttak0422/track/internal/track/note"
)

func TestPassageComments(t *testing.T) {
	server, _ := putNoteSetup(t, 100, "Alpha", "採用する。採用する。\n")
	endpoint := server.URL + "/api/note/comments?id=100"
	post := func(change commentChange, status int) commentFile {
		t.Helper()
		body, _ := json.Marshal(change)
		resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatalf("%s, want %d", resp.Status, status)
		}
		var out commentFile
		if status == 200 {
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	create := commentChange{Passage: &passage{Quote: "採用する", Offset: 5, ETag: "stale"}, Body: "Why?"}
	post(create, 409)
	create.Passage.ETag = note.ContentETag([]byte("採用する。採用する。\n"))
	c := post(create, 200)
	post(create, 409)
	id := c.Threads[0].ID
	c = post(commentChange{ID: id, Revision: 1, Body: "See record"}, 200)
	if len(c.Threads[0].Messages) != 2 {
		t.Fatal(c)
	}
	resolved := true
	post(commentChange{ID: id, Revision: 2, Resolved: &resolved}, 200)
	post(commentChange{ID: id, Revision: 3, Body: "Rejected"}, 400)
	resolved = false
	post(commentChange{ID: id, Revision: 3, Resolved: &resolved}, 200)
	if getJSON(t, endpoint)["revision"] != float64(4) {
		t.Fatal("unexpected revision")
	}
}
