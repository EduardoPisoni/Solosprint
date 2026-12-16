package httpapi

import (
	"bytes"
	"encoding/json"
	"strconv"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// JSON shapes of the API. They mirror api-spec/openapi.yaml.

type columnJSON struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Category board.Category `json:"category"`
	WIPLimit *int           `json:"wipLimit,omitempty"`
}

type rulesJSON struct {
	WIPLimits             board.WIPMode `json:"wipLimits"`
	ParentFollowsChildren bool          `json:"parentFollowsChildren"`
	EstimateBeforeStart   bool          `json:"estimateBeforeStart"`
}

func toRulesJSON(r board.Rules) rulesJSON {
	r = r.WithDefaults()
	return rulesJSON{
		WIPLimits:             r.WIPLimits,
		ParentFollowsChildren: r.ParentFollowsChildren,
		EstimateBeforeStart:   r.EstimateBeforeStart,
	}
}

// rulesInputJSON sets the rules it names and leaves the others as they
// are.
type rulesInputJSON struct {
	WIPLimits             *board.WIPMode `json:"wipLimits"`
	ParentFollowsChildren *bool          `json:"parentFollowsChildren"`
	EstimateBeforeStart   *bool          `json:"estimateBeforeStart"`
}

func (r *rulesInputJSON) patch() board.RulesPatch {
	if r == nil {
		return board.RulesPatch{}
	}
	return board.RulesPatch{
		WIPLimits:             r.WIPLimits,
		ParentFollowsChildren: r.ParentFollowsChildren,
		EstimateBeforeStart:   r.EstimateBeforeStart,
	}
}

type fieldJSON struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Type    board.FieldType   `json:"type"`
	Levels  []int             `json:"levels,omitempty"`
	Options []fieldOptionJSON `json:"options,omitempty"`
}

type fieldOptionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func toFieldsJSON(fields []board.Field) []fieldJSON {
	out := make([]fieldJSON, len(fields))
	for i, f := range fields {
		out[i] = fieldJSON{ID: f.ID.Hex(), Name: f.Name, Type: f.Type, Levels: f.Levels}
		for _, o := range f.Options {
			out[i].Options = append(out[i].Options, fieldOptionJSON{ID: o.ID.Hex(), Name: o.Name})
		}
	}
	return out
}

