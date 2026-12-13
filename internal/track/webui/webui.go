// Package webui serves track's local interactive workspace.
package webui

import (
	"context"
	"fmt"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/store"
)

type Server struct {
	readPolicy      *readPolicy
	readPolicyError error
	asyncReads      bool
	queryReads      *readBoundary

	// active is the vault track web was launched in: the default target of every request and the
	// only vault the file watcher follows. cfg and store are its config and index, kept as fields
	// because the shell, palette, and watcher are properties of the launch vault, not of a request.
	active *vaultView
	cfg    *config.Config
	store  *store.Store
	// views caches the vaults this server opened, by the registry name that reaches them. The
	// registry gives a vault exactly one name, so one entry is one vault. The workspace reads and
	// writes across them, so a request names its vault and never inherits the active one by accident.
	viewsMu        sync.Mutex
	views          map[string]*vaultView
	opening        map[string]bool
	openRetry      map[string]time.Time
	closed         bool
	viewOpens      map[string]*sync.Mutex
	watchDone      chan struct{}
	watchStop      sync.Once
	viewsCloseOnce sync.Once
	// appsVaultDirs maps private path selectors on the static-only app origin to vault roots. The
	// listener never opens an index or registers API handlers; each selector can only reach apps/.
	appsVaultDirs map[string]string
	appsPort      string
	appsBindHost  string
	mux           *http.ServeMux
	webRoot       fs.FS
	colorCSS      string
	colorMu       sync.RWMutex
	// bindHost is the non-loopback host the server was asked to listen on (empty for the default
	// loopback bind); guard admits it alongside the loopback names.
	bindHost string
	events   *eventHub
	ogpMu    sync.Mutex
	ogpCache map[string]ogpCacheEntry
	followMu sync.Mutex
	follow   *followState
	markdown markdownInbox
}

type followState struct {
	// Vault names the vault the editor's cursor is in, so the workspace scrolls the note the editor
	// actually has open. It is the registry name on the way out; the editor knows its buffer by
	// directory, so VaultPath is what it sends in and the server maps it to a name.
	Vault     string `json:"vault,omitempty"`
	VaultPath string `json:"vault_path,omitempty"`
	NoteID    int64  `json:"note_id"`
	FileKind  string `json:"file_kind"`
	Path      string `json:"path,omitempty"`
	Line      int    `json:"line"`
	TopLine   int    `json:"top_line"`
	LineCount int    `json:"line_count"`
	UpdatedAt string `json:"updated_at"`
}

// staleCheckInterval throttles the read-time freshness scan. The fsnotify watcher already reindexes on
// local changes; this scan is the safety net for changes it misses (another process, or a cloud sync
// that raises no event). Throttling keeps a burst of requests from each rescanning the vault.
const staleCheckInterval = 250 * time.Millisecond

// followStateTTL keeps the web Follow toggle from jumping to an old Neovim position when the user turns
// it on after leaving the web server running. Fresh states still let an already-open Neovim buffer sync
// immediately instead of waiting for the next cursor event.
const followStateTTL = 10 * time.Second

// The frontend ships an ES-module web worker (pdf.js) as a .mjs asset. Browsers only run a module
// worker when it is served with a JavaScript MIME type, but Go's mime table lacks a .mjs entry on some
// platforms (e.g. a Linux host with no /etc/mime.types), where it would default to no Content-Type and
// the worker would fail to start. Register it here so the type is deterministic across hosts.
func init() {
	_ = mime.AddExtensionType(".mjs", "text/javascript; charset=utf-8")
}

func New(cfg *config.Config, s *store.Store) *Server { return newServer(cfg, s, false) }

