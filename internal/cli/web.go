package cli

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/site"
	"github.com/ttak0422/track/internal/track/store"
)

// Nix supplies the immutable Vite build. A plain Go binary can also serve
// the standalone HTML renderer without Node or a checkout.
var readerFrontend string

func cmdWeb(args []string) int {
	flags := flag.NewFlagSet("web", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:8765", "loopback address for the read-only reader")
	frontend := flags.String("frontend", readerFrontend, "root-mounted reader build (optional)")
	root := flags.Int64("root", 0, "initial note ID (defaults to web.home or the first note)")
	if code, ok := parseArgs(flags, args); !ok {
		return code
	}
	if flags.NArg() != 0 || !loopbackAddress(*addr) {
		return fail("web: expected --addr with a loopback host and port")
	}
	cfg, err := config.Load()
	if err != nil {
		return fail("web: %v", err)
	}
	if err := requireVaultDir(cfg); err != nil {
		return fail("web: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return fail("web: %v", err)
	}
	defer ln.Close()
	if !ln.Addr().(*net.TCPAddr).IP.IsLoopback() {
		return fail("web: only loopback addresses are allowed")
	}

	reader := &webReader{cfg: cfg, root: *root, frontend: *frontend}
	defer reader.close()
	if err := reader.refresh(); err != nil {
		return fail("web: %v", err)
	}
	server := &http.Server{Handler: reader, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	context.AfterFunc(ctx, func() { server.Close() })
	fmt.Fprintf(os.Stderr, "track web: http://%s\n", ln.Addr())
	if err := server.Serve(ln); err != http.ErrServerClosed {
		return fail("web: %v", err)
	}
	return 0
}

func loopbackAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	return err == nil && (host == "localhost" || net.ParseIP(host).IsLoopback())
}

// Only the published tree is reachable over HTTP. Each rebuild has its own
// private index, so it neither updates the normal cache nor retains deleted notes.
type webReader struct {
	cfg      *config.Config
	root     int64
	frontend string
	mu       sync.RWMutex
	dir      string
}

func (w *webReader) close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dir != "" {
		os.RemoveAll(w.dir)
		w.dir = ""
	}
}

func (w *webReader) refresh() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	dir, err := os.MkdirTemp("", "track-reader-*")
	if err != nil {
		return err
	}
	if err := w.build(dir); err != nil {
		os.RemoveAll(dir)
		return err
	}
	if w.dir != "" {
		os.RemoveAll(w.dir)
	}
	w.dir = dir
	return nil
}

func (w *webReader) build(dir string) error {
	s, err := store.Open(filepath.Join(dir, "index.db"))
	if err != nil {
		return err
	}
	defer s.Close()
	if _, err := index.New(w.cfg, s).FullStrict(); err != nil {
		return err
	}
	notes, err := s.AllNotes()
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "site")
	if len(notes) == 0 {
		if err := os.Mkdir(out, 0700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(out, "index.html"), []byte("<!doctype html><title>Track</title><p>No notes in this vault.</p>"), 0600)
	}
	opts := site.Options{Root: w.root, Calendar: w.frontend != ""}
	if opts.Root == 0 {
		opts.Root = homeNoteID(w.cfg, s)
		if opts.Root == 0 {
			opts.Root = notes[0].NoteID
		}
	}
	for _, n := range notes {
		opts.IDs = append(opts.IDs, n.NoteID)
	}
	_, err = site.Build(w.cfg, s, opts, w.frontend, out)
	return err
}

func (w *webReader) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	if !loopbackAddress(r.Host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(rw, "Forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		rw.Header().Set("Allow", "GET, HEAD")
		http.Error(rw, "Read only", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	if !fs.ValidPath(name) || strings.Contains(name, "\\") || strings.HasPrefix(name, "api/") {
		http.NotFound(rw, r)
		return
	}
	rw.Header().Set("Cache-Control", "no-store")
	rw.Header().Set("X-Content-Type-Options", "nosniff")
	rw.Header().Set("X-Frame-Options", "SAMEORIGIN")
	// A browser reload refreshes the snapshot. Asset requests and SPA
	// navigation keep reading that same generation.
	if r.Method == http.MethodGet && strings.HasSuffix(name, "index.html") && strings.Contains(r.Header.Get("Accept"), "text/html") &&
		(r.Header.Get("Cache-Control") != "" || r.Header.Get("Pragma") == "no-cache") {
		if err := w.refresh(); err != nil {
			fmt.Fprintln(os.Stderr, "track web:", err)
			http.Error(rw, "Could not refresh the reader. Check the track web log.", http.StatusServiceUnavailable)
			return
		}
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	root, err := os.OpenRoot(filepath.Join(w.dir, "site"))
	if err != nil {
		http.NotFound(rw, r)
		return
	}
	defer root.Close()
	file, err := root.Open(name)
	if err != nil {
		readerNotFound(rw, r, name)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(rw, r)
		return
	}
	if info.IsDir() {
		// Link destinations can omit the final slash. Never list directories.
		info, err = root.Stat(filepath.Join(name, "index.html"))
		if err != nil || !info.Mode().IsRegular() {
			readerNotFound(rw, r, name)
			return
		}
		http.Redirect(rw, r, r.URL.EscapedPath()+"/", http.StatusFound)
		return
	}
	http.ServeContent(rw, r, name, time.Time{}, file)
}

// An old note URL can outlive the snapshot. A WebView has no address bar,
// so give HTML navigations a way home even when the frontend is absent.
func readerNotFound(rw http.ResponseWriter, r *http.Request, name string) {
	slug, ok := strings.CutPrefix(strings.TrimSuffix(name, "/index.html"), "notes/")
	if !ok || slug == "" || strings.Contains(slug, "/") || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.NotFound(rw, r)
		return
	}
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	rw.WriteHeader(http.StatusNotFound)
	if r.Method == http.MethodGet {
		fmt.Fprint(rw, `<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Note not found · Track</title>
<style>:root{color-scheme:light dark}body{max-width:40em;margin:auto;padding:2rem 5%;font:1rem/1.65 system-ui}a{color:inherit;text-underline-offset:3px}</style>
<main><h1>Note not found</h1><p><a href="/">Return to the start page</a></p></main></html>`)
	}
}
