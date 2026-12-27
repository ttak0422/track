// Package site publishes selected notes as HTML or an external frontend bundle.
package site

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/export"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/staticapp"
	"github.com/ttak0422/track/internal/track/store"
)

// Options selects which notes go into the static site and which one is the entry page.
type Options struct {
	Root        int64    // entry note id, the site's landing page
	IDs         []int64  // additional note ids to publish; Root is always included
	Calendar    bool     // include the calendar view (and per-day pages) in the published site
	BaseURL     string   // absolute site origin for og:image / og:url in the prerender ("" omits them)
	Share       bool     // include static note sharing actions (requires BaseURL for absolute links)
	Apps        []string // explicitly allowlisted vault apps to copy into the site
	AppsBaseURL string   // optional absolute prefix for externally hosted /apps/<name>/ links

	// RejectConfidential refuses a flagged selection and requires a new output directory.
	RejectConfidential bool
}

// Result reports what a build produced.
type Result struct {
	OutDir  string   `json:"out"`
	Notes   []int64  `json:"notes"`            // published note ids
	Assets  []string `json:"assets,omitempty"` // asset paths copied under <out>/assets
	Apps    []string `json:"apps,omitempty"`   // explicitly published app names
	Missing []string `json:"missing_assets,omitempty"`
}

// Build writes standalone HTML unless a caller supplies a legacy frontend build.
func Build(cfg *config.Config, st *store.Store, opts Options, frontendDir, outDir string) (Result, error) {
	if opts.Root == 0 {
		return Result{}, fmt.Errorf("root note id is required")
	}
	baseURL, err := normalizeBaseURL(opts.BaseURL)
	if err != nil {
		return Result{}, err
	}
	appsBaseURL, err := normalizeAppsBaseURL(opts.AppsBaseURL)
	if err != nil {
		return Result{}, err
	}
	apps, err := validateApps(cfg.VaultDir, opts.Apps)
	if err != nil {
		return Result{}, err
	}
	if err := rejectAppsOutputOverlap(cfg.VaultDir, outDir); err != nil {
		return Result{}, err
	}
	ids := dedupIDs(append([]int64{opts.Root}, opts.IDs...))
	inSet := make(map[int64]bool, len(ids))
	for _, id := range ids {
		inSet[id] = true
	}

	// Paths are derived from each note's indexed file kind (the caller reindexed just before), so a
	// selection can include journals, which live under journal/ rather than note/.
	refs, err := st.AllNotes()
	if err != nil {
		return Result{}, fmt.Errorf("list notes: %w", err)
	}
	kinds := make(map[int64]string, len(refs))
	for _, ref := range refs {
		kinds[ref.NoteID] = ref.FileKind
	}

	assetSrc := cfg.AssetsDir()
	docs := make([]doc, 0, len(ids))
	upKeys := make([][]string, 0, len(ids))
	for _, id := range ids {
		n, err := note.ParseFile(cfg.PathForKind(kinds[id], id), cfg)
		if err != nil {
			return Result{}, fmt.Errorf("load note %d: %w", id, err)
		}
		// Check the same metadata we are about to publish, including the resolved
		// landing note. A separate index query could disagree with this snapshot.
		if opts.RejectConfidential {
			flags, err := note.NormalizeFlags(n.Meta.Flags)
			if err != nil {
				return Result{}, fmt.Errorf("--reject-confidential: note %d has invalid flags", id)
			}
			if slices.Contains(flags, note.FlagConfidential) {
				return Result{}, fmt.Errorf("--reject-confidential: selected note %d is marked CONFIDENTIAL", id)
			}
		}
		body, err := export.WebBody(n.Body)
		if err != nil {
			return Result{}, fmt.Errorf("render note %d: %w", id, err)
		}
		props := note.CollectProps(n.Meta, n.Body)
		keys := []string{noteTitle(n)}
		if cfg.LinkFormat == link.IDFormat {
			keys = append(keys, publishedLinkKey(link.IDKey(id), cfg.LinkFormat, cfg.VaultName))
		}
		docs = append(docs, doc{
			id: id,
			// A note may pin the URL it is already published at (see slugOf).
			slug:       n.Meta.Slug,
			title:      noteTitle(n),
			kind:       n.Kind,
			tags:       n.Meta.Tags,
			flags:      n.Meta.Flags,
			days:       note.ActivityDays(n.Kind, n.Meta),
			created:    n.Meta.Created,
			mtime:      n.Mtime,
			path:       cfg.PathForKind(n.Kind, id),
			body:       body,
			keys:       keys,
			linkFormat: cfg.LinkFormat,
			vaultName:  cfg.VaultName,
			assets:     CollectAssets(n.Body),
			desc:       n.Meta.Description,
			image:      strings.TrimPrefix(n.Meta.Image, "assets/"),
			icon:       cfg.NoteIcon(n.Kind, n.Meta.Tags, n.Meta.Icon),
			assetSrc:   assetSrc,
			dataDir:    cfg.DataDir(),
			props:      props,
		})
		upKeys = append(upKeys, note.UpTargets(props))
	}
	// The "up" relation follows the source vault's link format; parents outside the
	// published set are skipped, like every other out-of-set link.
	for i := range docs {
		for _, key := range upKeys[i] {
			if name, local, qualified := link.SplitVaultRef(key, func(name string) bool { _, ok := cfg.Vaults[name]; return ok }); qualified {
				if name != cfg.VaultName {
					continue
				}
				key = local
			}
			if ref, found, err := st.ResolveLink(key, cfg.LinkFormat); err != nil {
				return Result{}, err
			} else if found && inSet[ref.NoteID] {
				docs[i].up = append(docs[i].up, ref.NoteID)
			}
		}
		for j := range docs[i].props {
			if docs[i].props[j].Type == "link" {
				docs[i].props[j].Value = publishedLinkKey(docs[i].props[j].Value, cfg.LinkFormat, cfg.VaultName)
			}
		}
	}

	edges, err := vaultEdges(st, inSet)
	if err != nil {
		return Result{}, err
	}

	// The site icon (config web.icon) replaces the brand mark and favicon on the published site. A
	// configured icon that is missing fails the build: publishing a site without its brand silently
	// is worse than stopping.
	iconSrc := ""
	if cfg.WebIcon != "" {
		iconSrc = filepath.Join(cfg.VaultDir, filepath.FromSlash(cfg.WebIcon))
		if _, err := os.Stat(iconSrc); err != nil {
			return Result{}, fmt.Errorf("web.icon: %s: not found", cfg.WebIcon)
		}
	}
	if opts.RejectConfidential {
		// Reusing an earlier export can leave old pages and assets reachable.
		// Reserve a fresh destination only after checking the entire selection.
		outDir = filepath.Clean(outDir)
		if err := os.MkdirAll(filepath.Dir(outDir), 0o755); err != nil {
			return Result{}, err
		}
		if err := os.Mkdir(outDir, 0o755); err != nil {
			return Result{}, fmt.Errorf("--reject-confidential requires a new output directory: %w", err)
		}
	}
	return writeBundle(docs, edges, opts.Root, opts.Calendar, opts.Share, baseURL, appsBaseURL, cfg.VaultDir, apps, iconSrc, frontendDir, outDir)
}

