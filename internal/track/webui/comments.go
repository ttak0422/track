package webui

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/ttak0422/track/internal/track/comments"
)

func (s *Server) handleComments(v *vaultView, w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, err, 400)
		return
	}
	ref, err := v.noteByID(id)
	if err != nil {
		writeError(w, err, 404)
		return
	}
	saving := r.Method == http.MethodPost
	if !saving && r.Method != http.MethodGet {
		writeError(w, errors.New("method not allowed"), 405)
		return
	}
	var change *comments.Change
	if saving {
		change = new(comments.Change)
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(change); err != nil {
			writeError(w, err, 400)
			return
		}
		v.reindexMu.Lock()
		defer v.reindexMu.Unlock()
		if err := v.store.RequireMetadata(id, v.cfg.MetadataPath(id)); err != nil {
			writeError(w, err, 409)
			return
		}
	}

	c, err := comments.Access(v.cfg.VaultDir, v.cfg.PathForKind(ref.FileKind, id), id, change)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, comments.ErrInvalid) {
			status = http.StatusBadRequest
		}
		if errors.Is(err, comments.ErrConflict) {
			status = http.StatusConflict
		}
		writeError(w, err, status)
		return
	}
	writeJSON(w, c)
}
