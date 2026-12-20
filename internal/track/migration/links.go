package migration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
	"github.com/ttak0422/track/internal/track/notedata"
	"github.com/ttak0422/track/internal/track/store"
	"github.com/ttak0422/track/internal/track/vaultfile"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type LinkReport struct {
	Vault     string        `json:"vault"`
	Token     string        `json:"token,omitempty"`
	Applied   bool          `json:"applied"`
	Backup    string        `json:"backup,omitempty"`
	Rewritten int           `json:"rewritten_links"`
	Diff      []LineChange  `json:"diff"`
	Skipped   []SkippedLink `json:"skipped"`
}

type LineChange struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type SkippedLink struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

type linkEdit struct {
	path          string
	before, after []byte
}

type linkVault struct {
	cfg      *config.Config
	titles   map[string][]int64
	versions map[string]*vaultfile.NoteRead
	checked  map[string]error
}

// Stage reads the current documents without upgrading sidecars or using cached
// title resolution, which returns the lowest ID when a title is ambiguous.
func readLinkVault(cfg *config.Config, s *store.Store) (*linkVault, []*note.Note, error) {
	snap, err := index.New(cfg, s).Stage(context.Background(), nil)
	if err != nil {
		return nil, nil, err
	}
	if snap.State.Partial {
		return nil, nil, fmt.Errorf("incomplete vault scan: %s: %s", snap.State.Issues[0].Path, snap.State.Issues[0].Reason)
	}
	slices.SortFunc(snap.Notes, func(a, b *note.Note) int { return strings.Compare(a.Path, b.Path) })
	v := &linkVault{
		cfg: cfg, titles: make(map[string][]int64),
		versions: make(map[string]*vaultfile.NoteRead), checked: make(map[string]error),
	}
	seen := map[int64]bool{}
	for _, n := range snap.Notes {
		if n.ID <= 0 || seen[n.ID] {
			return nil, nil, fmt.Errorf("invalid or duplicate document ID %d at %s", n.ID, n.Path)
		}
		seen[n.ID] = true
		v.versions[n.Path] = vaultfile.VersionOnly(n.Snapshot)
		if n.Meta.Title != "" {
			v.titles[n.Meta.Title] = append(v.titles[n.Meta.Title], n.ID)
		}
	}
	return v, snap.Notes, nil
}

// A sync can change a title while a different vault is being scanned.
func (v *linkVault) verify() error {
	for path, version := range v.versions {
		id, err := note.IDFromPath(path)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(context.Background(), vaultfile.ReadTimeout)
		err = vaultfile.VerifyNote(ctx, path, v.cfg.MetadataPath(id), version)
		cancel()
		if err != nil {
			return fmt.Errorf("cannot verify %s: %w", path, err)
		}
	}
	return nil
}

type linkResolver struct {
	local  *linkVault
	remote map[string]*linkVault
}

func (r *linkResolver) resolve(key string) (target, reason string) {
	cfg := r.local.cfg
	name, title, qualified := link.SplitVaultRef(key, func(name string) bool {
		_, ok := cfg.Vaults[name]
		return ok
	})
	v := r.local
	prefix := ""
	if !qualified || name == cfg.VaultName && len(v.titles[key]) > 0 {
		title = key
	}
	if id, explicit := link.ExplicitID(title, link.IDFormat); explicit {
		if id == 0 {
			return "", "malformed ID"
		}
		return "", "" // Already stable.
	}
	if strings.Contains(title, ":id:") {
		return "", "reserved ID syntax"
	}
	if qualified && name != cfg.VaultName {
		if len(v.titles[key]) > 0 {
			return "", "ambiguous vault qualifier"
		}
		var loaded bool
		if v, loaded = r.remote[name]; !loaded {
			remote, err := config.LoadAt(cfg.Vaults[name])
			if err == nil {
				v, _, _ = readLinkVault(remote, nil)
			}
			r.remote[name] = v
		}
		if v == nil {
			return "", "vault unavailable"
		}
		prefix = name + ":"
	}
	ids := v.titles[title]
	switch len(ids) {
	case 0:
		return "", "unresolved title"
	case 1:
		id := link.IDKey(ids[0])
		if v != r.local {
			// A title-mode vault can also have a literal id:N title. The
			// namespace check reads every sidecar, so reuse it across references.
			if _, checked := v.checked[id]; !checked {
				v.checked[id] = v.cfg.ValidateExplicitTarget(id, link.IDFormat)
			}
			if v.checked[id] != nil {
				return "", "conflicting or unverified ID"
			}
		}
		return prefix + id, ""
	default:
		return "", "ambiguous title"
	}
}

// Keep the original anchor and explicit label byte for byte. An unlabelled
// link displayed its full target, including any qualifier and heading.
func replacement(inner string, ref link.Ref, target string) (string, string) {
	i := strings.Index(inner, ref.Text)
	updated := inner[:i] + target + inner[i+len(ref.Text):]
	if _, label, explicit := strings.Cut(inner, "|"); explicit {
		if strings.TrimSpace(label) == "" {
			return "", "empty label"
		}
	} else {
		if strings.ContainsAny(ref.Display, "[]|\r\n") {
			return "", "unsafe display label"
		}
		updated += "|" + ref.Display
	}
	return updated, ""
}

