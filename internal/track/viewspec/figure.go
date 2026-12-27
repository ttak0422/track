package viewspec

import (
	"fmt"
	"net/url"
	"strings"
)

// Figure describes the material that belongs with one plot. The heading stays
// in Spec.Title, so changing output formats never requires a second title.
type Figure struct {
	Subtitle    string         `json:"subtitle,omitempty"`
	Guide       string         `json:"guide,omitempty"`
	Caption     string         `json:"caption,omitempty"`
	Author      string         `json:"author,omitempty"`
	Sources     []FigureSource `json:"sources,omitempty"`
	Hint        string         `json:"hint,omitempty"`
	Width       int            `json:"width,omitempty"`
	Height      int            `json:"height,omitempty"`
	Interaction string         `json:"interaction,omitempty"`
}

type FigureSource struct {
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
}

// Validate checks figure metadata, including source links rendered as HTML or SVG.
func (f Figure) Validate(title string) error {
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("view spec: a figure requires a title")
	}
	if f.Width != 0 && (f.Width < 320 || f.Width > 2400) {
		return fmt.Errorf("view spec: figure.width must be 320–2400 pixels")
	}
	if f.Height != 0 && (f.Height < 300 || f.Height > 1600) {
		return fmt.Errorf("view spec: figure.height must be 300–1600 pixels")
	}
	switch f.Interaction {
	case "", "explore", "inspect", "static":
	default:
		return fmt.Errorf("view spec: figure.interaction must be explore, inspect or static")
	}
	if f.Interaction == "static" && f.Hint != "" {
		return fmt.Errorf("view spec: a static figure cannot have an interaction hint")
	}
	for i, src := range f.Sources {
		if strings.TrimSpace(src.Label) == "" {
			return fmt.Errorf("view spec: figure.sources[%d] requires a label", i)
		}
		if src.Href != "" && !validSourceURL(src.Href) {
			return fmt.Errorf("view spec: figure.sources[%d].href must be an HTTP(S) URL without credentials", i)
		}
	}
	return nil
}

func validSourceURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http")
}
