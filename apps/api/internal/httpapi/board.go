package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/report"
)

// boardHandlers serves projects, work items and their reports. Until accounts exist every
// request acts as board.DevOwnerID.
type boardHandlers struct {
	logger  *slog.Logger
	svc     *board.Service
	reports *report.Service
}

func (h *boardHandlers) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects", h.listProjects)
	mux.HandleFunc("POST /projects", h.createProject)
	mux.HandleFunc("GET /projects/{projectId}", h.getProject)
	mux.HandleFunc("PATCH /projects/{projectId}", h.updateProject)

	mux.HandleFunc("GET /projects/{projectId}/items", h.listItems)
	mux.HandleFunc("POST /projects/{projectId}/items", h.createItem)
	mux.HandleFunc("GET /projects/{projectId}/items/{itemId}", h.getItem)
	mux.HandleFunc("PATCH /projects/{projectId}/items/{itemId}", h.updateItem)
	mux.HandleFunc("DELETE /projects/{projectId}/items/{itemId}", h.deleteItem)

	h.registerSprints(mux)
	h.registerHistory(mux)
	h.registerReports(mux)
}

func (h *boardHandlers) fail(w http.ResponseWriter, r *http.Request, err error) {
	writeServiceError(w, r, h.logger, err)
}

func (h *boardHandlers) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.svc.ListProjects(r.Context(), board.DevOwnerID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]projectJSON, len(projects))
	for i := range projects {
		out[i] = toProjectJSON(&projects[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

func (h *boardHandlers) createProject(w http.ResponseWriter, r *http.Request) {
	var req createProjectRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	columns := toColumnInputs(fields, req.Columns)
	customFields := toFieldInputs(fields, req.Fields)
	if len(fields) > 0 {
		h.fail(w, r, &board.ValidationError{Fields: fields})
		return
	}

	p, err := h.svc.CreateProject(r.Context(), board.DevOwnerID, board.NewProject{
		Key:     req.Key,
		Name:    req.Name,
		Levels:  req.Levels,
		Columns: columns,
		Rules:   req.Rules.patch(),
		Fields:  customFields,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeProject(w, http.StatusCreated, p)
}

func (h *boardHandlers) getProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	p, err := h.svc.GetProject(r.Context(), board.DevOwnerID, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeProject(w, http.StatusOK, p)
}

func (h *boardHandlers) updateProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	version, ok := ifMatchVersion(w, r)
	if !ok {
		return
	}
	var req updateProjectRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	columns := toColumnInputs(fields, req.Columns)
	customFields := toFieldInputs(fields, req.Fields)
	if len(fields) > 0 {
		h.fail(w, r, &board.ValidationError{Fields: fields})
		return
	}

	p, err := h.svc.UpdateProject(r.Context(), board.DevOwnerID, id, version, board.ProjectPatch{
		Name:    req.Name,
		Levels:  req.Levels,
		Columns: columns,
		Rules:   req.Rules.patch(),
		Fields:  customFields,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeProject(w, http.StatusOK, p)
}

func (h *boardHandlers) listItems(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}

	q := r.URL.Query()
	var f board.ItemFilter
	bad := map[string]string{}
	if s := q.Get("parentId"); s == "none" {
		f.RootsOnly = true
	} else if s != "" {
		f.ParentID = queryID(bad, "parentId", s)
	}
	if s := q.Get("ancestorId"); s != "" {
		f.AncestorID = queryID(bad, "ancestorId", s)
	}
	if s := q.Get("sprintId"); s == "none" {
		f.BacklogOnly = true
	} else if s != "" {
		f.SprintID = queryID(bad, "sprintId", s)
	}
	if s := q.Get("level"); s != "" {
		level, err := strconv.Atoi(s)
		if err != nil || level < 0 || level >= board.LevelCount {
			bad["level"] = "must be between 0 and 3"
		} else {
			f.Level = &level
		}
	}
	if len(bad) > 0 {
		writeProblem(w, http.StatusBadRequest, "Invalid query parameters.", bad)
		return
	}

	items, err := h.svc.ListItems(r.Context(), board.DevOwnerID, projectID, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]itemJSON, len(items))
	for i := range items {
		out[i] = toItemJSON(&items[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h *boardHandlers) createItem(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	var req createItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	ids := parseIDs(fields, map[string]*string{"parentId": req.ParentID, "columnId": req.ColumnID, "sprintId": req.SprintID})
	values := toFieldValues(fields, req.Fields)
	if len(fields) > 0 {
		h.fail(w, r, &board.ValidationError{Fields: fields})
		return
	}

	level := -1 // reported by the service as missing
	if req.Level != nil {
		level = *req.Level
	}
	item, err := h.svc.CreateItem(r.Context(), board.DevOwnerID, projectID, board.NewItem{
		Level:       level,
		Title:       req.Title,
		Description: req.Description,
		ParentID:    ids["parentId"],
		ColumnID:    ids["columnId"],
		SprintID:    ids["sprintId"],
		Estimate:    req.Estimate,
		Fields:      values,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", "/projects/"+projectID.Hex()+"/items/"+item.ID.Hex())
	writeItem(w, http.StatusCreated, item)
}

func (h *boardHandlers) getItem(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	item, err := h.svc.GetItem(r.Context(), board.DevOwnerID, projectID, itemID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeItem(w, http.StatusOK, item)
}

func (h *boardHandlers) updateItem(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	version, ok := ifMatchVersion(w, r)
	if !ok {
		return
	}
	var req updateItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := map[string]string{}
	rawIDs := map[string]*string{"columnId": req.ColumnID, "parentId": req.ParentID.Value, "sprintId": req.SprintID.Value}
	if req.Position != nil {
		rawIDs["position.afterId"] = req.Position.AfterID
		rawIDs["position.beforeId"] = req.Position.BeforeID
	}
	ids := parseIDs(fields, rawIDs)
	values := toFieldValues(fields, req.Fields)
	if len(fields) > 0 {
		h.fail(w, r, &board.ValidationError{Fields: fields})
		return
	}
	var position *board.Position
	if req.Position != nil {
		position = &board.Position{AfterID: ids["position.afterId"], BeforeID: ids["position.beforeId"]}
	}

	item, err := h.svc.UpdateItem(r.Context(), board.DevOwnerID, projectID, itemID, version, board.ItemPatch{
		Title:       req.Title,
		Description: req.Description,
		ParentID:    board.Nullable[bson.ObjectID]{Set: req.ParentID.Set, Value: ids["parentId"]},
		ColumnID:    ids["columnId"],
		SprintID:    board.Nullable[bson.ObjectID]{Set: req.SprintID.Set, Value: ids["sprintId"]},
		Estimate:    board.Nullable[float64]{Set: req.Estimate.Set, Value: req.Estimate.Value},
		Position:    position,
		Fields:      values,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeItem(w, http.StatusOK, item)
}

func (h *boardHandlers) deleteItem(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "itemId")
	if !ok {
		return
	}
	var subtree bool
	if s := r.URL.Query().Get("subtree"); s != "" {
		var err error
		if subtree, err = strconv.ParseBool(s); err != nil {
			writeProblem(w, http.StatusBadRequest, "Invalid query parameters.", map[string]string{"subtree": "must be true or false"})
			return
		}
	}
	version, ok := ifMatchVersion(w, r)
	if !ok {
		return
	}

	if err := h.svc.DeleteItem(r.Context(), board.DevOwnerID, projectID, itemID, version, subtree); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeProject(w http.ResponseWriter, status int, p *board.Project) {
	if status == http.StatusCreated {
		w.Header().Set("Location", "/projects/"+p.ID.Hex())
	}
	w.Header().Set("ETag", etag(p.Version))
	writeJSON(w, status, toProjectJSON(p))
}

func writeItem(w http.ResponseWriter, status int, item *board.WorkItem) {
	w.Header().Set("ETag", etag(item.Version))
	writeJSON(w, status, toItemJSON(item))
}

func queryID(bad map[string]string, name, s string) *bson.ObjectID {
	id, err := bson.ObjectIDFromHex(s)
	if err != nil {
		bad[name] = "is not a valid id"
		return nil
	}
	return &id
}
