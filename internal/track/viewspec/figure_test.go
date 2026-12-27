package viewspec

import (
	"strings"
	"testing"
)

func TestFigureMetadata(t *testing.T) {
	s := lineSpec()
	s.Figure = &Figure{}
	if err := s.Validate(); err == nil {
		t.Fatal("a figure needs its existing top-level title")
	}
	s.Title = "Activity"
	for _, f := range []Figure{
		{}, {Width: 320, Height: 300, Interaction: "inspect"},
		{Width: 2400, Height: 1600, Interaction: "static"},
		{Interaction: "explore", Hint: "Drag", Sources: []FigureSource{{Label: "Report", Href: "https://example.org/a?b=1&c=2"}, {Label: "Notebook"}}},
	} {
		s.Figure = &f
		if err := s.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []Figure{
		{Width: 319}, {Width: 2401}, {Height: -1}, {Height: 1601}, {Interaction: "drag"},
		{Interaction: "static", Hint: "Hover"}, {Sources: []FigureSource{{Label: " "}}},
	} {
		s.Figure = &f
		if err := s.Validate(); err == nil {
			t.Errorf("accepted %+v", f)
		}
	}
	for _, href := range []string{"data:text/html,xx", "//example.org", "javascript:alert(1)", "https://me@example.org/", "https:///no-host", "file:///foo"} {
		s.Figure = &Figure{Sources: []FigureSource{{Label: "Report", Href: href}}}
		if err := s.Validate(); err == nil {
			t.Errorf("accepted %q", href)
		}
	}
	if _, err := Load(strings.NewReader(strings.Replace(goodSpec, `"mark":`, `"figure":{"title":"duplicate"},"mark":`, 1))); err == nil {
		t.Fatal("accepted a second title")
	}
}
