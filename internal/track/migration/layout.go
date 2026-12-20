package migration

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ttak0422/track/internal/track/link"
	"github.com/ttak0422/track/internal/track/note"
)

// Only live documents participate in the conversion. Copy private archives,
// including old snapshots and request histories, byte for byte.
func inspectLayout(base string, report *Report, changes map[string][]byte) error {
	entries, err := os.ReadDir(filepath.Join(base, "note"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, entry := range entries {
		old := path.Join("note", entry.Name())
		next := report.Moves[old]
		if entry.IsDir() || next == "" {
			return fmt.Errorf("unexpected file in legacy layout: %s", old)
		}
		if _, err := os.Lstat(filepath.Join(base, next)); !os.IsNotExist(err) {
			return fmt.Errorf("migration collision at %s", next)
		}
	}
	for file := range report.SHA256 {
		if !strings.HasSuffix(file, ".md") {
			continue
		}
		folder := path.Dir(file)
		switch folder {
		case "note":
			folder = path.Dir(report.Moves[file])
		case "page", "record", "journal", "template":
		default:
			continue
		}
		data, err := os.ReadFile(filepath.Join(base, file))
		if err != nil {
			return err
		}
		body, count := rewrite(string(data), folder, report.Moves)
		report.RewrittenLinks += count
		if count > 0 && changes != nil {
			changes[file] = []byte(body)
		}
	}
	return nil
}

func convert(stage string, report *Report, expected map[string]string) error {
	changes := map[string][]byte{}
	if err := inspectLayout(stage, report, changes); err != nil {
		return err
	}
	for file, body := range changes {
		if err := os.WriteFile(filepath.Join(stage, file), body, 0600); err != nil {
			return err
		}
		expected[file] = fmt.Sprintf("%x", sha256.Sum256(body))
	}
	for _, kind := range []string{"page", "record"} {
		if err := os.MkdirAll(filepath.Join(stage, kind), 0755); err != nil {
			return err
		}
	}
	for old, next := range report.Moves {
		if err := os.Rename(filepath.Join(stage, old), filepath.Join(stage, next)); err != nil {
			return err
		}
		expected[next] = expected[old]
		delete(expected, old)
	}
	if err := os.Remove(filepath.Join(stage, "note")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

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
