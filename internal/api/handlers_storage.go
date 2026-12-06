package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strconv"
	"strings"

	"coursefin/internal/catalog"
	"coursefin/internal/scanner"

	"github.com/go-chi/chi/v5"
)

func (h *handler) handleListSources(w http.ResponseWriter, r *http.Request) {
	sources, err := h.cat.ListSources(r.Context())
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	if sources == nil {
		sources = []catalog.StorageSource{}
	}
	for i := range sources {
		sources[i] = sanitizeStorageSource(sources[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}

func (h *handler) handleTestSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Driver   string          `json:"driver"`
		RootPath string          `json:"root_path"`
		Config   json.RawMessage `json:"config"`
	}
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	configJSON, err := sourceConfigJSON(req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid source config")
		return
	}
	if err := h.cat.TestSource(r.Context(), req.Driver, req.RootPath, configJSON); err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleBrowseRemoteDirs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Driver string          `json:"driver"`
		Path   string          `json:"path"`
		Config json.RawMessage `json:"config"`
	}
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	configJSON, err := sourceConfigJSON(req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid source config")
		return
	}
	root := strings.TrimSpace(req.Path)
	if root == "/" {
		root = ""
	}
	provider, err := h.cat.StorageProvider(req.Driver, "/", configJSON)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	entries, err := provider.Walk(r.Context(), "")
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	prefix := strings.Trim(strings.TrimSpace(root), "/")
	seen := map[string]bool{}
	type remoteDir struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	dirs := make([]remoteDir, 0)
	for _, entry := range entries {
		if !entry.IsDir {
			continue
		}
		rel := strings.Trim(entry.RelPath, "/")
		if prefix != "" && !strings.HasPrefix(rel, prefix+"/") {
			continue
		}
		child := strings.TrimPrefix(rel, prefix)
		child = strings.Trim(child, "/")
		if child == "" || strings.Contains(child, "/") || seen[child] {
			continue
		}
		seen[child] = true
		full := "/" + child
		if prefix != "" {
			full = "/" + prefix + "/" + child
		}
		dirs = append(dirs, remoteDir{Name: entry.Name, Path: full})
	}
	current := "/" + prefix
	if current == "/" {
		current = "/"
	}
	parent := "/"
	if prefix != "" {
		parent = "/" + strings.TrimSuffix(path.Dir(prefix), ".")
	}
	writeJSON(w, http.StatusOK, map[string]any{"current_path": current, "parent_path": parent, "entries": dirs})
}

func sourceConfigJSON(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "{}", nil
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(config)
	return string(encoded), err
}

func (h *handler) handleCreateSource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string          `json:"name"`
		Driver   string          `json:"driver"`
		RootPath string          `json:"root_path"`
		Config   json.RawMessage `json:"config"`
	}
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	configJSON, err := sourceConfigJSON(req.Config)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid source config")
		return
	}
	src, err := h.cat.CreateSourceWithConfig(r.Context(), req.Name, req.Driver, req.RootPath, configJSON)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sanitizeStorageSource(*src))
}

func sanitizeStorageSource(src catalog.StorageSource) catalog.StorageSource {
	if src.ConfigJSON == "" || src.ConfigJSON == "{}" {
		return src
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(src.ConfigJSON), &config); err != nil {
		src.ConfigJSON = "{}"
		return src
	}
	redactStorageSecrets(config)
	if encoded, err := json.Marshal(config); err == nil {
		src.ConfigJSON = string(encoded)
	}
	return src
}

func redactStorageSecrets(value any) {
	secretKeys := map[string]bool{"password": true, "pass": true, "token": true, "access_token": true, "refresh_token": true, "cookie": true, "authorization": true, "secret": true, "client_secret": true}
	var walk func(any)
	walk = func(node any) {
		switch v := node.(type) {
		case map[string]any:
			for key, child := range v {
				if secretKeys[strings.ToLower(key)] {
					v[key] = ""
				} else {
					walk(child)
				}
			}
		case []any:
			for _, child := range v {
				walk(child)
			}
		}
	}
	walk(value)
}

