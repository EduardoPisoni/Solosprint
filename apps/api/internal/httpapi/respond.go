package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// maxBodyBytes caps request bodies.
const maxBodyBytes = 1 << 20

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// problem is an RFC 9457 problem details body.
type problem struct {
	Type   string            `json:"type"`
	Title  string            `json:"title"`
	Status int               `json:"status"`
	Detail string            `json:"detail,omitempty"`
	Errors map[string]string `json:"errors,omitempty"`
}

func writeProblem(w http.ResponseWriter, status int, detail string, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(problem{
		Type:   "about:blank",
		Title:  http.StatusText(status),
		Status: status,
		Detail: detail,
		Errors: fields,
	})
}

// writeServiceError maps a board error to its HTTP status. Unknown errors
// are logged and answered with 500, without leaking their text.
func writeServiceError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var verr *board.ValidationError
	switch {
	case errors.As(err, &verr):
		writeProblem(w, http.StatusUnprocessableEntity, "The request has invalid fields.", verr.Fields)
	case errors.Is(err, board.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "The resource does not exist.", nil)
	case errors.Is(err, board.ErrVersionConflict):
		writeProblem(w, http.StatusPreconditionFailed, err.Error(), nil)
	case errors.Is(err, board.ErrKeyTaken), errors.Is(err, board.ErrColumnInUse), errors.Is(err, board.ErrPositionStale),
		errors.Is(err, board.ErrHasChildren), errors.Is(err, board.ErrSprintOverlap), errors.Is(err, board.ErrWIPLimit):
		writeProblem(w, http.StatusConflict, err.Error(), nil)
	default:
		logger.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeProblem(w, http.StatusInternalServerError, "", nil)
	}
}

// decodeJSON reads a single JSON object into dst, rejecting unknown fields.
// On failure it writes the response and returns false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		writeProblem(w, http.StatusBadRequest, "Invalid JSON body: "+err.Error(), nil)
		return false
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeProblem(w, http.StatusBadRequest, "The body must hold a single JSON object.", nil)
		return false
	}
	return true
}

// pathID parses an id path value. An id that is not a valid ObjectID
// cannot name a resource, so it is a 404.
func pathID(w http.ResponseWriter, r *http.Request, name string) (bson.ObjectID, bool) {
	id, err := bson.ObjectIDFromHex(r.PathValue(name))
	if err != nil {
		writeProblem(w, http.StatusNotFound, "The resource does not exist.", nil)
		return bson.ObjectID{}, false
	}
	return id, true
}

// parseIDs parses optional ids from a request body, collecting errors by
// field name.
func parseIDs(fields map[string]string, ids map[string]*string) map[string]*bson.ObjectID {
	out := make(map[string]*bson.ObjectID, len(ids))
	for field, s := range ids {
		if s == nil {
			continue
		}
		id, err := bson.ObjectIDFromHex(*s)
		if err != nil {
			fields[field] = "is not a valid id"
			continue
		}
		out[field] = &id
	}
	return out
}

func etag(version int64) string {
	return strconv.Quote(strconv.FormatInt(version, 10))
}

// ifMatchVersion reads the version from a required If-Match header. On
// failure it writes the response and returns false.
func ifMatchVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "" {
		writeProblem(w, http.StatusPreconditionRequired,
			"Send the resource's ETag in an If-Match header.", nil)
		return 0, false
	}
	unquoted, err := strconv.Unquote(strings.TrimPrefix(h, "W/"))
	if err == nil {
		if v, err := strconv.ParseInt(unquoted, 10, 64); err == nil && v > 0 {
			return v, true
		}
	}
	writeProblem(w, http.StatusBadRequest, fmt.Sprintf("If-Match %q is not an ETag of this API.", h), nil)
	return 0, false
}
