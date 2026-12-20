package export

import (
	"strings"

	"github.com/ttak0422/track/internal/track/note"
	"gopkg.in/yaml.v3"
)

// markdownRenderer flattens Track links and optionally emits YAML frontmatter.
type markdownRenderer struct{}

// NewMarkdownRenderer returns the Markdown renderer.
func NewMarkdownRenderer() Renderer { return markdownRenderer{} }

func (markdownRenderer) WikiLink(inner string) string { return flattenWiki(inner) }

func (markdownRenderer) ActionLink(label string) string { return strings.TrimSpace(label) }

func (markdownRenderer) Frontmatter(meta note.Metadata) string {
	fm := frontmatter{
		Title:       meta.Title,
		Created:     meta.Created,
		Tags:        meta.Tags,
		Description: meta.Description,
		Image:       meta.Image,
	}
	if fm.Title == "" && fm.Created == "" && len(fm.Tags) == 0 && fm.Description == "" && fm.Image == "" {
		return ""
	}
	out, err := yaml.Marshal(fm)
	if err != nil {
		return ""
	}
	return "---\n" + string(out) + "---\n\n"
}

// frontmatter is the subset of note metadata exported as a YAML header. A dedicated struct keeps
// internal fields out of the output and lets yaml.Marshal handle escaping.
type frontmatter struct {
	Title       string   `yaml:"title,omitempty"`
	Created     string   `yaml:"created,omitempty"`
	Tags        []string `yaml:"tags,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Image       string   `yaml:"image,omitempty"`
}

// flattenWiki turns a [[...]] inner string into plain text: the display text after "|" wins, otherwise
// the note key with any heading anchor dropped. A trailing "#" with no heading text (e.g. "C#") stays.
func flattenWiki(inner string) string {
	if i := strings.IndexByte(inner, '|'); i >= 0 {
		if disp := strings.TrimSpace(inner[i+1:]); disp != "" {
			return disp
		}
		inner = inner[:i]
	}
	target := strings.TrimSpace(inner)
	if j := strings.IndexByte(target, '#'); j >= 0 {
		rest := target[j:]
		k := 0
		for k < len(rest) && rest[k] == '#' {
			k++
		}
		if strings.TrimSpace(rest[k:]) != "" {
			return strings.TrimSpace(target[:j])
		}
	}
	return target
}
