// Package board is the domain of Solosprint boards: projects with their
// level labels and status columns, and the work items on them. It owns the
// rules from ADR-0003 and reaches storage only through Repository.
//
// Types carry bson tags and use bson.ObjectID as their id type. Keeping a
// second set of storage structs would only copy these field by field.
package board

import (
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// LevelCount is the fixed depth of the work item hierarchy. Only the level
// names are configurable per project.
const LevelCount = 4

// DevOwnerID owns every project until accounts exist (ADR-0003).
var DevOwnerID = mustObjectID("000000000000000000000001")

// DefaultLevels are the level names of a project created without its own.
var DefaultLevels = []string{"Epic", "Feature", "PBI", "Task"}

// Category is what a status column means to reports and workflow rules.
type Category string

// Column categories.
const (
	CategoryTodo       Category = "todo"
	CategoryInProgress Category = "in_progress"
	CategoryDone       Category = "done"
)

// Categories lists every category, in board order.
var Categories = []Category{CategoryTodo, CategoryInProgress, CategoryDone}

func (c Category) valid() bool {
	switch c {
	case CategoryTodo, CategoryInProgress, CategoryDone:
		return true
	}
	return false
}

// Column is a status column of a project's board.
type Column struct {
	ID       bson.ObjectID `bson:"id"`
	Name     string        `bson:"name"`
	Category Category      `bson:"category"`
	WIPLimit *int          `bson:"wipLimit,omitempty"`
}

// Project is a board: its level names, its columns and its items.
type Project struct {
	ID      bson.ObjectID `bson:"_id"`
	OwnerID bson.ObjectID `bson:"ownerId"`
	Key     string        `bson:"key"`
	Name    string        `bson:"name"`
	Levels  []string      `bson:"levels"`
	Columns []Column      `bson:"columns"`
	// Rules are the project's workflow rules (ADR-0005). Projects stored
	// before rules existed decode with zero values; WithDefaults fills
	// them in.
	Rules Rules `bson:"rules"`
	// Fields are the custom fields of the project's items (ADR-0005), in
	// the order forms show them. Nil for projects stored before fields
	// existed.
	Fields      []Field   `bson:"fields"`
	ItemCounter int64     `bson:"itemCounter"`
	Version     int64     `bson:"version"`
	CreatedAt   time.Time `bson:"createdAt"`
	UpdatedAt   time.Time `bson:"updatedAt"`
}

// Column returns the project's column with the given id.
func (p *Project) Column(id bson.ObjectID) (Column, bool) {
	for _, c := range p.Columns {
		if c.ID == id {
			return c, true
		}
	}
	return Column{}, false
}

// category returns the category of the column with the given id, or ""
// when the project has no such column.
func (p *Project) category(columnID bson.ObjectID) Category {
	c, _ := p.Column(columnID)
	return c.Category
}

// firstColumn returns the leftmost column of a category. Validation
// guarantees every project has one of each.
func (p *Project) firstColumn(cat Category) Column {
	for _, c := range p.Columns {
		if c.Category == cat {
			return c
		}
	}
	return Column{}
}

// WorkItem is an item at any level of the hierarchy.
type WorkItem struct {
	ID          bson.ObjectID   `bson:"_id"`
	ProjectID   bson.ObjectID   `bson:"projectId"`
	Number      int64           `bson:"number"`
	Level       int             `bson:"level"`
	Title       string          `bson:"title"`
	Description string          `bson:"description"`
	ParentID    *bson.ObjectID  `bson:"parentId"`
	Ancestors   []bson.ObjectID `bson:"ancestors"`
	ColumnID    bson.ObjectID   `bson:"columnId"`
	// SprintID is the sprint the item is planned into; nil keeps it in
	// the backlog.
	SprintID *bson.ObjectID `bson:"sprintId"`
	// Rank orders items in every list: backlog, children, board columns.
	// It is a fractional key (package rank), unique within a project.
	Rank        string     `bson:"rank"`
	Estimate    *float64   `bson:"estimate"`
	Version     int64      `bson:"version"`
	CreatedAt   time.Time  `bson:"createdAt"`
	UpdatedAt   time.Time  `bson:"updatedAt"`
	CompletedAt *time.Time `bson:"completedAt"`
	// Fields are the custom field values. Stored ones can name fields or
	// options deleted since; Project.knownValues leaves those out.
	Fields FieldValues `bson:"fields"`

	// Key is the readable id, such as LIFE-42. It is derived from the
	// project key and the number, not stored.
	Key string `bson:"-"`
}

// Sprint is a time box of a project. Whether it is planned, active or
// finished follows from its dates, so no state is stored (ADR-0003).
type Sprint struct {
	ID        bson.ObjectID `bson:"_id"`
	ProjectID bson.ObjectID `bson:"projectId"`
	Name      string        `bson:"name"`
	Goal      string        `bson:"goal"`
	// StartDate and EndDate are calendar dates, YYYY-MM-DD, both
	// included. As strings in that format they compare in date order.
	StartDate string    `bson:"startDate"`
	EndDate   string    `bson:"endDate"`
	Version   int64     `bson:"version"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

func itemKey(projectKey string, number int64) string {
	return fmt.Sprintf("%s-%d", projectKey, number)
}

func mustObjectID(hex string) bson.ObjectID {
	id, err := bson.ObjectIDFromHex(hex)
	if err != nil {
		panic(err)
	}
	return id
}
