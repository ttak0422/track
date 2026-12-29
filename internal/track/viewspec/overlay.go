package viewspec

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ttak0422/track/internal/track/dataset"
)

// Overlay draws reference geometry on top of the chart. It is a flat union of five shapes,
// discriminated by which fields are set (exactly one per overlay, enforced by Validate):
//
//   - markers: {source|records, kind, at?, label?} — vertical lines read from a second JSONL source
//     or carried inline as records (exactly one of the two; inline keeps an annotated chart
//     self-contained, which a note-embedded spec needs), typically kind event or annotation, e.g.
//     news events along a metric time series. At names the field holding the x position (a value
//     that should match an x-axis label), and Label names the field holding the marker text.
//   - line: {y, axis?, label?} — a horizontal reference line at the literal value Y (a threshold),
//     on the primary ("y", default) or secondary ("y2") axis. Label is the literal line text.
//   - band: {from, to, label?} — a shaded x-range highlighting the period between the From and To
//     category labels (inclusive). Label is the literal band text.
//   - vband: {yfrom, yto, axis?, label?} — a shaded y-range highlighting a value span between YFrom
//     and YTo on a value axis (e.g. a target range: values 10..18 read "high"). Label is the
//     literal band text.
//   - callout: {x, series, label} follows a plotted reading. {x, y, label} names
//     a fixed coordinate. Either can carry its own optional source URL (href).
type Overlay struct {
	Source  string           `json:"source,omitempty"`
	Records []dataset.Record `json:"records,omitempty"` // marker records carried inline (XOR Source)
	Kind    dataset.Kind     `json:"kind,omitempty"`
	At      string           `json:"at,omitempty"` // x-position field; defaults to "time"

	Y    *float64 `json:"y,omitempty"`    // line: the y value to draw at; callout: the point's value
	Axis string   `json:"axis,omitempty"` // line/vband: "y" (default) or "y2"

	From string `json:"from,omitempty"` // band: first x category (inclusive)
	To   string `json:"to,omitempty"`   // band: last x category (inclusive)

	YFrom *float64 `json:"yfrom,omitempty"` // vband: lower value of the shaded span
	YTo   *float64 `json:"yto,omitempty"`   // vband: upper value of the shaded span

	X      string `json:"x,omitempty"`      // callout: the point's x category
	Series string `json:"series,omitempty"` // callout: derive y from this displayed series
	Href   string `json:"href,omitempty"`   // callout: optional source URL

	// Label is the marker-text field for a source overlay (defaults to "text"), or the literal
	// label text for a line/band/callout overlay.
	Label string `json:"label,omitempty"`

	// Display selects how a marker overlay is presented (markers only): "" keeps the vertical
	// line + in-plot label, "box" asks interactive renderers for an always-visible annotation box
	// per marker — date, text, and source link along the axis (ADR 0028). Renderers without a box
	// surface keep the classic marker look.
	Display string `json:"display,omitempty"`
}

// atField returns the configured x-position field, defaulting to "time".
func (o Overlay) atField() string {
	if o.At != "" {
		return o.At
	}
	return "time"
}

// labelField returns the configured marker-text field, defaulting to "text".
func (o Overlay) labelField() string {
	if o.Label != "" {
		return o.Label
	}
	return "text"
}

// Markers extracts vertical markers from an overlay's records: one per record that has an x position.
// The text is best-effort (empty when the label field is absent), so an event without a title still
// draws its line. The event kind's provenance fields (url, note — see dataset.Event) are adopted
// automatically, so linking a marker to its source needs no extra vocabulary.
func (o Overlay) Markers(records []dataset.Record) []Marker {
	var ms []Marker
	for _, rec := range records {
		at, ok := rec.String(o.atField())
		if !ok || at == "" {
			continue
		}
		label, _ := rec.String(o.labelField())
		href, _ := rec.String("url")
		noteRef, _ := rec.String("note")
		ms = append(ms, Marker{At: at, Label: label, Href: href, Note: noteRef, Box: o.Display == "box"})
	}
	return ms
}

// Marker is a resolved vertical overlay: a label drawn at x position At. Href carries the source
// record's url and Note its vault note id, so an interactive renderer can make the marker clickable;
// both are empty when the record carries no provenance. Box asks for an always-visible annotation
// box (display: "box", ADR 0028) on renderers that have such a surface.
type Marker struct {
	At    string
	Label string
	Href  string
	Note  string
	Box   bool
}

// RefLine is a resolved horizontal reference line (a threshold): a value on axis "y", "y2", or "y3" plus an
// optional label.
type RefLine struct {
	Y     float64
	Axis  string // "y" (primary) or "y2" (secondary)
	Label string
}

// Band is a resolved x-range highlight: a shaded region spanning the From..To categories (inclusive)
// plus an optional label.
type Band struct {
	From, To string
	Label    string
}

// Callout is a resolved text bubble pointing at one data point: the Label drawn in a box near
// (X category, Y value), connected by a leader.
type Callout struct {
	X             string
	Y             float64
	Label         string
	Series        string
	Href          string
	SeriesIndex   int // index in Resolved.Series when Series is set
	CategoryIndex int
}