// Early storage startup must not synchronously resolve optional peer roots or palettes.
func newServer(cfg *config.Config, s *store.Store, early bool) *Server {
	return newServerWithReadPolicy(cfg, s, early, nil)
}
func newServerWithReadPolicy(cfg *config.Config, s *store.Store, early bool, policy *readPolicy) *Server {
	// The launch vault carries no wire label: unqualified means "the vault you are in".
	active := &vaultView{name: activeName(cfg), cfg: cfg, store: s}
	srv := &Server{
		readPolicy:    policy.withConfig(cfg),
		active:        active,
		queryReads:    newReadBoundary(),
		cfg:           cfg,
		store:         s,
		views:         map[string]*vaultView{},
		watchDone:     make(chan struct{}),
		viewOpens:     map[string]*sync.Mutex{},
		appsVaultDirs: map[string]string{"launch": cfg.VaultDir},
		mux:           http.NewServeMux(),
		webRoot:       embeddedWebRoot,
		events:        newEventHub(),
	}
	if policy != nil && s != nil {
		srv.readPolicyError = srv.readPolicy.verifyStore(cfg, s)
	}
	for name, vaultDir := range cfg.Vaults {
		if name != active.name {
			if !early {
				if canonical, err := config.CanonicalPath(vaultDir); err == nil {
					vaultDir = canonical
				}
			}
			srv.appsVaultDirs["vault-"+name] = vaultDir
		}
	}
	// A palette is a best-effort cosmetic override; a bad file must not take the workspace down, so we
	// warn and fall back to the built-in colors rather than failing to start.
	if !early {
		if css, err := LoadPalette(cfg.WebColorsPath); err != nil {
			fmt.Fprintf(os.Stderr, "track web: ignoring palette: %v\n", err)
		} else {
			srv.colorCSS = css
		}
	}
	srv.routes()
	if early && cfg.WebColorsPath != "" {
		go func() {
			css, err := LoadPalette(cfg.WebColorsPath)
			if err == nil {
				srv.colorMu.Lock()
				srv.colorCSS = css
				srv.colorMu.Unlock()
			}
		}()
	}
	return srv
}

func (s *Server) Handler() http.Handler {
	return s.guard(s.readPolicy.boundResponse(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.readPolicy != nil && !internalReadRequestAllowed(r, false) {
			writeError(w, fmt.Errorf("internal read policy does not authorize this operation"), http.StatusForbidden)
			return
		}
		if err := s.readPolicy.validateBinding(r.Context()); err != nil {
			writeError(w, err, http.StatusServiceUnavailable)
			return
		}
		if s.readPolicyError != nil {
			writeError(w, s.readPolicyError, http.StatusServiceUnavailable)
			return
		}
		// ServeMux canonicalizes dot segments before routing. The app route has its own strict path
		// parser so traversal attempts are rejected rather than redirected into the workspace SPA/API.
		if r.URL.Path == "/apps" || strings.HasPrefix(r.URL.Path, "/apps/") {
			s.handleAppLaunch(w, r)
			return
		}
		s.mux.ServeHTTP(w, r)
	})))
}

