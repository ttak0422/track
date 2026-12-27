package comments

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

type Passage struct {
	Start  *int   `json:"start,omitempty"`
	End    int    `json:"end,omitempty"`
	Quote  string `json:"quote"`
	Before string `json:"before"`
	After  string `json:"after"`
	Offset int    `json:"offset"`
	ETag   string `json:"etag"`
	// If the saved source already had indistinguishable copies, a lone
	// survivor after an edit need not be the one the author selected.
	RepeatedContext bool `json:"repeated_context,omitempty"`
}

type Message struct {
	ID   string    `json:"id"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
}

type Thread struct {
	History  []Passage `json:"history,omitempty"`
	ID       string    `json:"id"`
	Passage  Passage   `json:"passage"`
	Messages []Message `json:"messages"`
	Resolved bool      `json:"resolved"`
}

type File struct {
	Operations map[string]string `json:"operations,omitempty"`
	Revision   int               `json:"revision"`
	Threads    []Thread          `json:"threads"`
}

type Change struct {
	Operation string   `json:"operation,omitempty"`
	Revision  int      `json:"revision"`
	ID        string   `json:"id"`
	Body      string   `json:"body"`
	Passage   *Passage `json:"passage"`
	Resolved  *bool    `json:"resolved"`
}

func (c File) valid() bool {
	if c.Revision < 1 || len(c.Threads) == 0 {
		return false
	}
	for _, t := range c.Threads {
		if t.ID == "" || t.Passage.Quote == "" || t.Passage.ETag == "" || (t.Passage.Offset < 0 && t.Passage.Start == nil) || len(t.Messages) == 0 {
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

func (c *File) apply(change Change) error {
	body := strings.TrimSpace(change.Body)
	msg := Message{ID: rand.Text(), Body: body, At: time.Now().UTC()}
	if p := change.Passage; p != nil {
		if (change.ID == "") != (body != "") || change.Resolved != nil || strings.TrimSpace(p.Quote) == "" || (p.Offset < 0 && p.Start == nil) || p.ETag == "" {
			return errors.New("invalid comment selection")
		}
		if change.ID != "" {
			for i := range c.Threads {
				t := &c.Threads[i]
				if t.ID == change.ID {
					t.History = append(t.History, t.Passage)
					t.Passage = *p
					return nil
				}
			}
			return errors.New("unknown thread")
		}
		c.Threads = append(c.Threads, Thread{ID: rand.Text(), Passage: *p, Messages: []Message{msg}})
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
func commentsRoot(vault string, create bool) (*os.Root, error) {
	root, err := os.OpenRoot(vault)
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

func saveComments(root *os.Root, name string, c File) error {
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

var ErrConflict = errors.New("comment conflict")
var ErrInvalid = errors.New("invalid comment")

// Byte endpoints are half-open. Keep the original selection even if external
// edits invalidate the span. Callers can still recover the quote and context.
func Select(raw []byte, start, end int) (Passage, error) {
	if start < 0 || start >= end || end > len(raw) || !utf8.Valid(raw[start:end]) {
		return Passage{}, ErrInvalid
	}
	a, b := max(0, start-96), min(len(raw), end+96)
	for a < start && !utf8.RuneStart(raw[a]) {
		a++
	}
	for b < len(raw) && !utf8.RuneStart(raw[b]) {
		b++
	}
	before, after := string(raw[a:start]), string(raw[end:b])
	before = before[strings.LastIndex(before, "\n")+1:]
	after, _, _ = strings.Cut(after, "\n")
	return Passage{Quote: string(raw[start:end]), Before: before, After: after, ETag: note.ContentETag(raw), Start: &start, End: end, Offset: -1}, nil
}

// Access reads the note's threads or applies one revision-checked operation.
// A repeated operation ID with the same payload is safe after a lost reply.
func Access(vault, path string, id int64, req *Change) (File, error) {
	saving := req != nil
	c := File{Threads: []Thread{}}
	root, err := commentsRoot(vault, saving)
	if !saving && errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return File{}, err
	}
	defer root.Close()
	if saving {
		dir, err := root.Open(".")
		if err != nil {
			return File{}, err
		}
		defer dir.Close()
		if err := syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return File{}, fmt.Errorf("%w: %v", ErrConflict, err)
		}
	}
	name := fmt.Sprintf("%d.json", id)
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return File{}, errors.New("invalid comment file")
		}
		raw, err := root.ReadFile(name)
		if err != nil || json.Unmarshal(raw, &c) != nil || !c.valid() {
			return File{}, errors.New("cannot read comments")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return File{}, err
	}
	if !saving {
		return c, nil
	}
	change := *req
	if change.Operation != "" {
		data, _ := json.Marshal(change)
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		if old, ok := c.Operations[change.Operation]; ok {
			if old == hash {
				return c, nil
			}
			return File{}, fmt.Errorf("%w: reused operation ID", ErrConflict)
		}
		if c.Operations == nil {
			c.Operations = map[string]string{}
		}
		c.Operations[change.Operation] = hash
	}
	if change.Revision != c.Revision {
		return File{}, fmt.Errorf("%w: reload before saving", ErrConflict)
	}
	if p := change.Passage; p != nil {
		raw, err := vaultfile.Read(path)
		if err != nil || note.ContentETag(raw) != p.ETag {
			return File{}, fmt.Errorf("%w: note changed, select again", ErrConflict)
		}
		if p.Start != nil {
			selection, err := Select(raw, *p.Start, p.End)
			if err != nil {
				return File{}, err
			}
			if selection.Quote != p.Quote {
				return File{}, ErrInvalid
			}
			// Derive evidence from the saved bytes, after hashing the request
			// for retries. Search one byte past the first hit to include overlaps.
			context := raw[*p.Start-len(selection.Before) : p.End+len(selection.After)]
			first := bytes.Index(raw, context)
			selection.RepeatedContext = bytes.Contains(raw[first+1:], context)
			change.Passage = &selection
		}
	}
	if err := c.apply(change); err != nil {
		return File{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	c.Revision++
	if err := saveComments(root, name, c); err != nil {
		return File{}, err
	}
	return c, nil
}
