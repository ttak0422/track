package render

import (
	"fmt"
	"math"
	"strconv"

	"github.com/ttak0422/track/internal/track/viewspec"
)

// SVG and standalone HTML use the light reader tokens. The reader uses the
// same slot in either theme. Explicit author colors never carry a slot.
var seriesPalette = []string{"#303030", "#b23a22", "#005e9e", "#79538a", "#766000", "#00696b"}

const (
	rampLow  = "#e4ebe7"
	rampHigh = "#286957"
)

func seriesColor(i int) string { return seriesPalette[i%len(seriesPalette)] }

// Both stops are internal six-digit hex colors. Interpolate the same values
// sent to ECharts, including the neutral center of a diverging ramp.
func interpolateColor(a, b string, t float64) string {
	t = math.Max(0, math.Min(1, t))
	from, _ := strconv.ParseUint(a[1:], 16, 24)
	to, _ := strconv.ParseUint(b[1:], 16, 24)
	channel := func(shift uint) int {
		return lerp8(float64((from>>shift)&255), float64((to>>shift)&255), t)
	}
	return fmt.Sprintf("#%02x%02x%02x", channel(16), channel(8), channel(0))
}

// Every observed category reserves its place even when the author supplies
// its exact color. A dot without a category takes its lane's slot.
func timelineSlots(res viewspec.Resolved) map[string]int {
	slots := map[string]int{}
	if res.Spec.Encoding.Color != nil && res.Grid != nil {
		for _, c := range res.Grid.Cells {
			if _, ok := slots[c.Color]; !ok && c.Color != "" {
				slots[c.Color] = len(slots)
			}
		}
	}
	return slots
}

func timelineStyle(res viewspec.Resolved, slots map[string]int, c viewspec.Cell) (color string, slot int, opacity float64) {
	slot, opacity = c.Row, 0.8
	if i, ok := slots[c.Color]; ok {
		slot = i
		channel := res.Spec.Encoding.Color
		if channel.Opacity != nil {
			opacity = *channel.Opacity
		}
		if explicit, ok := channel.Colors[c.Color]; ok {
			return explicit, -1, opacity
		}
	}
	return seriesColor(slot), slot, opacity
}
