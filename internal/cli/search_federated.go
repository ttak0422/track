package cli

import (
	"github.com/ttak0422/track/internal/track/config"
	"github.com/ttak0422/track/internal/track/search"
)

// A missing cold cache is distinct from a failed vault. Keep healthy hits
// usable in either case and propagate read_state independently of the cap.
func (r searchRequest) federated(targets []vaultTarget, activeConfig *config.Config, active string) (map[string]any, error) {
	vaults := make([]search.Vault, 0, len(targets))
	defer func() {
		for _, v := range vaults {
			v.Store.Close()
		}
	}()
	unavailable := []map[string]any{}
	partial := []map[string]any{}
	pending := false
	for _, tgt := range targets {
		v := search.Vault{Name: tgt.Name, Cfg: activeConfig}
		var err error
		if tgt.Name != active {
			v.Cfg, err = r.config(tgt.Path)
		}
		if err == nil {
			v.Store, err = r.open(v.Cfg)
		}
		if err != nil {
			unavailable = append(unavailable, map[string]any{"name": tgt.Name, "path": tgt.Path, "error": err.Error()})
			continue
		}
		if v.Store == nil {
			pending = true
			continue
		}
		vaults = append(vaults, v)
	}
	var results search.Page
	var failed []search.Failed
	if !r.refreshOnly {
		var err error
		results, failed, err = search.Federated(vaults, r.query, r.limit, r.scope)
		if err != nil {
			return nil, err
		}
	}
	// A vault whose own query failed is the same hole in the answer as one that could not be opened,
	// so it is reported the same way rather than taking every other vault's hits down with it.
	for _, f := range failed {
		unavailable = append(unavailable, map[string]any{
			"name": f.Vault, "path": targetPath(targets, f.Vault), "error": f.Err.Error(),
		})
	}
	for _, v := range vaults {
		state, err := v.Store.ReadState()
		if err != nil {
			return nil, err
		}
		if state.Partial {
			partial = append(partial, map[string]any{"name": v.Name, "read_state": state})
		}
	}
	out := r.response(results, active, pending)
	out["unavailable"] = unavailable
	if len(partial) > 0 {
		out["partial"] = partial
	}
	return out, nil
}

// targetPath is where the vault the engine labelled name was registered, so a gap reported after the
// vault opened carries the same path as one reported when it would not open.
func targetPath(targets []vaultTarget, name string) string {
	for _, tgt := range targets {
		if tgt.Name == name {
			return tgt.Path
		}
	}
	return ""
}