func (h *handler) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	if err := h.cat.DeleteSource(r.Context(), sourceID); err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleScanSource(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))

	asyncRaw := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("async")))
	if asyncRaw == "1" || asyncRaw == "true" {
		st, err := h.scanner.StartScanAsync(h.lifecycleCtx, sourceID)
		if err != nil {
			switch {
			case errors.Is(err, scanner.ErrSourceNotFound):
				writeError(w, http.StatusNotFound, err.Error())
			case errors.Is(err, scanner.ErrScanInProgress):
				writeError(w, http.StatusConflict, err.Error())
			default:
				writeError(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		writeJSON(w, http.StatusAccepted, st)
		return
	}

	rep, err := h.scanner.ScanSource(r.Context(), sourceID)
	if err != nil {
		switch {
		case errors.Is(err, scanner.ErrSourceNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, scanner.ErrScanInProgress):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *handler) handleScanStatus(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	if _, err := h.cat.GetSource(r.Context(), sourceID); err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.scanner.Status(sourceID))
}

func (h *handler) handleListDirs(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	prefix := r.URL.Query().Get("prefix")
	dirs, err := h.cat.ListIndexedDirs(r.Context(), sourceID, prefix)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	if dirs == nil {
		dirs = []catalog.IndexedDir{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"dirs": dirs})
}

func (h *handler) handleListFiles(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	if _, err := h.cat.GetSource(r.Context(), sourceID); err != nil {
		writeCatalogError(w, err)
		return
	}
	q := r.URL.Query()
	files, err := h.cat.ListMediaFilesWithAssigned(r.Context(), sourceID, q.Get("prefix"), q.Get("search"), q.Get("status"), q.Get("assigned"))
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	if files == nil {
		files = []catalog.MediaFile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": files})
}

func (h *handler) handlePurgeSourceMissingFiles(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	q := r.URL.Query()
	res, err := h.cat.PurgeUnassignedMissingMediaFiles(r.Context(), sourceID, q.Get("prefix"), q.Get("search"))
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *handler) handleDeleteMissingMediaFile(w http.ResponseWriter, r *http.Request) {
	mediaFileID := normalizeID(chi.URLParam(r, "id"))
	if err := h.cat.DeleteUnassignedMissingMediaFile(r.Context(), mediaFileID); err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceID   string `json:"source_id"`
		DirRelPath string `json:"dir_rel_path"`
	}
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	preview, err := h.cat.PreviewDirectoryImport(r.Context(), req.SourceID, req.DirRelPath)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (h *handler) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	var req catalog.CommitImportInput
	if err := decodeJSON(r, &req, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	course, err := h.cat.CommitDirectoryImport(r.Context(), req)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, course)
}

func (h *handler) handleListSourceSubtitles(w http.ResponseWriter, r *http.Request) {
	sourceID := normalizeID(chi.URLParam(r, "id"))
	q := r.URL.Query()
	var unmatchedOnly *bool
	if raw := strings.TrimSpace(q.Get("unmatched")); raw != "" {
		if b, err := strconv.ParseBool(raw); err == nil {
			unmatchedOnly = &b
		}
	}
	subs, err := h.cat.ListSourceSubtitles(r.Context(), sourceID, q.Get("prefix"), q.Get("search"), unmatchedOnly)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	if subs == nil {
		subs = []catalog.IndexedSubtitle{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"subtitles": subs})
}

func (h *handler) handleBindSubtitle(w http.ResponseWriter, r *http.Request) {
	subtitleID := normalizeID(chi.URLParam(r, "id"))
	var rawMap map[string]any
	var req catalog.BindSubtitleInput
	if err := decodeJSON(r, &rawMap, false); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if v, exists := rawMap["media_file_id"]; exists {
		if v == nil {
			empty := ""
			req.MediaFileID = &empty
		} else if s, ok := v.(string); ok {
			req.MediaFileID = &s
		} else {
			writeError(w, http.StatusBadRequest, "media_file_id must be a string or null")
			return
		}
	}
	if v, ok := rawMap["title"].(string); ok {
		req.Title = &v
	}
	if v, ok := rawMap["language"].(string); ok {
		req.Language = &v
	}
	if v, ok := rawMap["is_default"].(bool); ok {
		req.IsDefault = &v
	}
	if v, ok := rawMap["reset_auto"].(bool); ok {
		req.ResetAuto = v
	}

	updated, err := h.cat.BindSubtitle(r.Context(), subtitleID, req)
	if err != nil {
		writeCatalogError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
