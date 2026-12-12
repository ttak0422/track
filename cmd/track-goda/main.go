// Command track-goda provides interactive title lookup for the Neovim frontend.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shougo/goda.vim/host"
	"github.com/Shougo/goda.vim/sdk"
	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/index"
	"github.com/ttak0422/track/internal/track/store"
)

type plugin struct{}

func (plugin) Name() string { return "track" }
func (plugin) Handlers() map[string]sdk.Handler {
	return map[string]sdk.Handler{"lookupTitle": lookupTitle}
}

// Each call binds its own vault. One Neovim process may edit several vaults.
func lookupTitle(_ context.Context, _ sdk.Host, args []any) (any, error) {
	var vault, title string
	if err := sdk.DecodeArgs(args, &vault, &title); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(vault) || strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("an absolute vault path and a note title are required")
	}
	cfg, err := config.LoadAt(vault)
	if err != nil {
		return nil, err
	}
	if err := config.ValidateLinkTitle(cfg.LinkFormat, title); err != nil {
		return nil, err
	}
	if info, err := os.Stat(vault); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("vault directory unavailable: %s", vault)
	}
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	ix := index.New(cfg, st)
	if _, err := ix.EnsureInitialized(); err != nil {
		return nil, err
	}
	if _, err := ix.RefreshIfStale(); err != nil {
		return nil, err
	}
	state, err := st.ReadState()
	if err != nil {
		return nil, err
	}
	if state.Partial {
		return nil, fmt.Errorf("vault index is incomplete; cannot verify title")
	}
	ref, found, err := st.ResolveTerm(title)
	if err != nil {
		return nil, err
	}
	if found {
		return map[string]any{"found": true, "id": ref.NoteID, "path": cfg.PathForKind(ref.FileKind, ref.NoteID)}, nil
	}
	return map[string]any{"found": false}, nil
}

func main() { host.Main(plugin{}) }
