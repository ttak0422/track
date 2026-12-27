package viewspec

import (
	"fmt"
	"math"
	"strings"
)

// SeriesIndex matches the displayed label after category splitting and channel
// titles have been applied. Never guess between two equally named series.
func (r Resolved) SeriesIndex(series string) (int, error) {
	if strings.TrimSpace(series) == "" {
		return -1, fmt.Errorf("series needs a non-empty display name")
	}
	si := -1
	for i := range r.Series {
		if r.Series[i].Label != series {
			continue
		}
		if si >= 0 {
			return -1, fmt.Errorf("series %q is ambiguous", series)
		}
		si = i
	}
	if si < 0 {
		return -1, fmt.Errorf("unknown series %q", series)
	}
	return si, nil
}

// SeriesPoint addresses a plotted datum in the final category order. A hole
// in a sparse series or a window with no reading is not an observed zero.
func (r Resolved) SeriesPoint(series, x string) (si, xi int, err error) {
	si, err = r.SeriesIndex(series)
	if err != nil {
		return -1, -1, err
	}
	xi = -1
	for i, label := range r.Labels {
		if label != x {
			continue
		}
		if xi >= 0 {
			return -1, -1, fmt.Errorf("category %q is ambiguous", x)
		}
		xi = i
	}
	if xi < 0 {
		return -1, -1, fmt.Errorf("unknown category %q in series %q", x, series)
	}
	values := r.Series[si].Values
	if xi >= len(values) || math.IsNaN(values[xi]) || math.IsInf(values[xi], 0) {
		return -1, -1, fmt.Errorf("series %q has no finite value at %q", series, x)
	}
	return si, xi, nil
}
