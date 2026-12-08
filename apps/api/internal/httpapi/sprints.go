package httpapi

import (
	"net/http"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

func (h *boardHandlers) registerSprints(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{projectId}/sprints", h.listSprints)
	mux.HandleFunc("POST /projects/{projectId}/sprints", h.createSprint)
	mux.HandleFunc("GET /projects/{projectId}/sprints/{sprintId}", h.getSprint)
	mux.HandleFunc("PATCH /projects/{projectId}/sprints/{sprintId}", h.updateSprint)
	mux.HandleFunc("DELETE /projects/{projectId}/sprints/{sprintId}", h.deleteSprint)
}

func (h *boardHandlers) listSprints(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	sprints, err := h.svc.ListSprints(r.Context(), board.DevOwnerID, projectID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]sprintJSON, len(sprints))
	for i := range sprints {
		out[i] = toSprintJSON(&sprints[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"sprints": out})
}

func (h *boardHandlers) createSprint(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	var req createSprintRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	sp, err := h.svc.CreateSprint(r.Context(), board.DevOwnerID, projectID, board.NewSprint{
		Name:      req.Name,
		Goal:      req.Goal,
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.Hex()+"/sprints/"+sp.ID.Hex())
	writeSprint(w, http.StatusCreated, sp)
}

func (h *boardHandlers) getSprint(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	sprintID, ok := pathID(w, r, "sprintId")
	if !ok {
		return
	}
	sp, err := h.svc.GetSprint(r.Context(), board.DevOwnerID, projectID, sprintID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeSprint(w, http.StatusOK, sp)
}

func (h *boardHandlers) updateSprint(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	sprintID, ok := pathID(w, r, "sprintId")
	if !ok {
		return
	}
	version, ok := ifMatchVersion(w, r)
	if !ok {
		return
	}
	var req updateSprintRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	sp, err := h.svc.UpdateSprint(r.Context(), board.DevOwnerID, projectID, sprintID, version, board.SprintPatch{
		Name:      req.Name,
		Goal:      req.Goal,
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeSprint(w, http.StatusOK, sp)
}

func (h *boardHandlers) deleteSprint(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	sprintID, ok := pathID(w, r, "sprintId")
	if !ok {
		return
	}
	version, ok := ifMatchVersion(w, r)
	if !ok {
		return
	}
	if err := h.svc.DeleteSprint(r.Context(), board.DevOwnerID, projectID, sprintID, version); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeSprint(w http.ResponseWriter, status int, sp *board.Sprint) {
	w.Header().Set("ETag", etag(sp.Version))
	writeJSON(w, status, toSprintJSON(sp))
}
