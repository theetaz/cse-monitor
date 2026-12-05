package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/workspace"
)

// Workspace routes (roadmap item 3.10): named layouts with role templates and
// the user's keyboard shortcut overrides. Layout documents are validated by
// internal/workspace before they are stored.
func (s *Server) registerWorkspaceRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/workspace", s.handleGetWorkspace)
	m.HandleFunc("GET /api/v1/workspace/templates", s.handleWorkspaceTemplates)
	m.HandleFunc("POST /api/v1/workspace/layouts", s.handleCreateLayout)
	m.HandleFunc("POST /api/v1/workspace/layouts/order", s.handleReorderLayouts)
	m.HandleFunc("POST /api/v1/workspace/layouts/{id}", s.handleUpdateLayout)
	m.HandleFunc("DELETE /api/v1/workspace/layouts/{id}", s.handleDeleteLayout)
	m.HandleFunc("POST /api/v1/workspace/layouts/{id}/activate", s.handleActivateLayout)
	m.HandleFunc("POST /api/v1/workspace/shortcuts", s.handleSaveShortcuts)
}

func writeWorkspaceErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workspace.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, db.ErrLayoutLimit):
		writeError(w, http.StatusConflict, "you can keep at most 24 layouts; delete one first")
	default:
		writeRepoErr(w, err)
	}
}

func workspaceLimits() map[string]int {
	return map[string]int{
		"maxLayouts": workspace.MaxLayoutsPerUser, "maxNameLength": workspace.MaxNameRunes,
		"maxWidgets": workspace.MaxWidgets, "gridColumns": workspace.GridColumns, "maxWidgetHeight": workspace.MaxWidgetHeight,
	}
}

// sanitizeState decodes and validates a layout document.
func sanitizeState(raw json.RawMessage) (json.RawMessage, error) {
	var st workspace.State
	if len(raw) == 0 || string(raw) == "null" {
		st = workspace.State{}
	} else if err := json.Unmarshal(raw, &st); err != nil {
		return nil, fmt.Errorf("%w: state is not a layout document: %v", workspace.ErrInvalid, err)
	}
	clean, err := workspace.Sanitize(st)
	if err != nil {
		return nil, err
	}
	return json.Marshal(clean)
}

func (s *Server) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	uid := s.currentUserID(r)
	if repo == nil || uid == "" {
		writeJSON(w, http.StatusOK, map[string]any{"personal": false, "layouts": []db.WorkspaceLayout{},
			"activeId": nil, "shortcuts": map[string]string{}, "limits": workspaceLimits()})
		return
	}
	layouts, err := repo.ListWorkspaceLayouts(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	prefs, err := repo.GetWorkspacePrefs(r.Context(), uid)
	if err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"personal": true, "layouts": layouts, "activeId": prefs.ActiveLayoutID,
		"shortcuts": prefs.Shortcuts, "limits": workspaceLimits()})
}

func (s *Server) handleWorkspaceTemplates(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"templates": workspace.Templates(),
		"reserved":  workspace.Reserved,
		"limits":    workspaceLimits(),
		"enums": map[string][]string{
			"desks": workspace.Desks, "paneModules": workspace.PaneModules, "widgetTypes": workspace.WidgetTypes,
		},
	})
}

func (s *Server) handleCreateLayout(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Name     string          `json:"name"`
		Role     string          `json:"role"`
		State    json.RawMessage `json:"state"`
		Template string          `json:"template"` // create from a role template instead of state
		Activate bool            `json:"activate"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	name, err := workspace.CleanName(body.Name)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	role, err := workspace.CleanRole(body.Role)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	state := body.State
	if body.Template != "" {
		tpl, ok := workspace.TemplateFor(body.Template)
		if !ok {
			writeError(w, http.StatusBadRequest, "unknown template "+body.Template)
			return
		}
		state, _ = json.Marshal(tpl.State)
		role = tpl.Role
	}
	clean, err := sanitizeState(state)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	l, err := repo.CreateWorkspaceLayout(r.Context(), uid, name, role, clean, workspace.MaxLayoutsPerUser)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	if body.Activate {
		if err := repo.SetActiveWorkspaceLayout(r.Context(), uid, l.ID); err != nil {
			writeRepoErr(w, err)
			return
		}
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) handleUpdateLayout(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid layout id")
		return
	}
	var body struct {
		Name  *string         `json:"name"`
		State json.RawMessage `json:"state"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if body.Name == nil && body.State == nil {
		writeError(w, http.StatusBadRequest, "nothing to update: send name and/or state")
		return
	}
	if body.Name != nil {
		n, err := workspace.CleanName(*body.Name)
		if err != nil {
			writeWorkspaceErr(w, err)
			return
		}
		body.Name = &n
	}
	var clean json.RawMessage
	if body.State != nil {
		var err error
		if clean, err = sanitizeState(body.State); err != nil {
			writeWorkspaceErr(w, err)
			return
		}
	}
	l, err := repo.UpdateWorkspaceLayout(r.Context(), uid, id, body.Name, clean)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) handleDeleteLayout(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid layout id")
		return
	}
	if err := repo.DeleteWorkspaceLayout(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleActivateLayout(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid layout id")
		return
	}
	if err := repo.SetActiveWorkspaceLayout(r.Context(), uid, id); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"activeId": id})
}

func (s *Server) handleReorderLayouts(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil || len(body.IDs) > workspace.MaxLayoutsPerUser {
		writeError(w, http.StatusBadRequest, "send {\"ids\": [...]} listing every layout once")
		return
	}
	if err := repo.ReorderWorkspaceLayouts(r.Context(), uid, body.IDs); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"order": body.IDs})
}

func (s *Server) handleSaveShortcuts(w http.ResponseWriter, r *http.Request) {
	repo, uid, ok := s.userRepo(w, r)
	if !ok {
		return
	}
	var body struct {
		Bindings map[string]string `json:"bindings"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	clean, err := workspace.SanitizeBindings(body.Bindings)
	if err != nil {
		writeWorkspaceErr(w, err)
		return
	}
	if err := repo.SaveWorkspaceShortcuts(r.Context(), uid, clean); err != nil {
		writeRepoErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shortcuts": clean})
}
