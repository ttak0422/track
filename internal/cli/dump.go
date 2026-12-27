package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"io/fs"
	"runtime"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/vaultfile"
)

// Keep the shareable output on an allowlist. Neither configuration values nor
// underlying errors are safe to print here, even when a vault is unavailable.
func cmdDump(args []string) int {
	seen := make(map[string]bool)
	for _, section := range args {
		switch section {
		case "runtime", "vault", "cache":
		default:
			return fail("dump: choose runtime, vault or cache")
		}
		if seen[section] {
			return fail("dump: specify each section at most once")
		}
		seen[section] = true
	}

	var cfg *config.Config
	if seen["vault"] || seen["cache"] {
		var err error
		cfg, err = config.LoadForInspection("")
		if err != nil {
			return fail("dump: cannot read the configuration or vault layout")
		}
	}

	entries := make([]map[string]any, 0, len(args))
	for _, section := range args {
		entry := map[string]any{"section": section}
		switch section {
		case "runtime":
			entry["os"], entry["arch"] = runtime.GOOS, runtime.GOARCH
			entry["go"] = version.Lang(runtime.Version())
		case "vault":
			entry["root"] = dumpFileType(cfg.VaultDir)
			entry["metadata"] = dumpFileType(cfg.MetadataDir())
			entry["journals"] = dumpFileType(cfg.JournalDir())
			if cfg.SplitDocuments {
				entry["pages"] = dumpFileType(cfg.NoteDir())
				entry["records"] = dumpFileType(cfg.RecordDir())
			} else {
				entry["notes"] = dumpFileType(cfg.NoteDir())
			}
		case "cache":
			entry["expected_schema"] = config.IndexSchemaVersion
			entry["index"] = dumpFileType(cfg.DBPath)
		}
		entries = append(entries, entry)
	}
	// Preserve the original, indented version-only response for a bare dump.
	b, err := json.MarshalIndent(struct {
		Version string           `json:"version"`
		Entries []map[string]any `json:"entries"`
	}{Version, entries}, "", "  ")
	if err != nil {
		return fail("dump: cannot encode diagnostics")
	}
	fmt.Println(string(b))
	return 0
}

func dumpFileType(path string) string {
	info, err := vaultfile.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "missing"
	case err != nil:
		return "unavailable"
	case info.IsDir():
		return "directory"
	case info.Mode().IsRegular():
		return "file"
	default:
		return "other"
	}
}