// requestLoopbackOnly keeps local handoffs and archived request reads on loopback,
// even when the workspace itself is deliberately bound to a LAN address.
func (s *Server) requestLoopbackOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(s.bindHost) {
			writeError(w, fmt.Errorf("this endpoint requires a loopback web bind"), http.StatusForbidden)
			return
		}
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && !loopbackHost(host) {
			writeError(w, fmt.Errorf("this endpoint accepts loopback clients only"), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func loopbackHost(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "" || host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// guard rejects requests a browser could aim at this local server from a foreign page: any Host that
// is not this server (DNS rebinding would otherwise expose every read API), and any foreign Origin on
// every method. Fetch Metadata and Referer backstop browser API requests that omit Origin. Checking
// reads and GET websocket upgrades as well as writes keeps the separate static app origin from using
// the workspace API. Non-browser clients (curl, the Neovim plugin) send none of these headers and are
// unaffected.
// ponytail: a non-loopback --addr allowlists that exact bind host only; binding 0.0.0.0 still
// admits loopback names alone — make the allowlist configurable if remote use ever matters.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if host != "127.0.0.1" && host != "localhost" && host != "::1" && (s.bindHost == "" || host != s.bindHost) {
			writeError(w, fmt.Errorf("host %q not served", r.Host), http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				writeError(w, fmt.Errorf("cross-origin request from %q refused", o), http.StatusForbidden)
				return
			}
		}
		if isAPIPath(r.URL.Path) {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
				writeError(w, fmt.Errorf("cross-origin API fetch site %q refused", site), http.StatusForbidden)
				return
			}
		}
		if isAPIPath(r.URL.Path) && r.Header.Get("Origin") == "" {
			if ref := r.Header.Get("Referer"); ref != "" {
				u, err := url.Parse(ref)
				if err != nil || u.Host != r.Host {
					writeError(w, fmt.Errorf("cross-origin API request from %q refused", ref), http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func Serve(cfg *config.Config, st *store.Store, addr string) error {
	return ServeWithLifecycle(context.Background(), cfg, st, addr, nil)
}

// ServeWithLifecycle serves the workspace until its context is cancelled. onReady runs after both
// fixed-port listeners have been acquired and configured, but before they accept requests. The
// desktop shell uses that point to distinguish its own child from any server that might already
// answer on the same loopback port; ordinary CLI callers use Serve above and keep its contract.
func ServeWithLifecycle(ctx context.Context, cfg *config.Config, st *store.Store, addr string, onReady func()) error {
	srv := New(cfg, st)
	defer srv.closeViews()
	mainListener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	workspaceHost, _, err := net.SplitHostPort(addr)
	if err != nil {
		mainListener.Close()
		return err
	}
	appListener, appHost, appPort, err := listenStaticApps(addr, mainListener)
	if err != nil {
		mainListener.Close()
		return err
	}
	srv.bindHost = workspaceHost
	srv.appsBindHost = appHost
	srv.appsPort = appPort
	srv.startWatch()
	if ctx.Err() != nil {
		_ = mainListener.Close()
		_ = appListener.Close()
		return nil
	}
	if onReady != nil {
		onReady()
	}
	return serveListenersContext(ctx, mainListener, appListener, srv)
}

func serveListeners(mainListener, appListener net.Listener, srv *Server) error {
	return serveListenersContext(context.Background(), mainListener, appListener, srv)
}

func serveListenersContext(ctx context.Context, mainListener, appListener net.Listener, srv *Server) error {
	mainServer := &http.Server{Handler: srv.Handler()}
	appsServer := &http.Server{Handler: srv.staticAppsHandler()}
	errs := make(chan error, 2)
	go func() { errs <- mainServer.Serve(mainListener) }()
	go func() { errs <- appsServer.Serve(appListener) }()

	select {
	case first := <-errs:
		_ = mainServer.Close()
		_ = appsServer.Close()
		second := <-errs
		return serveError(first, second)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		mainErr := mainServer.Shutdown(shutdownCtx)
		appsErr := appsServer.Shutdown(shutdownCtx)
		if mainErr != nil {
			_ = mainServer.Close()
		}
		if appsErr != nil {
			_ = appsServer.Close()
		}
		first := <-errs
		second := <-errs
		if err := serveError(first, second); err != nil {
			return err
		}
		if mainErr != nil {
			return fmt.Errorf("shut down workspace listener: %w", mainErr)
		}
		if appsErr != nil {
			return fmt.Errorf("shut down static-app listener: %w", appsErr)
		}
		return nil
	}
}

func serveError(first, second error) error {
	if first != nil && first != http.ErrServerClosed {
		return first
	}
	if second != nil && second != http.ErrServerClosed {
		return second
	}
	return nil
}

func isAPIPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/")
}

// stopGrace and stopPoll bound `track web stop`'s wait for a graceful exit before it escalates to
// SIGKILL. They are vars so tests can shorten the wait instead of sleeping out a full grace period.
var (
	stopGrace = 3 * time.Second
	stopPoll  = 50 * time.Millisecond
)

// cacheDirFor returns the directory that holds a vault's derived caches. The index DB lives at
// <cacheDir>/<vaultKey>/index-v<schema>.db (config.go resolves cacheDir the same way, then keys the DB by the
// vault path), so the cache dir is the DB path's parent's parent. The PID files for track web live
// here too, so both `track web` and `track web stop` agree on where to look.
func cacheDirFor(cfg *config.Config) string {
	return filepath.Dir(filepath.Dir(cfg.DBPath))
}

// webPIDPath returns the PID file path for a web server listening on addr. The name is keyed by host
// and port so two addrs never collide (e.g. web-127.0.0.1-8765.pid).
func webPIDPath(cfg *config.Config, addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		// A bare host without a port: key on the whole string rather than guessing.
		host, port = addr, ""
	}
	safe := strings.NewReplacer(":", "-", "/", "-", "\\", "-").Replace(strings.Trim(host, "[]"))
	if port == "" {
		return filepath.Join(cacheDirFor(cfg), "web-"+safe+".pid")
	}
	return filepath.Join(cacheDirFor(cfg), fmt.Sprintf("web-%s-%s.pid", safe, port))
}

// processAlive reports whether a pid names a running process. Sending signal 0 does not deliver a
// signal; it only probes whether the process exists and is signalable.
func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// processStartTime returns a process's start time as an opaque identity string. It is compared
// verbatim, never parsed: any difference means "not the process that wrote the PID file".
func processStartTime(pid int) (string, error) {
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "lstart=").Output()
	if err != nil {
		return "", err
	}
	started := strings.TrimSpace(string(out))
	if started == "" {
		return "", fmt.Errorf("no such process %d", pid)
	}
	return started, nil
}

// pidFileIdentity reads a PID file written as "pid\nstart-time\n" and reports whether it names the
// still-running process that wrote it. A PID alone is not identity: the OS recycles PID numbers, so
// a stale file can point at an unrelated browser renderer or shell. Signalling that process would
// kill the wrong program, so a missing or mismatched start time reads as "not ours".
func pidFileIdentity(path string) (pid int, ours bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) == 0 {
		return 0, false
	}
	pid, err = strconv.Atoi(strings.TrimSpace(lines[0]))
	if err != nil || pid <= 0 {
		return 0, false
	}
	if len(lines) < 2 || strings.TrimSpace(lines[1]) == "" {
		return 0, false
	}
	started, err := processStartTime(pid)
	if err != nil || started != strings.TrimSpace(lines[1]) {
		return 0, false
	}
	return pid, processAlive(pid)
}

// AcquireWebPID claims the web server's PID file for addr, refusing to start when the file points at a
// still-running process. That is the early port-conflict check: `nix run` launching a second track web
// fails here with a clear message instead of getting a bind error after the server is already half up.
// A stale file (the recorded pid is dead, or its start time no longer matches because the OS recycled
// the PID number) is overwritten. The returned release removes the file again, so a normally-exiting
// server cleans up after itself. The file holds "pid\nstart-time\n": the start time is what keeps a
// recycled PID from ever reading as a live server.
func AcquireWebPID(cfg *config.Config, addr string) (release func(), err error) {
	path := webPIDPath(cfg, addr)
	if pid, ours := pidFileIdentity(path); ours {
		return nil, fmt.Errorf("track web already running (pid %d) on %s; stop it with 'track web stop --addr %s'", pid, addr, addr)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create web pid dir: %w", err)
	}
	started, err := processStartTime(os.Getpid())
	if err != nil {
		return nil, fmt.Errorf("read own start time: %w", err)
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(os.Getpid())+"\n"+started+"\n"), 0o644); err != nil {
		return nil, fmt.Errorf("write web pid file: %w", err)
	}
	return func() { _ = os.Remove(path) }, nil
}

