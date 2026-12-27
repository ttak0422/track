package viewspec

import (
	"fmt"
	"slices"
	"strings"
)

// EmphasisTarget identifies a whole displayed series or one category in it.
// X is always the category label, including the vertical labels on a bar chart.
type EmphasisTarget struct {
	Series string  `json:"series"`
	X      *string `json:"x,omitempty"`
}

type SeriesFocus struct {
	Whole  bool
	Points map[int]bool
}

func (s Spec) validateEmphasis(chart ChartType) error {
	if len(s.Emphasis) == 0 {
		return nil
	}
	switch chart {
	case ChartBar, ChartHBar, ChartLine, ChartArea, ChartScatter:
	default:
		return fmt.Errorf("view spec: emphasis requires a category-axis line, area, bar or scatter chart")
	}
	for i, target := range s.Emphasis {
		if strings.TrimSpace(target.Series) == "" {
			return fmt.Errorf("view spec: emphasis[%d].series must be a display name", i)
		}
		if target.X != nil && strings.TrimSpace(*target.X) == "" {
			return fmt.Errorf("view spec: emphasis[%d].x must be a category label", i)
		}
	}
	return nil
}

// WithEmphasis resolves selectors after filtering, splitting, sorting and top-N.
// Copy only the series headers. The same resolved data may feed several outputs.
func (r Resolved) WithEmphasis() (Resolved, error) {
	if len(r.Spec.Emphasis) == 0 {
		return r, nil
	}
	if err := r.Spec.validateEmphasis(r.Chart); err != nil {
		return Resolved{}, err
	}
	r.Series = slices.Clone(r.Series)
	for i := range r.Series {
		r.Series[i].Focus = &SeriesFocus{}
	}
	for i, t := range r.Spec.Emphasis {
		if t.X == nil {
			si, err := r.SeriesIndex(t.Series)
			if err != nil {
				return Resolved{}, fmt.Errorf("emphasis[%d]: %w", i, err)
			}
			r.Series[si].Focus.Whole = true
			continue
		}
		si, xi, err := r.SeriesPoint(t.Series, *t.X)
		if err != nil {
			return Resolved{}, fmt.Errorf("emphasis[%d]: %w", i, err)
		}
		f := r.Series[si].Focus
		if f.Points == nil {
			f.Points = make(map[int]bool)
		}
		f.Points[xi] = true
	}
	return r, nil
}
