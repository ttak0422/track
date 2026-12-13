package webui

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

type passage struct {
	Quote  string `json:"quote"`
	Before string `json:"before"`
	After  string `json:"after"`
	Offset int    `json:"offset"`
	ETag   string `json:"etag"`
}

type commentMessage struct {
	ID   string    `json:"id"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
}

type commentThread struct {
	ID       string           `json:"id"`
	Passage  passage          `json:"passage"`
	Messages []commentMessage `json:"messages"`
	Resolved bool             `json:"resolved"`
}

type commentFile struct {
	Revision int             `json:"revision"`
	Threads  []commentThread `json:"threads"`
}

type commentChange struct {
	Revision int      `json:"revision"`
	ID       string   `json:"id"`
	Body     string   `json:"body"`
	Passage  *passage `json:"passage"`
	Resolved *bool    `json:"resolved"`
}

func (c commentFile) valid() bool {
	if c.Revision < 1 || len(c.Threads) == 0 {
		return false
	}
	for _, t := range c.Threads {
		if t.ID == "" || t.Passage.Quote == "" || t.Passage.ETag == "" || t.Passage.Offset < 0 || len(t.Messages) == 0 {
			return false
		}
		for _, msg := range t.Messages {
			if msg.ID == "" || msg.Body == "" || msg.At.IsZero() {
				return false
			}
		}
	}
	return true
}

func (c *commentFile) apply(change commentChange) error {
	body := strings.TrimSpace(change.Body)
	msg := commentMessage{ID: rand.Text(), Body: body, At: time.Now().UTC()}
	if p := change.Passage; p != nil {
		if change.ID != "" || change.Resolved != nil || body == "" || strings.TrimSpace(p.Quote) == "" || p.Offset < 0 || p.ETag == "" {
			return errors.New("invalid comment selection")
		}
		c.Threads = append(c.Threads, commentThread{ID: rand.Text(), Passage: *p, Messages: []commentMessage{msg}})
		return nil
	}
	for i := range c.Threads {
		t := &c.Threads[i]
		if t.ID != change.ID {
			continue
		}
		if change.Resolved != nil && body == "" {
			t.Resolved = *change.Resolved
			return nil
		}
		if change.Resolved != nil || body == "" || t.Resolved {
			return errors.New("invalid reply")
		}
		t.Messages = append(t.Messages, msg)
		return nil
	}
	return errors.New("unknown comment thread")
}

// Keep the read/check/replace cycle under a directory lock shared by local
// Track processes. A reader sees either complete revision, never a partial save.
func commentsRoot(v *vaultView, create bool) (*os.Root, error) {
	root, err := os.OpenRoot(v.cfg.VaultDir)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{".track", "comments"} {
		if create {
			if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				root.Close()
				return nil, err
			}
		}
		info, err := root.Lstat(name)
		if err != nil {
			root.Close()
			return nil, err
		}
		if !info.IsDir() {
			root.Close()
			return nil, errors.New("invalid comment directory")
		}
		next, err := root.OpenRoot(name)
		root.Close()
		if err != nil {
			return nil, err
		}
		root = next
	}
	return root, nil
}

func saveComments(root *os.Root, name string, c commentFile) error {
	tmp := "." + rand.Text() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	err = json.NewEncoder(f).Encode(c)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

func (s *Server) handleComments(v *vaultView, w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err, 400)
		return
	}
	ref, err := v.noteByID(id)
	if err != nil {
		writeError(w, err, 404)
		return
	}
	saving := r.Method == http.MethodPost
	if !saving && r.Method != http.MethodGet {
		writeError(w, errors.New("method not allowed"), 405)
		return
	}
	var change commentChange
	if saving {
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&change); err != nil {
			writeError(w, err, 400)
			return
		}
		v.reindexMu.Lock()
		defer v.reindexMu.Unlock()
		if err := v.store.RequireMetadata(id, v.cfg.MetadataPath(id)); err != nil {
			writeError(w, err, 409)
			return
		}
	}
	c := commentFile{Threads: []commentThread{}}
	root, err := commentsRoot(v, saving)
	if !saving && errors.Is(err, os.ErrNotExist) {
		writeJSON(w, c)
		return
	}
	if err != nil {
		writeError(w, err, 500)
		return
	}
	defer root.Close()
	if saving {
		dir, err := root.Open(".")
		if err != nil {
			writeError(w, err, 500)
			return
		}
		defer dir.Close()
		if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			writeError(w, err, 409)
			return
		}
	}
	name := fmt.Sprintf("%d.json", id)
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			writeError(w, errors.New("invalid comment file"), 409)
			return
		}
		raw, err := root.ReadFile(name)
		if err != nil || json.Unmarshal(raw, &c) != nil || !c.valid() {
			writeError(w, errors.New("cannot read comments"), 500)
			return
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		writeError(w, err, 500)
		return
	}
	if saving {
		if change.Revision != c.Revision {
			writeError(w, errors.New("comments changed, reload before saving"), 409)
			return
		}
		if p := change.Passage; p != nil {
			raw, err := vaultfile.Read(v.cfg.PathForKind(ref.FileKind, id))
			if err != nil || note.ContentETag(raw) != p.ETag {
				writeError(w, errors.New("note changed, select the passage again"), 409)
				return
			}
		}
		if err := c.apply(change); err != nil {
			writeError(w, err, 400)
			return
		}
		c.Revision++
		if err := saveComments(root, name, c); err != nil {
			writeError(w, err, 500)
			return
		}
	}
	writeJSON(w, c)
}
