package migration

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

// Walk the original paths before moving files. A preview has no writer, so it
// counts the exact same changes without creating directories or touching notes.
func inspectLayout(base string, report *Report, apply func(root string, moves map[string]string, changes map[string][]byte) error) error {
	roots := []string{"."}
	gens, err := os.ReadDir(filepath.Join(base, ".track", "gen"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, g := range gens {
		if g.IsDir() && numeric.MatchString(g.Name()) {
			roots = append(roots, path.Join(".track/gen", g.Name()))
		}
	}
	for _, root := range roots {
		dir := filepath.Join(base, root)
		moves := maps.Clone(report.Moves)
		entries, err := os.ReadDir(filepath.Join(dir, "note"))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		local := map[string]string{}
		for _, entry := range entries {
			name := entry.Name()
			old := path.Join("note", name)
			if entry.IsDir() || !document.MatchString(name) {
				return fmt.Errorf("unexpected file in legacy layout: %s", path.Join(root, old))
			}
			if moves[old] == "" {
				moves[old] = path.Join("page", name)
			}
			if _, err := os.Lstat(filepath.Join(dir, moves[old])); !os.IsNotExist(err) {
				return fmt.Errorf("migration collision at %s", moves[old])
			}
			local[old] = moves[old]
		}
		changes := map[string][]byte{}
		for file := range report.SHA256 {
			if !strings.HasSuffix(file, ".md") || path.Dir(path.Dir(file)) != root {
				continue
			}
			folder := path.Base(path.Dir(file))
			switch folder {
			case "note":
				folder = path.Dir(local[path.Join(folder, path.Base(file))])
			case "page", "record", "journal", "template":
			default:
				continue
			}
			data, err := os.ReadFile(filepath.Join(base, file))
			if err != nil {
				return err
			}
			body, count := rewrite(string(data), folder, moves)
			report.RewrittenLinks += count
			if count > 0 && apply != nil {
				changes[file] = []byte(body)
			}
		}
		if apply != nil {
			if err := apply(root, local, changes); err != nil {
				return err
			}
		}
	}
	return nil
}

// Transform only the staged tree, including generation snapshots.
func convert(stage string, report *Report, expected map[string]string) error {
	return inspectLayout(stage, report, func(root string, moves map[string]string, changes map[string][]byte) error {
		for file, body := range changes {
			if err := os.WriteFile(filepath.Join(stage, file), body, 0600); err != nil {
				return err
			}
			expected[file] = fmt.Sprintf("%x", sha256.Sum256(body))
		}
		dir := filepath.Join(stage, root)
		for _, kind := range []string{"page", "record"} {
			if err := os.MkdirAll(filepath.Join(dir, kind), 0755); err != nil {
				return err
			}
		}
		for old, next := range moves {
			if err := os.Rename(filepath.Join(dir, old), filepath.Join(dir, next)); err != nil {
				return err
			}
			expected[path.Join(root, next)] = expected[path.Join(root, old)]
			delete(expected, path.Join(root, old))
		}
		if err := os.Remove(filepath.Join(dir, "note")); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
}

var numeric = regexp.MustCompile(`^[0-9]+$`)
var document = regexp.MustCompile(`^[0-9]+\.md$`)

// Only Markdown destinations are paths. A wiki key that looks like a
// filename can itself be a title. Keep labels, titles, suffixes and code intact.
var destination = regexp.MustCompile(`(?:\]\([ \t]*|^[ \t]{0,3}\[[^\]]+\]:[ \t]*)<?((?:\.\./note/|/note/|note/|\./)?[0-9]+\.md)(?:[?#> \t)\r]|$)`)

// Replace just the legacy prefix so the destination, title and suffix stay intact.
var attachment = regexp.MustCompile(`(?:\]\([ \t]*|^[ \t]{0,3}\[[^\]]+\]:[ \t]*)<?((?:\./)?assets/)[^/\s)>?#]`)

func rewrite(body, folder string, moves map[string]string) (string, int) {
	lines := strings.Split(body, "\n")
	count := 0
	note.ScanProse(body, func(line string, num int) {
		matches := destination.FindAllStringSubmatchIndex(line, -1)
		for i := len(matches) - 1; i >= 0; i-- {
			m := matches[i]
			a, b := m[2], m[3]
			if link.InlineCodeSpanAt(line, a) {
				continue
			}
			raw := line[a:b]
			if !strings.Contains(raw, "note/") && folder != "page" && folder != "record" {
				continue
			}
			next, ok := moves["note/"+path.Base(raw)]
			if !ok {
				continue
			}
			switch {
			case strings.HasPrefix(raw, "/"):
				next = "/" + next
			case path.Dir(next) == folder:
				next = path.Base(next)
			default:
				next = "../" + next
			}
			if next != raw {
				line = line[:a] + next + line[b:]
				count++
			}
		}
		refs := attachment.FindAllStringSubmatchIndex(line, -1)
		for i := len(refs) - 1; i >= 0; i-- {
			a, b := refs[i][2], refs[i][3]
			if link.InlineCodeSpanAt(line, a) {
				continue
			}
			line = line[:a] + "../assets/" + line[b:]
			count++
		}
		lines[num-1] = line
	})
	return strings.Join(lines, "\n"), count
}
