package cli

import (
	"flag"
	"io/fs"
	"os"
	"path"

	trackplugin "github.com/ttak0422/track/plugins/track"
)

// cmdSkills is independent of vault configuration. The caller owns installation
// and updates, so exporting never merges into an existing skills directory.
func cmdSkills(args []string) int {
	flags := flag.NewFlagSet("skills", flag.ContinueOnError)
	out := flags.String("out", "", "copy the bundled skills to a new directory")
	if code, ok := parseArgs(flags, args, "track skills [--out NEW_DIRECTORY]"); !ok {
		return code
	}
	if flags.NArg() != 0 || (flags.NFlag() != 0 && *out == "") {
		return fail("usage: track skills [--out NEW_DIRECTORY]")
	}
	bundle := trackplugin.Skills()
	names, err := fs.Glob(bundle, "*/SKILL.md")
	if err != nil {
		return fail("list skills: %v", err)
	}
	for i, name := range names {
		names[i] = path.Dir(name)
	}
	result := map[string]any{"skills": names}
	if *out != "" {
		if err := os.Mkdir(*out, 0755); err != nil {
			return fail("create new skills directory: %v", err)
		}
		if err := os.CopyFS(*out, bundle); err != nil {
			return fail("incomplete skills export: %v", err)
		}
		result["out"] = *out
	}
	return emit(result)
}
