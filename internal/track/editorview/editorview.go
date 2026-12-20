// Package editorview presents machine-local, readable symlinks without changing note identity.
// Each title alias points to the canonical ID file. Never copy editor contents back.
package editorview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/note"
)

const Env = "TRACK_EDITOR_VIEW"
const manifestVersion = 1

type Entry struct {
	ID           int64  `json:"id"`
	FileKind     string `json:"file_kind"`
	Path         string `json:"path"`
	EditorPath   string `json:"editor_path"`
	Title        string `json:"title"`
	PreviousPath string `json:"-"`
	VaultDir     string `json:"vault_dir"`
}
type manifest struct {
	Version int              `json:"version"`
	Vault   string           `json:"vault"`
	Entries map[string]Entry `json:"entries"`
}

func Enabled() bool { return os.Getenv(Env) != "" }

// Root requires an explicit owner-private location outside all known vaults. A chosen directory is
// an operator assertion that it is local and not synchronized: unknown sync products cannot be detected.
func Root(cfg *config.Config) (string, error) {
	root := os.Getenv(Env)
	if root == "" {
		return "", errors.New("readable editor view is disabled; set TRACK_EDITOR_VIEW to an absolute, nonsynced local directory")
	}
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return "", errors.New("readable editor views require a local Linux or macOS filesystem; other platforms are unsupported")
	}
	if !filepath.IsAbs(root) {
		return "", errors.New("TRACK_EDITOR_VIEW must be an absolute path")
	}
	root, err := config.CanonicalPath(root)
	if err != nil {
		return "", err
	}
	for _, component := range strings.Split(filepath.ToSlash(root), "/") {
		lower := strings.ToLower(component)
		if strings.HasPrefix(lower, "onedrive") || lower == "dropbox" || lower == "google drive" || lower == "googledrive" || lower == "mobile documents" || lower == "cloudstorage" || lower == "icloud drive" {
			return "", fmt.Errorf("editor view must not be in a known sync directory: %s", root)
		}
	}
	vaults := []string{cfg.VaultDir}
	for _, v := range cfg.Vaults {
		vaults = append(vaults, v)
	}
	for _, v := range vaults {
		cv, err := config.CanonicalPath(v)
		if err != nil {
			return "", err
		}
		if within(root, cv) || within(cv, root) {
			return "", fmt.Errorf("editor view and vault must not overlap: %s", cv)
		}
	}
	return root, nil
}
func within(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func vaultKey(v string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(v)))
	return hex.EncodeToString(sum[:8])
}
func key(kind string, id int64) string { return kind + "/" + strconv.FormatInt(id, 10) }

