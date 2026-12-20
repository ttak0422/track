package cli

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ttak0422/track/internal/track/config"
)

func readerFixture(t *testing.T) (*webReader, string) {
	t.Helper()
	vault := t.TempDir()
	if out, code := runIn(t, vault, "new", "--id", "101", "--title", "Reader"); code != 0 {
		t.Fatal(out)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	file := cfg.NotePath(101)
	if err := os.WriteFile(file, []byte("# Reader\n\nFirst revision\n\n- [ ] pending\n"), 0600); err != nil {
		t.Fatal(err)
	}
	w := &webReader{cfg: cfg}
	t.Cleanup(w.close)
	return w, file
}

func vaultFiles(t *testing.T, vault string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(vault, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			files[path] = ""
			return nil
		}
		b, err := os.ReadFile(path)
		files[path] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestWebReadOnly(t *testing.T) {
	w, file := readerFixture(t)
	before := vaultFiles(t, w.cfg.VaultDir)
	if err := w.refresh(); err != nil {
		t.Fatal(err)
	}
	request := func(method, path string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, nil)
		rw := httptest.NewRecorder()
		w.ServeHTTP(rw, req)
		if rw.Code != status {
			t.Fatalf("%s %s: got %d, want %d", method, path, rw.Code, status)
		}
		return rw.Body.String()
	}
	if html := request("GET", "/", 200); !strings.Contains(html, "First revision") || strings.Contains(html, "<textarea") {
		t.Fatal(html)
	}
	if body := request("HEAD", "/", 200); body != "" {
		t.Fatal(body)
	}
	for _, path := range []string{"/api/notes", "/api/render", "/api/asset", "/.track/config.yml", "/index.db", "/note/101.md", "/../index.db", "/notes/", "/assets/"} {
		request("GET", path, 404)
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		request(method, "/api/notes/101", 405)
		request(method, "/", 405)
	}
	for _, cross := range []bool{false, true} {
		req := httptest.NewRequest("GET", "http://other.example:8765/", nil)
		if cross {
			req.Host = "localhost:8765"
			req.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		rw := httptest.NewRecorder()
		w.ServeHTTP(rw, req)
		if rw.Code != 403 {
			t.Fatalf("foreign request: %d", rw.Code)
		}
	}
	if !reflect.DeepEqual(before, vaultFiles(t, w.cfg.VaultDir)) {
		t.Fatal("reader changed vault files")
	}
	old := w.dir
	if err := os.WriteFile(file, []byte("# Reader\n\nSecond revision"), 0600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "http://localhost:8765/", nil)
	req.Header.Set("Cache-Control", "max-age=0")
	req.Header.Set("Accept", "text/html")
	rw := httptest.NewRecorder()
	w.ServeHTTP(rw, req)
	if rw.Code != http.StatusOK || !strings.Contains(rw.Body.String(), "Second revision") {
		t.Fatal(rw.Body.String())
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("retained stale export")
	}
}

func TestWebMissingNote(t *testing.T) {
	// The recovery link must work even in the standalone reader without a frontend.
	w, _ := readerFixture(t)
	if err := w.refresh(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, accept string
		recovery     bool
	}{
		{"/notes/101", "text/html,application/xhtml+xml", true},
		{"/notes/old~101/", "text/html", true},
		{"/notes/gone/index.html", "text/html", true},
		{"/notes/gone", "application/json", false},
		{"/notes/gone/", "*/*", false},
		{"/notes/", "text/html", false},
		{"/notes/gone/asset.png", "text/html", false},
		{"/notes/../index.db", "text/html", false},
		{"/api/notes/101", "text/html", false},
		{"/data/old/note/101.bin", "text/html", false},
		{"/assets/gone.png", "text/html", false},
	} {
		req := httptest.NewRequest("GET", "http://localhost:8765"+tc.path, nil)
		req.Header.Set("Accept", tc.accept)
		req.Header.Set("Cache-Control", "max-age=0")
		rw := httptest.NewRecorder()
		w.ServeHTTP(rw, req)
		body := rw.Body.String()
		html := strings.HasPrefix(rw.Header().Get("Content-Type"), "text/html")
		if rw.Code != http.StatusNotFound || html != tc.recovery ||
			strings.Contains(body, `href="/"`) != tc.recovery || strings.Contains(body, "<script") {
			t.Errorf("%s (%s): got %d %s %q", tc.path, tc.accept, rw.Code, rw.Header().Get("Content-Type"), body)
		}
	}
	req := httptest.NewRequest("HEAD", "http://localhost:8765/notes/gone", nil)
	req.Header.Set("Accept", "text/html")
	rw := httptest.NewRecorder()
	w.ServeHTTP(rw, req)
	if rw.Code != http.StatusNotFound || !strings.HasPrefix(rw.Header().Get("Content-Type"), "text/html") || rw.Body.Len() != 0 {
		t.Errorf("HEAD: got %d %s %q", rw.Code, rw.Header().Get("Content-Type"), rw.Body.String())
	}
}

func TestWebDirectoryRedirect(t *testing.T) {
	w := &webReader{dir: t.TempDir()}
	page := filepath.Join(w.dir, "site", "page")
	if err := os.MkdirAll(page, 0700); err != nil {
		t.Fatal(err)
	}
	check := func(status int, location string) {
		t.Helper()
		rw := httptest.NewRecorder()
		w.ServeHTTP(rw, httptest.NewRequest("GET", "http://localhost:8765/page", nil))
		if rw.Code != status || rw.Header().Get("Location") != location {
			t.Fatalf("got %d %q, want %d %q", rw.Code, rw.Header().Get("Location"), status, location)
		}
	}
	check(http.StatusNotFound, "")
	index := filepath.Join(page, "index.html")
	if err := os.WriteFile(index, []byte("page"), 0600); err != nil {
		t.Fatal(err)
	}
	check(http.StatusFound, "/page/")
	outside := filepath.Join(w.dir, "outside.html")
	if err := os.Rename(index, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, index); err != nil {
		t.Fatal(err)
	}
	check(http.StatusNotFound, "")
}

func TestWebLoopback(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:1234", "[::]:8080", ":8765", "example.com:8080", "192.168.0.1:8765"} {
		if loopbackAddress(addr) {
			t.Fatal(addr)
		}
	}
	for _, addr := range []string{"localhost:8765", "127.0.0.1:8765", "[::1]:0"} {
		if !loopbackAddress(addr) {
			t.Fatal(addr)
		}
	}
}
