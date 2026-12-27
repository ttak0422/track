package cli

import (
	"flag"

	"github.com/ttak0422/track/internal/track/migration"
)

func cmdImportDir(args []string) int {
	fs := flag.NewFlagSet("import-dir", flag.ContinueOnError)
	src := fs.String("src", "", "plain Markdown directory to read recursively")
	out := fs.String("out", "", "new v1 vault directory outside the source")
	token := fs.String("apply", "", "apply the exact plan returned by a previous preview")
	const usage = "track import-dir --src DIR --out NEW_DIR [--apply TOKEN]"
	if code, ok := parseArgs(fs, args, usage+"\nPreview file IDs, titles and link conversions without writing."); !ok {
		return code
	}
	var apply bool
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "apply" {
			apply = true
		}
	})
	if fs.NArg() != 0 || *src == "" || *out == "" || apply && *token == "" {
		return fail("usage: %s", usage)
	}
	if selectedVault != "" {
		return fail("import-dir uses explicit --src and --out directories; omit --vault")
	}
	report, err := migration.Directory(*src, *out, *token)
	if err != nil {
		return fail("import-dir: %v", err)
	}
	return emit(report)
}
