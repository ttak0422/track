package render

import "github.com/ttak0422/track/internal/track/viewspec"

// addPointExtra decorates the actual drawable item. Keeping href and note on
// that item lets the static publisher apply its usual note-slug rewrite at
// any nesting depth and lets ECharts return it unchanged in event params.
func addPointExtra(item map[string]any, ex *viewspec.PointExtra) {
	if ex == nil {
		return
	}
	if ex.Href != "" {
		item["href"] = ex.Href
	}
	if ex.Note != "" {
		item["note"] = ex.Note
	}
	if ex.Href != "" || ex.Note != "" {
		item["cursor"] = "pointer"
	}
	if len(ex.Detail) > 0 {
		rows := make([]any, 0, len(ex.Detail))
		for _, kv := range ex.Detail {
			rows = append(rows, map[string]any{"label": kv.Label, "value": kv.Value})
		}
		item["detail"] = rows
	}
}

// Array-valued items stay arrays when provenance was not requested.
func evidenceValue(value any, extra *viewspec.PointExtra) any {
	if extra == nil {
		return value
	}
	item := map[string]any{"value": value}
	addPointExtra(item, extra)
	return item
}