func validateApps(vaultDir string, names []string) ([]string, error) {
	seen := make(map[string]bool, len(names))
	var apps []string
	for _, name := range names {
		if !staticapp.ValidName(name) {
			return nil, fmt.Errorf("invalid app name %q", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		root, err := staticapp.Open(vaultDir, name)
		if err != nil {
			return nil, fmt.Errorf("app %q: %w", name, err)
		}
		err = staticapp.CheckIndex(root)
		root.Close()
		if err != nil {
			return nil, fmt.Errorf("app %q: %w", name, err)
		}
		apps = append(apps, name)
	}
	sort.Strings(apps)
	return apps, nil
}

func rejectAppsOutputOverlap(vaultDir, outDir string) error {
	appsDir := filepath.Join(vaultDir, staticapp.DirName)
	appsCanonical, err := config.CanonicalPath(appsDir)
	if err != nil {
		return fmt.Errorf("resolve apps directory: %w", err)
	}
	outCanonical, err := config.CanonicalPath(outDir)
	if err != nil {
		return fmt.Errorf("resolve output directory: %w", err)
	}
	if pathContains(appsCanonical, outCanonical) || pathContains(outCanonical, appsCanonical) {
		return fmt.Errorf("output directory %q overlaps the vault apps directory %q", outDir, appsDir)
	}
	return nil
}

func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && (rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
}

// normalizeBaseURL keeps the origin used by canonical metadata, sharing, and the sitemap in one
// form. A sitemap cannot use a relative or query-bearing base, and accepting one would produce a
// site whose crawler URLs disagree with the deployment URL the flag is meant to describe.
func normalizeBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("base-url must be an absolute http(s) URL (got %q)", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("base-url must not contain a query or fragment (got %q)", raw)
	}
	return strings.TrimRight(raw, "/"), nil
}

// normalizeAppsBaseURL validates an optional origin/path prefix used before the stable /apps/<name>/
// route. Unlike BaseURL it does not describe the site or participate in the data lock key.
func normalizeAppsBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("apps-base-url must be an absolute http(s) URL (got %q)", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("apps-base-url must not contain a query or fragment (got %q)", raw)
	}
	return strings.TrimRight(raw, "/"), nil
}

// vaultEdges returns only links whose endpoints are both published. Whole-vault size
// statistics must not cross this boundary; the bundle derives its sizes from these edges.
func vaultEdges(st *store.Store, inSet map[int64]bool) ([]edge, error) {
	g, err := st.FullGraph()
	if err != nil {
		return nil, fmt.Errorf("graph: %w", err)
	}
	var edges []edge
	for _, e := range g.Edges {
		if inSet[e.SourceID] && inSet[e.TargetID] {
			edges = append(edges, edge{src: e.SourceID, dst: e.TargetID})
		}
	}
	return edges, nil
}

func noteTitle(n *note.Note) string {
	if t := n.Meta.Title; t != "" {
		return t
	}
	return fmt.Sprintf("%d", n.ID)
}

func dedupIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func sortedKeys(m map[string]map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