// validate checks an overlay is exactly one of its five shapes (markers / line / band / vband /
// callout) and that the chosen shape is complete: a marker overlay needs a canonical kind and exactly
// one of source or records, a line's axis must be y or y2, a band needs both ends, and a callout
// needs its point (x, y) and text. Fields of another shape are rejected rather than ignored, so a
// mixed overlay surfaces as an error.
func (o Overlay) validate(i int) error {
	hasSource := strings.TrimSpace(o.Source) != ""
	hasRecords := len(o.Records) > 0
	hasCallout := o.X != ""
	if !hasCallout && (o.Series != "" || o.Href != "") {
		return fmt.Errorf("view spec: overlays[%d] series and href require a callout with x", i)
	}
	hasLine := o.Y != nil && !hasCallout
	hasBand := o.From != "" || o.To != ""
	hasVBand := o.YFrom != nil || o.YTo != nil
	shapes := 0
	for _, set := range []bool{hasSource || hasRecords, hasLine, hasBand, hasVBand, hasCallout} {
		if set {
			shapes++
		}
	}
	if shapes != 1 {
		return fmt.Errorf("view spec: overlays[%d] must be exactly one of markers {source|records, kind}, line {y}, band {from, to}, vband {yfrom, yto}, or callout {x, y|series, label}", i)
	}
	switch {
	case hasSource || hasRecords:
		if hasSource && hasRecords {
			return fmt.Errorf("view spec: overlays[%d] takes exactly one of source or records", i)
		}
		if !o.Kind.Valid() {
			return fmt.Errorf("view spec: overlays[%d].kind %q is not a canonical kind", i, o.Kind)
		}
		if o.Axis != "" {
			return fmt.Errorf("view spec: overlays[%d].axis applies only to a line or vband overlay", i)
		}
		if o.Display != "" && o.Display != "box" {
			return fmt.Errorf("view spec: overlays[%d].display %q is not %q", i, o.Display, "box")
		}
		if err := dataset.ValidateRecords(o.Kind, o.Records); err != nil {
			return fmt.Errorf("view spec: overlays[%d] records: %w", i, err)
		}
	case hasLine:
		if o.Kind != "" || o.At != "" {
			return fmt.Errorf("view spec: overlays[%d] line overlay does not take kind/at", i)
		}
		if o.Display != "" {
			return fmt.Errorf("view spec: overlays[%d].display applies only to a marker overlay", i)
		}
		if o.Axis != "" && !slices.Contains(AxisOptions, o.Axis) {
			return fmt.Errorf("view spec: overlays[%d].axis %q is not y, y2, or y3", i, o.Axis)
		}
	case hasVBand:
		if o.YFrom == nil || o.YTo == nil {
			return fmt.Errorf("view spec: overlays[%d] vband needs both yfrom and yto", i)
		}
		if *o.YFrom >= *o.YTo {
			return fmt.Errorf("view spec: overlays[%d] vband needs yfrom < yto (the shaded span)", i)
		}
		if o.Kind != "" || o.At != "" {
			return fmt.Errorf("view spec: overlays[%d] vband overlay does not take kind/at", i)
		}
		if o.Axis != "" && !slices.Contains(AxisOptions, o.Axis) {
			return fmt.Errorf("view spec: overlays[%d].axis %q is not y, y2, or y3", i, o.Axis)
		}
		if o.Display != "" {
			return fmt.Errorf("view spec: overlays[%d].display applies only to a marker overlay", i)
		}
	case hasCallout:
		if (o.Y != nil) == (o.Series != "") || (o.Series != "" && strings.TrimSpace(o.Series) == "") {
			return fmt.Errorf("view spec: overlays[%d] callout needs exactly one of y or series", i)
		}
		if o.Href != "" && !validSourceURL(o.Href) {
			return fmt.Errorf("view spec: overlays[%d].href must be an HTTP(S) URL without credentials", i)
		}
		if strings.TrimSpace(o.Label) == "" {
			return fmt.Errorf("view spec: overlays[%d] callout needs a label (the bubble text)", i)
		}
		if o.Kind != "" || o.At != "" || o.Axis != "" {
			return fmt.Errorf("view spec: overlays[%d] callout overlay does not take kind/at/axis", i)
		}
		if o.Display != "" {
			return fmt.Errorf("view spec: overlays[%d].display applies only to a marker overlay", i)
		}
	default: // band
		if o.From == "" || o.To == "" {
			return fmt.Errorf("view spec: overlays[%d] band needs both from and to", i)
		}
		if o.Kind != "" || o.At != "" || o.Axis != "" {
			return fmt.Errorf("view spec: overlays[%d] band overlay does not take kind/at/axis", i)
		}
		if o.Display != "" {
			return fmt.Errorf("view spec: overlays[%d].display applies only to a marker overlay", i)
		}
	}
	return nil
}

// axisID normalizes a line overlay's target axis, defaulting an empty value to the primary "y".
func (o Overlay) axisID() string {
	if o.Axis == "" {
		return "y"
	}
	return o.Axis
}

// ResolveWithOverlays validates the chart data, resolves inline overlays, then
// appends source markers in declaration order. The caller owns path resolution.
// A nil reader keeps isolated assets independent of the filesystem.
func (s Spec) ResolveWithOverlays(records []dataset.Record, read func(string) ([]dataset.Record, error)) (Resolved, error) {
	if err := dataset.ValidateRecords(s.Data.Kind, records); err != nil {
		return Resolved{}, fmt.Errorf("data: %w", err)
	}
	res := s.Resolve(records)
	if read == nil {
		return res, nil
	}
	for i, ov := range s.Overlays {
		if ov.Source == "" {
			continue
		}
		rows, err := read(ov.Source)
		if err != nil {
			return Resolved{}, fmt.Errorf("overlay[%d]: %w", i, err)
		}
		if err := dataset.ValidateRecords(ov.Kind, rows); err != nil {
			return Resolved{}, fmt.Errorf("overlay[%d]: %w", i, err)
		}
		res.Markers = append(res.Markers, ov.Markers(rows)...)
	}
	return res, nil
}
