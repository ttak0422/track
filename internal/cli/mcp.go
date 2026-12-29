package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/mcp"
)

const mcpUsage = `Usage: track mcp [--vault NAME]

Serve search, resolve, backlinks, inspect_note and cite over stdio for one vault.
Use --vault NAME for a registered vault or TRACK_VAULT for a directory.
Otherwise the active vault is used. The client can read all its notes and saved
versions. Only connect a trusted client.

Search, resolution and backlinks use the existing index. Refresh it separately
with track search --refresh-only (use the same --vault NAME when registered).
`

func cmdMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprint(fs.Output(), mcpUsage) }
	var name string
	fs.Func("vault", "registered vault name", func(value string) error {
		if name != "" || value == "" {
			return errors.New("expected one nonempty vault name")
		}
		name = value
		return nil
	})
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if fs.NArg() != 0 {
		fs.Usage()
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serveMCP(ctx, name); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "track mcp:", err)
		return 1
	}
	return 0
}

func serveMCP(ctx context.Context, name string) error {
	var path string
	if name != "" {
		vaults, err := config.Vaults()
		if err != nil {
			return err
		}
		if path = vaults[name]; path == "" {
			return fmt.Errorf("unknown vault %q", name)
		}
	}
	cfg, err := config.LoadForInspection(path)
	if err != nil {
		return err
	}
	if err := requireVaultDir(cfg); err != nil {
		return err
	}
	return mcp.Serve(ctx, cfg, Version)
}