// StopWeb terminates the web server on addr: SIGTERM, a short graceful-exit wait, then SIGKILL for a
// straggler, and finally removes the PID file. It reports whether a live process was actually stopped.
// A missing or stale PID file is not an error — the server is simply not running (stopped=false).
// Crucially, a PID file pointing at a recycled PID number never passes: the start-time check fails,
// the file is swept, and nothing is signalled.
func StopWeb(cfg *config.Config, addr string) (stopped bool, err error) {
	path := webPIDPath(cfg, addr)
	pid, ours := pidFileIdentity(path)
	if !ours {
		// Missing, unreadable, stale, or recycled: sweep whatever is there and report not-running.
		_ = os.Remove(path)
		return false, nil
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return false, fmt.Errorf("signal web server: %w", err)
	}
	deadline := time.Now().Add(stopGrace)
	for time.Now().Before(deadline) {
		if !processAlive(pid) {
			_ = os.Remove(path)
			return true, nil
		}
		time.Sleep(stopPoll)
	}
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		return false, fmt.Errorf("kill web server: %w", err)
	}
	_ = os.Remove(path)
	return true, nil
}

// routes registers the API. Every endpoint that names a note — by id, by date, or by term — goes
// through withVault, so the vault it acts on is resolved once at that seam instead of each handler
// defaulting to the vault the server was launched in. Note ids are vault-local and journal ids
// collide across vaults outright, so that default would silently read (and write) the wrong file.
func (s *Server) routes() {
	s.mux.HandleFunc("/api/capabilities", s.handleCapabilities)
	s.mux.HandleFunc("/api/search", s.handleSearch)
	s.mux.HandleFunc("/api/notes", s.withVault(s.handleNotes))
	s.mux.HandleFunc("/api/activity", s.withVault(s.handleActivity))
	s.mux.HandleFunc("/api/agenda", s.withVault(s.handleAgenda))
	s.mux.HandleFunc("/api/journal/lookup", s.handleJournalLookup)
	s.mux.HandleFunc("/api/journal", s.withVault(s.handleJournal))
	s.mux.HandleFunc("/api/resolve", s.withVault(s.handleResolve))
	s.mux.HandleFunc("/api/note", s.withVault(s.handleNote))
	s.mux.HandleFunc("/api/note/meta", s.withVault(s.handleNoteMeta))
	s.mux.HandleFunc("/api/note/comments", s.withVault(s.handleComments))
	s.mux.HandleFunc("/api/note/read", s.withVault(s.handleNoteRead))
	s.mux.HandleFunc("/api/timeline/projects", retiredAgentTimeline)
	s.mux.HandleFunc("/api/timeline/project", retiredAgentTimeline)
	s.mux.HandleFunc("/api/timeline", s.withVault(s.handleTimeline))
	s.mux.HandleFunc("/api/tasks", s.withVault(s.handleTasks))
	s.mux.HandleFunc("/api/task", s.withVault(s.handleTaskSet))
	s.mux.HandleFunc("/api/calendar-activity/range", s.handleCalendarActivityRange)
	s.mux.HandleFunc("/api/calendar-events/range", s.handleCalendarEventsRangeRequest)
	s.mux.HandleFunc("/api/calendar-events/day", s.withVault(s.handleCalendarEventsDay))
	s.mux.HandleFunc("/api/calendar-events", s.withVault(s.handleCalendarEvents))
	s.mux.HandleFunc("/api/calendar-event", s.withVault(s.handleCalendarEvent))
	s.mux.HandleFunc("/api/render", s.withVault(s.handleRender))
	s.mux.HandleFunc("/api/metrics-dashboard", s.withVault(s.handleMetricsDashboard))
	s.mux.HandleFunc("/api/viewspec", s.withVault(s.handleViewSpec))
	s.mux.HandleFunc("/api/asset", s.withVault(s.handleAsset))
	s.mux.HandleFunc("/api/ogp", s.handleOGP)
	s.mux.HandleFunc("/api/hierarchy", s.withVault(s.handleHierarchy))
	s.mux.HandleFunc("/api/graph/local", s.withVault(s.handleLocalGraph))
	s.mux.HandleFunc("/api/graph", s.withVault(s.handleGraph))
	s.mux.HandleFunc("/api/follow", s.handleFollow)
	s.mux.Handle("/api/markdown", s.requestLoopbackOnly(http.HandlerFunc(s.handleMarkdownHandoff)))
	s.mux.Handle("/api/markdown/consume", s.requestLoopbackOnly(http.HandlerFunc(s.handleMarkdownConsume)))
	s.mux.HandleFunc("/api/events", s.handleEvents)
	s.mux.HandleFunc("/api/vaults", s.handleVaults)
	// Archived request records remain readable; no execution or mutation routes survive.
	s.mux.Handle("/api/requests", s.requestLoopbackOnly(s.withVault(s.handleRequests)))
	s.mux.Handle("/api/requests/{id}", s.requestLoopbackOnly(s.withVault(s.handleRequest)))
	s.mux.HandleFunc("/api/agents", retiredAgentRequests)
	s.mux.HandleFunc("/api/requests/{id}/{action}", retiredAgentRequests)
	// Everything that is not an API route is served from the embedded frontend build.
	s.mux.HandleFunc("/", s.handleApp)
}
