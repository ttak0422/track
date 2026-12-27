package viewspec

import (
	"strings"
	"testing"
)

func TestCrossFilterValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Spec)
		want string
	}{
		{"default explore", func(s *Spec) {}, ""},
		{"area", func(s *Spec) { s.Mark = MarkArea }, ""},
		{"category point", func(s *Spec) { s.Mark, s.Encoding.X.Type = MarkPoint, Nominal }, ""},
		{"target with evidence", func(s *Spec) {
			s.Figure.Interaction = "explore"
			s.Figure.CrossFilter.Role = "target"
			s.Encoding.Note = &Channel{Field: "note"}
			s.Encoding.Href = &Channel{Field: "url"}
		}, ""},
		{"no group", func(s *Spec) { s.Figure.CrossFilter.Group = "" }, ".group"},
		{"trailing space", func(s *Spec) { s.Figure.CrossFilter.Group = "week " }, ".group"},
		{"multiline", func(s *Spec) { s.Figure.CrossFilter.Group = "a\nb" }, ".group"},
		{"unknown role", func(s *Spec) { s.Figure.CrossFilter.Role = "both" }, ".role"},
		{"inspect", func(s *Spec) { s.Figure.Interaction = "inspect" }, "explore"},
		{"static", func(s *Spec) { s.Figure.Interaction = "static" }, "explore"},
		{"bubble", func(s *Spec) { s.Mark = MarkPoint }, "category-axis"},
		{"timeline", func(s *Spec) { s.Mark, s.Encoding.Y[0].Type = MarkPoint, Nominal }, "category-axis"},
		{"heatmap", func(s *Spec) { s.Mark = MarkRect }, "category-axis"},
		{"price candles", func(s *Spec) { s.Mark = MarkCandlestick }, "category-axis"},
		{"rolling mean", func(s *Spec) { s.Encoding.Y = append(s.Encoding.Y, Channel{Field: "o", Window: 3}) }, "rolling window"},
		{"note click", func(s *Spec) { s.Encoding.Note = &Channel{Field: "note"} }, "source clicks"},
		{"external click", func(s *Spec) { s.Encoding.Href = &Channel{Field: "url"} }, "source clicks"},
		{"overlay on target", func(s *Spec) {
			s.Figure.CrossFilter.Role = "target"
			s.Overlays = []Overlay{{}}
		}, "overlays"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := lineSpec()
			s.Title = "Requests"
			s.Figure = &Figure{CrossFilter: &CrossFilter{Group: "week", Role: "source"}}
			tc.edit(&s)
			err := s.Validate()
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestLoadRejectsUnknownCrossFilterKeys(t *testing.T) {
	_, err := Load(strings.NewReader(`{"figure":{"crossFilter":{"group":"week","role":"source","matchByIndex":true}}}`))
	if err == nil || !strings.Contains(err.Error(), "matchByIndex") {
		t.Fatalf("want unknown-field error, got %v", err)
	}
}
