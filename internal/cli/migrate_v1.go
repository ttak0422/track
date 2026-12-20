package cli

import (
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/migration"
)

func cmdMigrateV1(args []string) int {
	fs := flag.NewFlagSet("migrate-v1", flag.ContinueOnError)
	ids := fs.String("records", "", "comma-separated legacy note IDs to move to record/")
	out := fs.String("out", "", "new destination outside the source; omit to inspect only")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	cfg, err := config.Load()
	if err != nil {
		return fail("%v", err)
	}
	if err := requireVaultDir(cfg); err != nil {
		return fail("%v", err)
	}
	if *out != "" {
		dest, err := filepath.Abs(*out)
		if err != nil {
			return fail("%v", err)
		}
		if _, err = os.Lstat(dest); !os.IsNotExist(err) {
			return fail("destination must not exist")
		}
	}
	var records []int64
	if *ids != "" {
		for _, token := range strings.Split(*ids, ",") {
			id, err := strconv.ParseInt(strings.TrimSpace(token), 10, 64)
			if err != nil || id <= 0 {
				return fail("invalid record ID: %q", token)
			}
			records = append(records, id)
		}
	}
	report, err := migration.Run(cfg.VaultDir, *out, records...)
	if err != nil {
		return fail("%v", err)
	}
	return emit(report)
}
