package migration

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/newdir"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/site"
	"github.com/ttak0422/track/internal/track/store"
	"github.com/ttak0422/track/internal/track/vaultfile"
	"gopkg.in/yaml.v3"
)

// ImportedPage is also the durable, vault-relative source map. Keep absolute
// machine paths, the preview token and excerpts of the prose out of the vault.
type ImportedPage struct {
	Source      string `json:"source"`
	ID          int64  `json:"id"`
	Path        string `json:"path"`
	Title       string `json:"title"`
	TitleSource string `json:"title_source"`
	Slug        string `json:"slug,omitempty"`
	SHA256      string `json:"sha256"`
}

type DirectoryReport struct {
	Source      string         `json:"source"`
	Destination string         `json:"destination"`
	Files       []ImportedPage `json:"files"`
	Rewritten   int            `json:"rewritten_links"`
	Diff        []LineChange   `json:"diff"`
	Skipped     []SkippedLink  `json:"skipped"`
	Token       string         `json:"token"`
	Applied     bool           `json:"applied"`
}

// Only visible, regular Markdown files participate. Read through Track's
// bounded workers. A failed listing, invalid text or changed input is fatal.
func readDirectory(source string) (map[string]string, error) {
	bodies := map[string]string{}
	var visit func(string) error
	visit = func(dir string) error {
		absolute := filepath.Join(source, filepath.FromSlash(dir))
		info, err := vaultfile.Lstat(absolute)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected a real source directory: %s", absolute)
		}
		entries, err := vaultfile.ReadDir(absolute)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := path.Join(dir, entry.Name())
			switch {
			case strings.EqualFold(entry.Name(), ".track"):
				return fmt.Errorf("found a vault at %s; import a plain Markdown directory", absolute)
			case strings.HasPrefix(entry.Name(), "."):
				continue
			case !utf8.ValidString(name) || strings.ContainsAny(name, "\\\r\n"):
				return fmt.Errorf("unsupported source name %q", name)
			case entry.Type()&os.ModeSymlink != 0:
				return fmt.Errorf("refusing symbolic link %s", name)
			case entry.IsDir():
				if err := visit(name); err != nil {
					return err
				}
				continue
			case !strings.EqualFold(path.Ext(name), ".md"):
				continue
			}
			file := filepath.Join(source, filepath.FromSlash(name))
			before, err := vaultfile.Lstat(file)
			if err != nil {
				return err
			}
			if !before.Mode().IsRegular() {
				return fmt.Errorf("expected a regular Markdown file: %s", name)
			}
			raw, err := vaultfile.Read(file)
			if err != nil {
				return err
			}
			after, err := vaultfile.Lstat(file)
			if err != nil || vaultfile.Version(file, before) != vaultfile.Version(file, after) {
				return fmt.Errorf("source changed during import: %s", name)
			}
			if bytes.IndexByte(raw, 0) >= 0 {
				return fmt.Errorf("binary content in %s", name)
			}
			if _, _, legacy := note.SplitLegacyFootmatter(string(raw)); legacy {
				return fmt.Errorf("legacy Track metadata in %s; import plain Markdown only", name)
			}
			bodies[name] = string(raw)
		}
		return nil
	}
	if err := visit(""); err != nil {
		return nil, err
	}
	if len(bodies) == 0 {
		return nil, errors.New("no visible Markdown files to import")
	}
	return bodies, nil
}

func stem(name string) string {
	return strings.TrimSuffix(name, path.Ext(name))
}

// The retired directory publisher numbered top-level files by sorted stem
// starting at one. Freeze precisely those addresses independently of new IDs.
func directorySlugs(bodies map[string]string) (map[string]string, error) {
	var names []string
	for name := range bodies {
		if path.Dir(name) == "." {
			names = append(names, stem(name))
		}
	}
	slices.Sort(names)
	slugs := map[string]string{}
	for i, name := range names {
		if _, exists := slugs[name]; exists {
			return nil, fmt.Errorf("duplicate top-level filename stem %q", name)
		}
		slugs[name] = site.PublishID(int64(i + 1))
	}
	return slugs, nil
}

// The preview owns the ID bucket. Applying it tomorrow must reproduce the
// displayed IDs and creation date, even when the machine's time zone changes.
func importTime(token string) (time.Time, error) {
	if token == "" {
		return time.Now().UTC().Truncate(time.Second), nil
	}
	sec, digest, ok := strings.Cut(token, "-")
	t, err := strconv.ParseInt(sec, 10, 64)
	if !ok || err != nil || t <= 0 || t > 253402300799 || len(digest) != sha256.Size*2 {
		return time.Time{}, errors.New("invalid import preview token")
	}
	return time.Unix(t, 0).UTC(), nil
}

