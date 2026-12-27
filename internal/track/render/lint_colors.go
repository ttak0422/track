package render

import (
	"encoding/hex"
	"fmt"
	"math"
	"strings"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// Check the ink carrying the measure (the outline for areas and bubbles).
// A translucent area fill is deliberately lighter than the stroke.
func (r *ReadabilityReport) seriesColors(res viewspec.Resolved) {
	seen := make(map[[3]byte]int)
	for i, series := range res.Series {
		location := fmt.Sprintf("series[%d]", i)
		ink := seriesBaseColor(res, i, i)
		opacity := 1.0
		if op := res.SeriesOpacity(i); op != nil {
			opacity = *op
			if form := res.SeriesForm(i); r.Renderer == (SVG{}).Name() && (form == viewspec.ChartLine || form == viewspec.ChartArea) {
				// writePolyline sets both opacity and stroke-opacity.
				opacity *= *op
			}
		}
		color, ok := compositeOnWhite(ink, opacity)
		if !ok {
			r.warn("unchecked-color", location,
				fmt.Sprintf("Cannot calculate contrast or compare %q for %q.", ink, series.Label),
				"Use a hex color or check the rendered series manually.")
			continue
		}
		if ratio := whiteContrast(color); ratio < 3 {
			r.warn("low-contrast", location,
				fmt.Sprintf("%q uses %s at opacity %g, giving #%x and %.2f:1 against white (target 3:1).", series.Label, ink, opacity, color, ratio),
				"Choose a darker color or increase the series opacity.")
		}
		if first, ok := seen[color]; ok {
			r.warn("duplicate-color", location,
				fmt.Sprintf("%q and series[%d] %q both appear as #%x on white.", series.Label, first, res.Series[first].Label, color),
				"Assign distinct category colors or split the series across charts.")
		} else {
			seen[color] = i
		}
	}
}

// Accept CSS hex forms with or without alpha. Other CSS values can depend on
// browser state and must not be guessed or silently mapped to black.
func compositeOnWhite(ink string, opacity float64) ([3]byte, bool) {
	var rgb [3]byte
	ink = strings.TrimSpace(ink)
	if !strings.HasPrefix(ink, "#") {
		return rgb, false
	}
	digits := ink[1:]
	switch len(digits) {
	case 3, 4:
		expanded := make([]byte, 0, len(digits)*2)
		for i := 0; i < len(digits); i++ {
			expanded = append(expanded, digits[i], digits[i])
		}
		digits = string(expanded)
	case 6, 8:
	default:
		return rgb, false
	}
	channels, err := hex.DecodeString(digits)
	if err != nil {
		return rgb, false
	}
	if len(channels) == 4 {
		opacity *= float64(channels[3]) / 255
	}
	for i := range rgb {
		rgb[i] = byte(lerp8(255, float64(channels[i]), opacity))
	}
	return rgb, true
}

// Compare relative luminance in linear sRGB with a white background.
func whiteContrast(rgb [3]byte) float64 {
	linear := func(v byte) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	luminance := 0.2126*linear(rgb[0]) + 0.7152*linear(rgb[1]) + 0.0722*linear(rgb[2])
	return 1.05 / (luminance + 0.05)
}
