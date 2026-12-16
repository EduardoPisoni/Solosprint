package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

func (h *boardHandlers) registerHistory(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/{projectId}/history", h.listHistory)
}

type entityRefJSON struct {
	Kind    board.EntityKind `json:"kind"`
	ID      string           `json:"id"`
	Key     string           `json:"key,omitempty"`
	Version int64            `json:"version"`
}

type fieldChangeJSON struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

type historyEntryJSON struct {
	ID        string            `json:"id"`
	ProjectID string            `json:"projectId"`
	ActionID  string            `json:"actionId"`
	At        time.Time         `json:"at"`
	ActorID   string            `json:"actorId"`
	Action    string            `json:"action"`
	Entity    entityRefJSON     `json:"entity"`
	Changes   []fieldChangeJSON `json:"changes"`
	Snapshot  any               `json:"snapshot"`
	Cause     string            `json:"cause,omitempty"`
}

func (h *boardHandlers) listHistory(w http.ResponseWriter, r *http.Request) {
	projectID, ok := pathID(w, r, "projectId")
	if !ok {
		return
	}

	q := r.URL.Query()
	var f board.HistoryFilter
	bad := map[string]string{}
	if s := q.Get("entityId"); s != "" {
		f.EntityID = queryID(bad, "entityId", s)
	}
	if s := q.Get("before"); s != "" {
		f.Before = queryID(bad, "before", s)
	}
	if s := q.Get("limit"); s != "" {
		limit, err := strconv.Atoi(s)
		if err != nil || limit < 1 || limit > board.MaxHistoryLimit {
			bad["limit"] = fmt.Sprintf("must be between 1 and %d", board.MaxHistoryLimit)
		} else {
			f.Limit = limit
		}
	}
	if len(bad) > 0 {
		writeProblem(w, http.StatusBadRequest, "Invalid query parameters.", bad)
		return
	}

	entries, err := h.svc.ListHistory(r.Context(), board.DevOwnerID, projectID, f)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]historyEntryJSON, len(entries))
	for i := range entries {
		if out[i], err = toHistoryEntryJSON(&entries[i]); err != nil {
			h.fail(w, r, err)
			return
		}
	}

	// A full page may have more behind it; a short one is the end.
	var nextBefore *string
	limit := f.Limit
	if limit == 0 {
		limit = board.DefaultHistoryLimit
	}
	if len(out) == limit {
		nextBefore = &out[len(out)-1].ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": out, "nextBefore": nextBefore})
}

func toHistoryEntryJSON(e *board.HistoryEntry) (historyEntryJSON, error) {
	changes := make([]fieldChangeJSON, len(e.Changes))
	for i, c := range e.Changes {
		changes[i] = fieldChangeJSON{Field: c.Field, From: jsonValue(c.From), To: jsonValue(c.To)}
	}

	doc, err := e.DecodeSnapshot()
	if err != nil {
		return historyEntryJSON{}, err
	}
	var snapshot any
	switch d := doc.(type) {
	case *board.Project:
		snapshot = toProjectJSON(d)
	case *board.WorkItem:
		snapshot = toItemJSON(d)
	case *board.Sprint:
		snapshot = toSprintJSON(d)
	}

	return historyEntryJSON{
		ID:        e.ID.Hex(),
		ProjectID: e.ProjectID.Hex(),
		ActionID:  e.ActionID.Hex(),
		At:        e.At,
		ActorID:   e.ActorID.Hex(),
		Action:    e.Action,
		Entity: entityRefJSON{
			Kind:    e.Entity.Kind,
			ID:      e.Entity.ID.Hex(),
			Key:     e.Entity.Key,
			Version: e.Entity.Version,
		},
		Changes:  changes,
		Snapshot: snapshot,
		Cause:    e.Cause,
	}, nil
}

// jsonValue turns a changed field's value into its API form: ids as hex
// strings, times in UTC, columns and custom fields with their schemas. Values come as
// the service built them or as MongoDB decoded them, so both forms are
// handled. Field names of stored documents already match the API's.
func jsonValue(v any) any {
	switch v := v.(type) {
	case bson.ObjectID:
		return v.Hex()
	case time.Time:
		return v.UTC()
	case bson.DateTime:
		return v.Time().UTC()
	case []board.Column:
		return toProjectJSON(&board.Project{Columns: v}).Columns
	case []board.Field:
		return toFieldsJSON(v)
	case board.Rules:
		return toRulesJSON(v)
	case bson.D:
		m := make(map[string]any, len(v))
		for _, e := range v {
			m[e.Key] = jsonValue(e.Value)
		}
		return m
	case bson.A:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = jsonValue(x)
		}
		return out
	default:
		return v
	}
}