// The wiki scanner handles fences and same-line code. Only rewrite candidates
// in Markdown prose so that multiline code spans, indented code, ordinary
// links, images and their destinations survive even if they contain [[...]].
func proseOffsets(body string) []bool {
	source := []byte(body)
	prose := make([]bool, len(source))
	tree := goldmark.DefaultParser().Parse(text.NewReader(source))
	_ = ast.Walk(tree, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := node.(type) {
			case *ast.Link, *ast.Image, *ast.CodeSpan:
				return ast.WalkSkipChildren, nil
			case *ast.Text:
				for i := n.Segment.Start; i < n.Segment.Stop; i++ {
					prose[i] = true
				}
			}
		}
		return ast.WalkContinue, nil
	})
	return prose
}

func (r *linkResolver) rewrite(report *LinkReport, path, body string) string {
	refs := link.Refs(body)
	if len(refs) == 0 {
		return body
	}
	prose := proseOffsets(body)
	lines := strings.Split(body, "\n")
	offset := 0
	for line, source := range lines {
		var dst strings.Builder
		start := 0
		for len(refs) > 0 && refs[0].Line == line {
			ref := refs[0]
			refs = refs[1:]
			if !prose[offset+ref.OpenByte] {
				continue
			}
			target, reason := r.resolve(ref.Text)
			if target != "" {
				var updated string
				updated, reason = replacement(source[ref.StartByte:ref.EndByte], ref, target)
				if reason == "" {
					dst.WriteString(source[start:ref.StartByte])
					dst.WriteString(updated)
					start = ref.EndByte
					report.Rewritten++
				}
			}
			if reason != "" {
				report.Skipped = append(report.Skipped, SkippedLink{path, line + 1, ref.Text, reason})
			}
		}
		if start > 0 {
			dst.WriteString(source[start:])
			lines[line] = dst.String()
			report.Diff = append(report.Diff, LineChange{path, line + 1, source, lines[line]})
		}
		offset += len(source) + 1
	}
	return strings.Join(lines, "\n")
}

// Links previews by default. Apply reconstructs the plan from disk and accepts
// only a token covering the same vault, destinations, diff and whole source files.
func Links(cfg *config.Config, token string) (LinkReport, error) {
	report := LinkReport{Vault: cfg.VaultDir, Diff: []LineChange{}, Skipped: []SkippedLink{}}
	if cfg.LinkFormat != link.IDFormat {
		return report, fmt.Errorf("migrate-links requires link_format: id-v1 in the source vault")
	}
	var s *store.Store
	var err error
	if token != "" {
		s, err = store.Open(cfg.DBPath)
		if err != nil {
			return report, err
		}
		defer s.Close()
	}
	local, notes, err := readLinkVault(cfg, s)
	if err != nil {
		return report, err
	}
	resolver := linkResolver{local: local, remote: map[string]*linkVault{}}
	var edits []linkEdit
	digest := sha256.New()
	enc := json.NewEncoder(digest)
	if err := enc.Encode(cfg.Vaults); err != nil {
		return report, err
	}
	for _, n := range notes {
		path, err := filepath.Rel(cfg.VaultDir, n.Path)
		if err != nil {
			return report, err
		}
		updated := resolver.rewrite(&report, path, n.Body)
		if updated == n.Body {
			continue
		}
		raw, err := vaultfile.Read(n.Path)
		if err != nil {
			return report, err
		}
		// The parsed body excludes trailing newlines and any legacy metadata.
		// Preserve the complete suffix, including the exact line endings.
		if body, _, _ := notedata.SplitLegacyFootmatter(string(raw)); body != n.Body {
			return report, fmt.Errorf("%s changed during preview", path)
		}
		after := append([]byte(updated), raw[len(n.Body):]...)
		if len(after) > vaultfile.MaxReadBytes {
			return report, fmt.Errorf("converted file exceeds the read limit: %s", path)
		}
		edits = append(edits, linkEdit{path, raw, after})
		if err := enc.Encode(sha256.Sum256(raw)); err != nil {
			return report, err
		}
	}
	if err := enc.Encode(report); err != nil {
		return report, err
	}
	if len(edits) > 0 {
		report.Token = fmt.Sprintf("%x", digest.Sum(nil))
	}
	if token == "" {
		return report, nil
	}
	if token != report.Token {
		return report, fmt.Errorf("link migration preview does not match the current vault; run track migrate-links again")
	}
	for _, v := range resolver.remote {
		if v != nil {
			if err := v.verify(); err != nil {
				return report, err
			}
		}
	}
	if err := local.verify(); err != nil {
		return report, err
	}
	report.Backup, err = applyLinks(cfg, edits)
	if err != nil {
		return report, err
	}
	report.Applied = true
	if _, err = index.New(cfg, s).FullStrict(); err != nil {
		return report, fmt.Errorf("links updated but reindex failed: %w; originals at %s", err, report.Backup)
	}
	return report, nil
}
