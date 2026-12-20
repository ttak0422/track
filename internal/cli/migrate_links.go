package cli

import (
	"flag"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/migration"
)

func cmdMigrateLinks(args []string) int {
	fs := flag.NewFlagSet("migrate-links", flag.ContinueOnError)
	token := fs.String("apply", "", "apply the exact changes from a preview token and back up the original files")
	if code, ok := parseArgs(fs, args, "track migrate-links [--apply TOKEN]\nPreview title links as stable ID links in a vault with link_format: id-v1."); !ok {
		return code
	}
	if fs.NArg() != 0 || (fs.NFlag() > 0 && *token == "") {
		return fail("usage: track migrate-links [--apply TOKEN]")
	}
	cfg, err := config.Load()
	if err != nil {
		return fail("%v", err)
	}
	if err := requireVaultDir(cfg); err != nil {
		return fail("%v", err)
	}
	report, err := migration.Links(cfg, *token)
	if err != nil {
		return fail("%v", err)
	}
	return emit(report)
}
