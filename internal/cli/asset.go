package cli

import (
	"flag"
	"os"
	"strings"

	"github.com/ttak0422/track/internal/track/asset"
	"github.com/ttak0422/track/internal/track/config"
)

// cmdAsset routes the asset subcommands. Assets are media stored under the vault's single assets
// directory (<vault>/assets); they are not indexed notes, so these commands only touch config and the
// filesystem.
func cmdAsset(args []string) int {
	if len(args) == 0 {
		return fail("usage: track asset <import|dir> ...")
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "import":
		return cmdAssetImport(rest)
	case "dir":
		return cmdAssetDir(rest)
	default:
		return fail("unknown asset command %q", sub)
	}
}

// cmdAssetImport copies a local file into the vault's assets directory and reports the path plus the
// Markdown destination. Metadata always uses the vault-relative reference.
func cmdAssetImport(args []string) int {
	fs := flag.NewFlagSet("asset import", flag.ContinueOnError)
	file := fs.String("file", "", "path to the file to import (or pass it as the first argument)")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	src := strings.TrimSpace(*file)
	if src == "" && fs.NArg() > 0 {
		src = strings.TrimSpace(fs.Arg(0))
	}
	if src == "" {
		return fail("--file (or a path argument) is required")
	}

	cfg, err := config.Load()
	if err != nil {
		return fail("%v", err)
	}
	stored, err := asset.Import(cfg, src)
	if err != nil {
		return fail("%v", err)
	}
	// Notes, pages, records, journals and templates all live one level below the vault.
	ref := "../" + stored.Ref
	return emit(map[string]any{"path": stored.Path, "ref": ref, "name": stored.Name, "vault_ref": stored.Ref})
}

// cmdAssetDir reports the vault's assets directory, optionally creating it.
func cmdAssetDir(args []string) int {
	fs := flag.NewFlagSet("asset dir", flag.ContinueOnError)
	ensure := fs.Bool("ensure", false, "create the directory if it does not exist")
	if code, ok := parseArgs(fs, args); !ok {
		return code
	}
	cfg, err := config.Load()
	if err != nil {
		return fail("%v", err)
	}
	dir := cfg.AssetsDir()
	if *ensure {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fail("create assets dir: %v", err)
		}
	}
	return emit(map[string]any{"dir": dir})
}
