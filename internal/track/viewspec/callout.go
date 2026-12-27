package viewspec

import (
	"fmt"
	"math"
)

// Bind after filtering, windows, sorting and limiting. A series reference must
// identify a real reading. Free coordinates retain their independent meaning.
func (r *Resolved) addCallout(index int, o Overlay) {
	c := Callout{X: o.X, Label: o.Label, Series: o.Series, Href: o.Href}
	if o.Series != "" {
		si, xi, err := r.SeriesPoint(o.Series, o.X)
		if err == nil && r.Chart == ChartCandlestick && si < len(CandleSeries) {
			// The renderers omit an entire candle if any of its OHLC values is absent.
			for _, s := range r.Series[:len(CandleSeries)] {
				if xi >= len(s.Values) || math.IsNaN(s.Values[xi]) || math.IsInf(s.Values[xi], 0) {
					err = fmt.Errorf("incomplete candle at %q", o.X)
					break
				}
			}
		}
		if err != nil {
			if r.calloutErr == nil {
				r.calloutErr = fmt.Errorf("view spec: overlays[%d]: %w", index, err)
			}
			return
		}
		s := r.Series[si]
		c.Y, c.SeriesIndex, c.CategoryIndex = s.Values[xi], si, xi
		if c.Href == "" && xi < len(s.Extras) && validSourceURL(s.Extras[xi].Href) {
			c.Href = s.Extras[xi].Href
		}
	} else if o.Y != nil {
		c.Y = *o.Y
	}
	r.Callouts = append(r.Callouts, c)
}

// ValidateCallouts reports data-dependent selector failures on every render
// path. Also check sources on hand-built Resolved values before emitting links.
func (r Resolved) ValidateCallouts() error {
	if r.calloutErr != nil {
		return r.calloutErr
	}
	for _, c := range r.Callouts {
		if c.Series != "" && (c.SeriesIndex < 0 || c.SeriesIndex >= len(r.Series) ||
			c.CategoryIndex < 0 || c.CategoryIndex >= len(r.Labels) ||
			r.Series[c.SeriesIndex].Label != c.Series || r.Labels[c.CategoryIndex] != c.X) {
			return fmt.Errorf("view spec: callout does not match series %q at %q", c.Series, c.X)
		}
		if c.Href != "" && !validSourceURL(c.Href) {
			return fmt.Errorf("view spec: callout href must be an HTTP(S) URL without credentials")
		}
	}
	return nil
}
