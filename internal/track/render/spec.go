package render

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ttak0422/track/internal/track/dataset"
	"github.com/ttak0422/track/internal/track/viewspec"
)

// EChartsOptionFromSpecDir resolves an embedded View Spec (a fenced ```viewspec block, or a
// ".viewspec.json" asset) to its ECharts option JSON, which a frontend hands to its own ECharts
// instance — chart semantics stay decided here. dataDir is the vault's canonical-data directory:
// data.source and overlay sources are JSONL paths resolved inside it, so a note-embedded chart can
// reference the vault's data/ files while inline data.records keeps working. An empty dataDir allows
// inline data only (the isolated-asset path); source marker overlays are likewise ignored there,
// while line/band overlays and inline marker records travel with the spec and always render.
func EChartsOptionFromSpecDir(specJSON []byte, dataDir string) (string, error) {
	return EChartsOptionFromSnapshot(specJSON, dataDir, new(dataset.Snapshot))
}

// EChartsOptionFromSnapshot resolves one chart using the caller's build-wide data.
func EChartsOptionFromSnapshot(specJSON []byte, dataDir string, files *dataset.Snapshot) (string, error) {
	res, err := ResolveSpecFromSnapshot(specJSON, dataDir, files)
	if err != nil {
		return "", err
	}
	return EChartsOptionJSON(res)
}

// SVGFromSpec renders a standalone attachment using only its embedded records.
func SVGFromSpec(specJSON []byte) (string, error) {
	res, err := resolveSpecDir(specJSON, "")
	if err != nil {
		return "", err
	}
	return (SVG{}).Render(res)
}

// resolveSpecDir starts a separate operation for an isolated chart.
func resolveSpecDir(specJSON []byte, dataDir string) (viewspec.Resolved, error) {
	return ResolveSpecFromSnapshot(specJSON, dataDir, new(dataset.Snapshot))
}

// ResolveSpecFromSnapshot resolves a chart and its overlays using the first read
// of each file in this operation. An empty dataDir still permits only inline data.
func ResolveSpecFromSnapshot(specJSON []byte, dataDir string, files *dataset.Snapshot) (viewspec.Resolved, error) {
	vs, err := viewspec.Load(bytes.NewReader(specJSON))
	if err != nil {
		return viewspec.Resolved{}, err
	}
	records := vs.Data.Records
	if len(records) == 0 {
		if dataDir == "" {
			return viewspec.Resolved{}, fmt.Errorf("embedded chart requires inline data (data.records); data.source is not supported here")
		}
		if records, err = readJSONLIn(files, dataDir, vs.Data.Source); err != nil {
			return viewspec.Resolved{}, err
		}
	}
	if err := dataset.ValidateRecords(vs.Data.Kind, records); err != nil {
		return viewspec.Resolved{}, fmt.Errorf("data: %w", err)
	}
	res := vs.Resolve(records)
	// Only source overlays read a file here (line/band literals and inline marker records resolve in
	// Resolve). They need a data directory; the isolated-asset path keeps ignoring them, matching the
	// documented asset-embed contract.
	for i, ov := range vs.Overlays {
		if ov.Source == "" || dataDir == "" {
			continue
		}
		ovRecords, err := readJSONLIn(files, dataDir, ov.Source)
		if err != nil {
			return viewspec.Resolved{}, fmt.Errorf("overlay[%d]: %w", i, err)
		}
		if err := dataset.ValidateRecords(ov.Kind, ovRecords); err != nil {
			return viewspec.Resolved{}, fmt.Errorf("overlay[%d]: %w", i, err)
		}
		res.Markers = append(res.Markers, ov.Markers(ovRecords)...)
	}
	return res, nil
}

// readJSONLIn reads a JSONL data source confined to dir, so a spec written in a note cannot escape the
// vault's data directory via ".." or an absolute path (the same rule the site's asset collection uses).
func readJSONLIn(files *dataset.Snapshot, dir, source string) ([]dataset.Record, error) {
	source = strings.TrimSpace(source)
	if filepath.IsAbs(source) || strings.Contains(source, "..") {
		return nil, fmt.Errorf("data source %q must be a relative path inside the vault data directory", source)
	}
	records, _, err := files.ReadIn(dir, filepath.FromSlash(source))
	return records, err
}