func (r *DirectoryReport) prepare(bodies map[string]string, when time.Time) (map[string][]byte, error) {
	slugs, err := directorySlugs(bodies)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{".track/config.yml": []byte("link_format: id-v1\n")}
	targets := newDirectoryTargets()
	for i, name := range slices.Sorted(maps.Keys(bodies)) {
		title, origin := importTitle(name, bodies[name])
		if title == "" || strings.ContainsAny(title, "\r\n\x00") {
			return nil, fmt.Errorf("invalid page title in %s", name)
		}
		if err := config.ValidateLinkTitle(link.IDFormat, title); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		id := when.UnixMilli() + int64(i)
		page := ImportedPage{
			Source: name, ID: id, Path: fmt.Sprintf("page/%d.md", id), Title: title,
			TitleSource: origin, Slug: slugs[stem(name)], SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(bodies[name]))),
		}
		if err := targets.add(page); err != nil {
			return nil, err
		}
		meta := note.Metadata{Version: note.MetadataVersionV8, Title: title, Slug: page.Slug, Created: when.Format("2006-01-02")}
		sidecar, err := yaml.Marshal(meta)
		if err != nil {
			return nil, err
		}
		files[fmt.Sprintf(".track/notes/%d.yaml", id)] = sidecar
		r.Files = append(r.Files, page)
	}
	for _, page := range r.Files {
		body, err := targets.rewrite(r, page.Source, bodies[page.Source])
		if err != nil {
			return nil, err
		}
		if len(body) > vaultfile.MaxReadBytes {
			return nil, fmt.Errorf("converted page exceeds the read limit: %s", page.Source)
		}
		files[page.Path] = []byte(body)
	}
	manifest, err := json.Marshal(r.Files)
	if err != nil {
		return nil, err
	}
	files[".track/import-dir.json"] = append(manifest, '\n')
	// Bind the review to both roots, the complete source set and the resulting
	// bytes, including metadata and settings. A matching diff alone is unsafe.
	h := sha256.New()
	enc := json.NewEncoder(h)
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := enc.Encode([]any{name, sha256.Sum256(files[name])}); err != nil {
			return nil, err
		}
	}
	r.Token = fmt.Sprintf("%d-%x", when.Unix(), h.Sum(nil))
	return files, nil
}

// Directory previews a plain Markdown tree by default. An exact preview token
// authorizes creating a separate v1 copy only, never changing the active vault.
func Directory(source, dest, token string) (DirectoryReport, error) {
	r := DirectoryReport{Diff: []LineChange{}, Skipped: []SkippedLink{}}
	when, err := importTime(token)
	if err != nil {
		return r, err
	}
	if source == "" || dest == "" {
		return r, errors.New("--src DIR and --out NEW_DIR are required")
	}
	abs, err := filepath.Abs(source)
	if err != nil {
		return r, err
	}
	if info, err := vaultfile.Lstat(abs); err != nil {
		return r, err
	} else if !info.IsDir() {
		return r, fmt.Errorf("expected a real source directory: %s", abs)
	}
	r.Source, err = vaultfile.EvalSymlinks(abs)
	if err != nil {
		return r, err
	}
	r.Destination, err = newdir.Destination(dest, r.Source)
	if err != nil {
		return r, err
	}
	bodies, err := readDirectory(r.Source)
	if err != nil {
		return r, err
	}
	files, err := r.prepare(bodies, when)
	if err != nil {
		return r, err
	}
	if token == "" {
		return r, nil
	}
	if token != r.Token {
		return r, errors.New("import preview does not match the source, destination or planned files; preview again")
	}
	err = newdir.Write(r.Destination, r.Source, files, func(stage string) error {
		if err := r.verify(stage, files); err != nil {
			return err
		}
		current, err := readDirectory(r.Source)
		if err != nil {
			return err
		}
		if !maps.Equal(bodies, current) {
			return errors.New("source files changed during import; preview again")
		}
		return nil
	})
	r.Applied = err == nil
	return r, err
}

// Verify with the normal vault loader and a private, disposable index. Never
// create a cache for the temporary path in the user's configured cache tree.
func (r *DirectoryReport) verify(stage string, files map[string][]byte) error {
	cfg, err := config.LoadAt(stage)
	if err != nil {
		return err
	}
	if !cfg.SplitDocuments || cfg.LinkFormat != link.IDFormat || cfg.PrimaryExt() != ".md" {
		return errors.New("unexpected imported vault layout or link format")
	}
	if _, err := cfg.EnsureVaultSkeleton(); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "track-import-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cfg.DBPath = filepath.Join(tmp, "index.db")
	db, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer db.Close()
	checked, err := index.New(cfg, db).FullStrict()
	if err != nil {
		return err
	}
	if checked.Indexed != len(r.Files) {
		return errors.New("incomplete import index")
	}
	for _, page := range r.Files {
		n, err := note.ReadFile(cfg.NotePath(page.ID), cfg)
		if err != nil {
			return err
		}
		if n.ID != page.ID || n.Meta.Title != page.Title || n.Meta.Slug != page.Slug ||
			n.Body != strings.TrimRight(string(files[page.Path]), "\n") {
			return fmt.Errorf("verification failed for %s", page.Source)
		}
	}
	return nil
}