type projectJSON struct {
	ID        string       `json:"id"`
	Key       string       `json:"key"`
	Name      string       `json:"name"`
	Levels    []string     `json:"levels"`
	Columns   []columnJSON `json:"columns"`
	Rules     rulesJSON    `json:"rules"`
	Fields    []fieldJSON  `json:"fields"`
	Version   int64        `json:"version"`
	CreatedAt time.Time    `json:"createdAt"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

func toProjectJSON(p *board.Project) projectJSON {
	cols := make([]columnJSON, len(p.Columns))
	for i, c := range p.Columns {
		cols[i] = columnJSON{ID: c.ID.Hex(), Name: c.Name, Category: c.Category, WIPLimit: c.WIPLimit}
	}
	return projectJSON{
		ID:        p.ID.Hex(),
		Key:       p.Key,
		Name:      p.Name,
		Levels:    p.Levels,
		Columns:   cols,
		Rules:     toRulesJSON(p.Rules),
		Fields:    toFieldsJSON(p.Fields),
		Version:   p.Version,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

type itemJSON struct {
	ID          string     `json:"id"`
	ProjectID   string     `json:"projectId"`
	Key         string     `json:"key"`
	Number      int64      `json:"number"`
	Level       int        `json:"level"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	ParentID    *string    `json:"parentId"`
	Ancestors   []string   `json:"ancestors"`
	ColumnID    string     `json:"columnId"`
	SprintID    *string    `json:"sprintId"`
	Rank        string     `json:"rank"`
	Estimate    *float64   `json:"estimate"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	CompletedAt *time.Time `json:"completedAt"`
	// Fields holds the custom field values by field id.
	Fields map[string]any `json:"fields"`
}

func toItemJSON(it *board.WorkItem) itemJSON {
	ancestors := make([]string, len(it.Ancestors))
	for i, a := range it.Ancestors {
		ancestors[i] = a.Hex()
	}
	var parentID *string
	if it.ParentID != nil {
		s := it.ParentID.Hex()
		parentID = &s
	}
	var sprintID *string
	if it.SprintID != nil {
		s := it.SprintID.Hex()
		sprintID = &s
	}
	values := make(map[string]any, len(it.Fields))
	for id, v := range it.Fields {
		values[id.Hex()] = jsonValue(v)
	}
	return itemJSON{
		ID:          it.ID.Hex(),
		ProjectID:   it.ProjectID.Hex(),
		Key:         it.Key,
		Number:      it.Number,
		Level:       it.Level,
		Title:       it.Title,
		Description: it.Description,
		ParentID:    parentID,
		Ancestors:   ancestors,
		ColumnID:    it.ColumnID.Hex(),
		SprintID:    sprintID,
		Rank:        it.Rank,
		Estimate:    it.Estimate,
		Version:     it.Version,
		CreatedAt:   it.CreatedAt,
		UpdatedAt:   it.UpdatedAt,
		CompletedAt: it.CompletedAt,
		Fields:      values,
	}
}

type columnInputJSON struct {
	ID       *string        `json:"id"`
	Name     string         `json:"name"`
	Category board.Category `json:"category"`
	WIPLimit *int           `json:"wipLimit"`
}

// toColumnInputs converts request columns, collecting bad ids in fields.
// A nil input stays nil, meaning "not sent".
func toColumnInputs(fields map[string]string, in []columnInputJSON) []board.ColumnInput {
	if in == nil {
		return nil
	}
	out := make([]board.ColumnInput, len(in))
	for i, c := range in {
		out[i] = board.ColumnInput{Name: c.Name, Category: c.Category, WIPLimit: c.WIPLimit}
		if c.ID != nil {
			id, err := bson.ObjectIDFromHex(*c.ID)
			if err != nil {
				fields["columns["+strconv.Itoa(i)+"].id"] = "is not a valid id"
				continue
			}
			out[i].ID = &id
		}
	}
	return out
}

type fieldInputJSON struct {
	ID      *string                `json:"id"`
	Name    string                 `json:"name"`
	Type    board.FieldType        `json:"type"`
	Levels  []int                  `json:"levels"`
	Options []fieldOptionInputJSON `json:"options"`
}

type fieldOptionInputJSON struct {
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

// toFieldInputs converts request custom fields like toColumnInputs.
func toFieldInputs(fields map[string]string, in []fieldInputJSON) []board.FieldInput {
	if in == nil {
		return nil
	}
	out := make([]board.FieldInput, len(in))
	for i, f := range in {
		path := "fields[" + strconv.Itoa(i) + "]"
		ids := parseIDs(fields, map[string]*string{path + ".id": f.ID})
		out[i] = board.FieldInput{ID: ids[path+".id"], Name: f.Name, Type: f.Type, Levels: f.Levels}
		for j, o := range f.Options {
			key := path + ".options[" + strconv.Itoa(j) + "].id"
			ids := parseIDs(fields, map[string]*string{key: o.ID})
			out[i].Options = append(out[i].Options, board.FieldOptionInput{ID: ids[key], Name: o.Name})
		}
	}
	return out
}

// toFieldValues converts the custom field values of an item request,
// collecting keys that are not ids in fields. Values are checked by the
// service.
func toFieldValues(fields map[string]string, in map[string]any) board.FieldValues {
	out := make(board.FieldValues, len(in))
	for key, v := range in {
		id, err := bson.ObjectIDFromHex(key)
		if err != nil {
			fields["fields."+key] = "is not a field of this project"
			continue
		}
		out[id] = v
	}
	return out
}

type createProjectRequest struct {
	Key     string            `json:"key"`
	Name    string            `json:"name"`
	Levels  []string          `json:"levels"`
	Columns []columnInputJSON `json:"columns"`
	Rules   *rulesInputJSON   `json:"rules"`
	Fields  []fieldInputJSON  `json:"fields"`
}

type updateProjectRequest struct {
	Name    *string           `json:"name"`
	Levels  []string          `json:"levels"`
	Columns []columnInputJSON `json:"columns"`
	Rules   *rulesInputJSON   `json:"rules"`
	Fields  []fieldInputJSON  `json:"fields"`
}

type createItemRequest struct {
	Level       *int           `json:"level"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	ParentID    *string        `json:"parentId"`
	ColumnID    *string        `json:"columnId"`
	SprintID    *string        `json:"sprintId"`
	Estimate    *float64       `json:"estimate"`
	Fields      map[string]any `json:"fields"`
}

type updateItemRequest struct {
	Title       *string           `json:"title"`
	Description *string           `json:"description"`
	ParentID    nullable[string]  `json:"parentId"`
	ColumnID    *string           `json:"columnId"`
	SprintID    nullable[string]  `json:"sprintId"`
	Estimate    nullable[float64] `json:"estimate"`
	Position    *positionJSON     `json:"position"`
	Fields      map[string]any    `json:"fields"`
}

type positionJSON struct {
	AfterID  *string `json:"afterId"`
	BeforeID *string `json:"beforeId"`
}

// nullable tells an absent field (Set false) from an explicit null (Set
// true, Value nil).
type nullable[T any] struct {
	Set   bool
	Value *T
}

func (n *nullable[T]) UnmarshalJSON(data []byte) error {
	n.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

type sprintJSON struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"projectId"`
	Name      string    `json:"name"`
	Goal      string    `json:"goal"`
	StartDate string    `json:"startDate"`
	EndDate   string    `json:"endDate"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toSprintJSON(sp *board.Sprint) sprintJSON {
	return sprintJSON{
		ID:        sp.ID.Hex(),
		ProjectID: sp.ProjectID.Hex(),
		Name:      sp.Name,
		Goal:      sp.Goal,
		StartDate: sp.StartDate,
		EndDate:   sp.EndDate,
		Version:   sp.Version,
		CreatedAt: sp.CreatedAt,
		UpdatedAt: sp.UpdatedAt,
	}
}

type createSprintRequest struct {
	Name      string `json:"name"`
	Goal      string `json:"goal"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

type updateSprintRequest struct {
	Name      *string `json:"name"`
	Goal      *string `json:"goal"`
	StartDate *string `json:"startDate"`
	EndDate   *string `json:"endDate"`
}