// SafeTitle v1 preserves Unicode as authored, strips controls/formatting and forbidden punctuation,
// and truncates only the title at a UTF-8 boundary. Full identity is always in the filename suffix.
// NFC conversion is intentionally deferred: IDs and filesystem collision checks provide uniqueness.
func SafeTitle(title string, maxBytes int) string {
	var b strings.Builder
	for _, r := range title {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || strings.ContainsRune(`/\\<>:"|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	title = strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if title == "" || title == "." || title == ".." {
		title = "Untitled"
	}
	if strings.HasPrefix(title, ".") {
		title = "_" + title
	}
	device := strings.ToUpper(strings.SplitN(title, ".", 2)[0])
	reserved := device == "CON" || device == "PRN" || device == "AUX" || device == "NUL"
	if len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) && device[3] >= '1' && device[3] <= '9' {
		reserved = true
	}
	if reserved {
		title = "_" + title
	}
	if len(title) > maxBytes {
		title = title[:maxBytes]
		for !utf8.ValidString(title) {
			title = title[:len(title)-1]
		}
	}
	title = strings.TrimRight(title, ". ")
	if title == "" {
		title = "Untitled"
		if len(title) > maxBytes {
			title = title[:maxBytes]
		}
	}
	return title
}
func privateDir(path string, create bool) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && create {
		// Another publisher can create the directory between Lstat and Mkdir.
		// Validate its type and permissions below in either case.
		if err = os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("editor view directory is not a real directory: %s", path)
	}
	if info.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("editor view directory must be owner-private (0700): %s", path)
	}
	return nil
}
func layout(cfg *config.Config, create bool) (string, error) {
	root, err := Root(cfg)
	if err != nil {
		return "", err
	}
	if create {
		if err = os.MkdirAll(filepath.Dir(root), 0700); err != nil {
			return "", err
		}
	}
	if err = privateDir(root, create); err != nil {
		return "", err
	}
	vault, err := config.CanonicalPath(cfg.VaultDir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(root, vaultKey(vault))
	if err = privateDir(dir, create); err != nil {
		return "", err
	}
	return dir, nil
}
func readManifest(cfg *config.Config, dir string, allowMissing bool) (manifest, error) {
	vault, err := config.CanonicalPath(cfg.VaultDir)
	if err != nil {
		return manifest{}, err
	}
	m := manifest{Version: manifestVersion, Vault: vault, Entries: map[string]Entry{}}
	path := filepath.Join(dir, "manifest.json")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && allowMissing {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return m, fmt.Errorf("unsafe editor manifest: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return m, err
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return m, err
	}
	return m, m.validate(vault)
}

func (m manifest) validate(vault string) error {
	if m.Version != manifestVersion || m.Vault != vault || m.Entries == nil {
		return errors.New("editor manifest version or canonical vault identity mismatch")
	}
	for k, e := range m.Entries {
		if k != key(e.FileKind, e.ID) {
			return errors.New("editor manifest identity key mismatch")
		}
	}
	return nil
}
func writeManifest(dir string, m manifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".manifest-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if _, err = f.Write(append(raw, '\n')); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp, filepath.Join(dir, "manifest.json"))
}
func canonicalEntry(cfg *config.Config, kind string, id int64, title string) (Entry, error) {
	if (kind != config.KindNote && kind != config.KindJournal) || id <= 0 {
		return Entry{}, errors.New("editor view supports positive note/journal IDs only")
	}
	vault, err := config.CanonicalPath(cfg.VaultDir)
	if err != nil {
		return Entry{}, err
	}
	path := filepath.Join(vault, filepath.Base(filepath.Dir(cfg.PathForKind(kind, id))), strconv.FormatInt(id, 10)+cfg.PrimaryExt())
	// Reject symlinked canonical kind directories and masters, including dangling links.
	d, err := os.Lstat(filepath.Dir(path))
	if err != nil {
		return Entry{}, err
	}
	if !d.IsDir() || d.Mode()&os.ModeSymlink != 0 {
		return Entry{}, errors.New("canonical kind directory must not be a symlink")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return Entry{}, fmt.Errorf("canonical note unavailable; do not recreate it through an alias: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Entry{}, errors.New("canonical note must be a regular file")
	}
	return Entry{ID: id, FileKind: kind, Path: path, Title: title, VaultDir: vault, EditorPath: path}, nil
}
func validateAlias(cfg *config.Config, dir string, e Entry) (Entry, error) {
	expected, err := canonicalEntry(cfg, e.FileKind, e.ID, e.Title)
	if err != nil {
		return Entry{}, err
	}
	if e.Path != expected.Path {
		return Entry{}, errors.New("editor manifest entry does not match canonical identity")
	}
	if err := checkAlias(cfg, dir, e, expected.VaultDir); err != nil {
		return Entry{}, err
	}
	return e, nil
}
func checkAlias(cfg *config.Config, dir string, e Entry, vault string) error {
	if e.VaultDir != vault || filepath.Dir(e.EditorPath) != filepath.Join(dir, e.FileKind) || !strings.HasSuffix(filepath.Base(e.EditorPath), "--"+strconv.FormatInt(e.ID, 10)+cfg.PrimaryExt()) {
		return errors.New("editor manifest entry does not match canonical identity")
	}
	if err := privateDir(filepath.Dir(e.EditorPath), false); err != nil {
		return err
	}
	info, err := os.Lstat(e.EditorPath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("editor recovery conflict: %s is no longer a symlink; its content is preserved, do not overwrite the master", e.EditorPath)
	}
	target, err := os.Readlink(e.EditorPath)
	if err != nil {
		return err
	}
	if target != e.Path {
		return fmt.Errorf("editor alias target changed: %s", e.EditorPath)
	}
	return nil
}

// Editors resolve ../assets against the buffer name, including when it is an
// alias. Link the shared directory once per vault, even before the first import.
func ensureAssets(dir, vault string) error {
	path := filepath.Join(dir, config.AssetsDirName)
	target := filepath.Join(vault, config.AssetsDirName)
	if err := os.Symlink(target, path); err != nil {
		if !os.IsExist(err) {
			return err
		}
		if existing, err := os.Readlink(path); err != nil || existing != target {
			return fmt.Errorf("unowned editor view occupant: %s", path)
		}
	}
	return nil
}

// A CLI open can overlap the LSP publishing backlink aliases. Wait briefly
// for a live publisher, but never remove or take over another process's lock.
func acquirePublicationLock(dir string) (string, error) {
	lock := filepath.Join(dir, ".publish-lock")
	deadline := time.Now().Add(100 * time.Millisecond)
	for {
		err := os.Mkdir(lock, 0700)
		if err == nil {
			return lock, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		if !time.Now().Before(deadline) {
			return "", fmt.Errorf("editor view publication is locked; if a process crashed, reconcile the lock manually: %w", err)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Ensure returns the current readable name, refreshing it when a title changes.
func Ensure(cfg *config.Config, kind string, id int64, title string) (Entry, error) {
	if !Enabled() {
		return canonicalEntry(cfg, kind, id, title)
	}
	entries, err := EnsureAll(cfg, []Entry{{FileKind: kind, ID: id, Title: title}})
	if err != nil {
		return Entry{}, err
	}
	return entries[0], nil
}

// EnsureAll publishes a whole set under one lock. Only ID, FileKind and Title
// are inputs. Never trust a caller's paths, even when refreshing a known ID.
func EnsureAll(cfg *config.Config, requested []Entry) ([]Entry, error) {
	dir, err := layout(cfg, true)
	if err != nil {
		return nil, err
	}
	lock, err := acquirePublicationLock(dir)
	if err != nil {
		return nil, err
	}
	defer os.Remove(lock)
	m, err := readManifest(cfg, dir, true)
	if err != nil {
		return nil, err
	}
	if err = ensureAssets(dir, m.Vault); err != nil {
		return nil, err
	}

	rows := make([]Entry, 0, len(requested))
	var updates []aliasChange
	seen := map[string]bool{}
	for _, req := range requested {
		e, err := canonicalEntry(cfg, req.FileKind, req.ID, req.Title)
		if err != nil {
			return nil, err
		}
		k := key(e.FileKind, e.ID)
		if seen[k] {
			return nil, fmt.Errorf("duplicate editor identity %s", k)
		}
		seen[k] = true
		old, exists := m.Entries[k]
		if exists {
			// Missing sidecars can be transient during sync. An empty fallback
			// must not retire a known title while the metadata is unavailable.
			if e.Title == "" && old.Title != "" {
				if _, found, err := note.ReadMetadata(cfg.MetadataPath(e.ID)); err != nil || !found {
					e.Title = old.Title
				}
			}
			if err = checkPrevious(cfg, dir, old, e); err != nil {
				return nil, err
			}
		}
		kindDir := filepath.Join(dir, e.FileKind)
		if err = privateDir(kindDir, true); err != nil {
			return nil, err
		}
		suffix := "--" + strconv.FormatInt(e.ID, 10) + cfg.PrimaryExt()
		budget := min(240-len(suffix), 3800-len(kindDir)-1-len(suffix))
		if budget < 8 {
			return nil, errors.New("editor view root is too long for a readable filename")
		}
		e.EditorPath = filepath.Join(kindDir, SafeTitle(e.Title, budget)+suffix)
		if old != e {
			updates = append(updates, aliasChange{old, e})
			m.Entries[k] = e
			if old.EditorPath != e.EditorPath {
				e.PreviousPath = old.EditorPath
			}
		}
		rows = append(rows, e)
	}
	if len(updates) == 0 {
		return rows, nil
	}
	// Create before retiring the old spelling. Roll back only symlinks whose
	// targets still match this publication if a later entry or manifest fails.
	var created, retire, removed []Entry
	committed := false
	defer func() {
		if committed {
			return
		}
		for _, e := range created {
			_ = removeOwned(e)
		}
		for _, e := range removed {
			_ = os.Symlink(e.Path, e.EditorPath)
		}
	}()
	for _, change := range updates {
		old, e := change.old, change.next
		if old.EditorPath == e.EditorPath && old.Path == e.Path {
			continue
		}
		same := old.EditorPath == e.EditorPath
		if info, err := os.Lstat(e.EditorPath); err == nil {
			// APFS can resolve both case spellings to the same directory entry.
			before, err := os.Lstat(old.EditorPath)
			if err != nil || !os.SameFile(info, before) {
				return nil, fmt.Errorf("unowned editor view occupant: %s", e.EditorPath)
			}
			same = true
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		if same {
			if err := removeOwned(old); err != nil {
				return nil, err
			}
			removed = append(removed, old)
		} else if old.EditorPath != "" {
			retire = append(retire, old)
		}
		if err := os.Symlink(e.Path, e.EditorPath); err != nil {
			return nil, err
		}
		created = append(created, e)
	}
	if err = writeManifest(dir, m); err != nil {
		return nil, err
	}
	committed = true
	for _, e := range retire {
		if err := removeOwned(e); err != nil {
			return nil, fmt.Errorf("published current name but could not retire %s: %w", e.EditorPath, err)
		}
	}
	return rows, nil
}

type aliasChange struct{ old, next Entry }

func removeOwned(e Entry) error {
	target, err := os.Readlink(e.EditorPath)
	if err != nil {
		return err
	}
	if target != e.Path {
		return fmt.Errorf("editor alias target changed: %s", e.EditorPath)
	}
	return os.Remove(e.EditorPath)
}

// A move between page and record can leave a dangling alias. Permit that
// single transition only when the old master is gone and the link is intact.
func checkPrevious(cfg *config.Config, dir string, old, next Entry) error {
	if old.Path == next.Path {
		_, err := validateAlias(cfg, dir, old)
		return err
	}
	other := config.RecordDirName
	if filepath.Base(filepath.Dir(next.Path)) == config.RecordDirName {
		other = config.PageDirName
	}
	if !cfg.SplitDocuments || next.FileKind != config.KindNote || old.Path != filepath.Join(next.VaultDir, other, filepath.Base(next.Path)) {
		return errors.New("editor manifest entry does not match canonical identity")
	}
	if _, err := os.Lstat(old.Path); !os.IsNotExist(err) {
		return errors.New("previous master is still present or inaccessible")
	}
	return checkAlias(cfg, dir, old, next.VaultDir)
}

// Resolve validates a canonical path or exact, manifest-owned alias. Numeric alias suffixes alone
// never confer identity. It performs no writes and never repairs a dangling or replaced alias.
func Resolve(cfg *config.Config, path string) (Entry, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Entry{}, err
	}
	absolute = filepath.Clean(absolute)
	if Enabled() {
		root, err := Root(cfg)
		if err != nil {
			return Entry{}, err
		}
		if within(absolute, root) {
			dir, err := layout(cfg, false)
			if err != nil {
				return Entry{}, err
			}
			m, err := readManifest(cfg, dir, false)
			if err != nil {
				return Entry{}, err
			}
			return m.resolve(cfg, dir, absolute)
		}
	}
	// Canonical vault-prefix symlinks remain supported, but arbitrary title-file symlinks do not.
	id, err := note.IDFromPath(absolute)
	if err != nil {
		return Entry{}, err
	}
	kind, ok := cfg.KindFromPath(absolute)
	if !ok {
		return Entry{}, errors.New("path is not a canonical vault note or approved editor alias")
	}
	e, err := canonicalEntry(cfg, kind, id, "")
	if err != nil {
		return Entry{}, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return Entry{}, err
	}
	if resolved != e.Path {
		return Entry{}, errors.New("path target does not match canonical note identity")
	}
	return e, nil
}

// ViewRoot returns the validated vault-specific root (it does not create it).
func ViewRoot(cfg *config.Config) (string, error) { return layout(cfg, false) }

// IsViewPath is only a routing hint. Call Discover/Resolve before trusting an identity.
func IsViewPath(path string) bool {
	root := os.Getenv(Env)
	if root == "" || !filepath.IsAbs(root) {
		return false
	}
	root, err := config.CanonicalPath(root)
	if err != nil {
		return false
	}
	path, err = filepath.Abs(path)
	return err == nil && within(filepath.Clean(path), root)
}

// Discover obtains a view path's vault from its private manifest and then validates the complete
// identity. This is used at the CLI boundary before the active vault has been selected.
func Discover(path string) (*config.Config, Entry, error) {
	if !IsViewPath(path) {
		return nil, Entry{}, errors.New("path is outside the configured editor view")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, Entry{}, err
	}
	root, err := config.CanonicalPath(os.Getenv(Env))
	if err != nil {
		return nil, Entry{}, err
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil {
		return nil, Entry{}, err
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 3 || (parts[1] != config.KindNote && parts[1] != config.KindJournal) {
		return nil, Entry{}, errors.New("not an editor alias layout")
	}
	if err = privateDir(root, false); err != nil {
		return nil, Entry{}, err
	}
	dir := filepath.Dir(filepath.Dir(absolute))
	if err = privateDir(dir, false); err != nil {
		return nil, Entry{}, err
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	info, err := os.Lstat(manifestPath)
	if err != nil {
		return nil, Entry{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, Entry{}, errors.New("unsafe editor manifest")
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, Entry{}, err
	}
	var m manifest
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, Entry{}, err
	}
	cfg, err := config.LoadAt(m.Vault)
	if err != nil {
		return nil, Entry{}, err
	}
	expected, err := layout(cfg, false)
	if err != nil {
		return nil, Entry{}, err
	}
	if expected != dir {
		return nil, Entry{}, errors.New("editor manifest directory does not match its vault identity")
	}
	if err := m.validate(cfg.VaultDir); err != nil {
		return nil, Entry{}, err
	}
	e, err := m.resolve(cfg, dir, absolute)
	return cfg, e, err
}

func (m manifest) resolve(cfg *config.Config, dir, absolute string) (Entry, error) {
	for _, e := range m.Entries {
		if e.EditorPath == absolute {
			return validateAlias(cfg, dir, e)
		}
	}
	return Entry{}, errors.New("path is not a manifest-owned editor alias")
}

// Initialize prepares an empty view without adding aliases. Publication is serialized exactly like
// Ensure; an interrupted lock is never guessed stale or automatically removed by a later process.
func Initialize(cfg *config.Config) (string, error) {
	dir, err := layout(cfg, true)
	if err != nil {
		return "", err
	}
	lock, err := acquirePublicationLock(dir)
	if err != nil {
		return "", err
	}
	defer os.Remove(lock)
	m, err := readManifest(cfg, dir, true)
	if err != nil {
		return "", err
	}
	if _, err = os.Lstat(filepath.Join(dir, "manifest.json")); os.IsNotExist(err) {
		if err = writeManifest(dir, m); err != nil {
			return "", err
		}
	}
	return dir, nil
}
