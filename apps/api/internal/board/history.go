package board

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// History limits for ListHistory.
const (
	DefaultHistoryLimit = 50
	MaxHistoryLimit     = 200
)

// EntityKind names what a history entry is about.
type EntityKind string

// Entity kinds.
const (
	KindProject EntityKind = "project"
	KindItem    EntityKind = "item"
	KindSprint  EntityKind = "sprint"
)

// Verbs of history actions. An action is "<kind>.<verb>", e.g. item.updated.
const (
	verbCreated = "created"
	verbUpdated = "updated"
	verbDeleted = "deleted"
)

// EntityRef identifies the document a history entry is about, at the
// version the change left it in (for a delete, its last version).
type EntityRef struct {
	Kind EntityKind    `bson:"kind"`
	ID   bson.ObjectID `bson:"id"`
	// Number is the item number; zero for other kinds.
	Number  int64 `bson:"number,omitempty"`
	Version int64 `bson:"version"`

	// Key is the item's readable id, such as LIFE-42. It is derived from
	// the project key, not stored.
	Key string `bson:"-"`
}

// FieldChange is one field an update changed. Unset values (no parent, no
// sprint, no estimate) are nil.
type FieldChange struct {
	Field string `bson:"field"`
	From  any    `bson:"from"`
	To    any    `bson:"to"`
}

// HistoryEntry records one change to one document (ADR-0004). Entries
// written by one request share an ActionID.
type HistoryEntry struct {
	ID        bson.ObjectID `bson:"_id"`
	OwnerID   bson.ObjectID `bson:"ownerId"`
	ProjectID bson.ObjectID `bson:"projectId"`
	ActionID  bson.ObjectID `bson:"actionId"`
	At        time.Time     `bson:"at"`
	ActorID   bson.ObjectID `bson:"actorId"`
	Action    string        `bson:"action"`
	Entity    EntityRef     `bson:"entity"`
	// Changes lists the changed fields of an update; empty otherwise.
	Changes []FieldChange `bson:"changes"`
	// Snapshot is the whole document of a create or delete; nil for an
	// update, and then not stored (the driver cannot encode an empty Raw).
	Snapshot bson.Raw `bson:"snapshot,omitempty"`
	// Cause names the workflow rule that made the change, such as
	// "rule:parentFollowsChildren"; empty for a change the user made
	// directly (ADR-0005).
	Cause string `bson:"cause,omitempty"`
}

// DecodeSnapshot returns the entry's document as a *Project, *WorkItem or
// *Sprint, or nil when the entry has none.
func (e *HistoryEntry) DecodeSnapshot() (any, error) {
	if len(e.Snapshot) == 0 {
		return nil, nil
	}
	var doc any
	switch e.Entity.Kind {
	case KindProject:
		doc = &Project{}
	case KindItem:
		doc = &WorkItem{Key: e.Entity.Key}
	case KindSprint:
		doc = &Sprint{}
	default:
		return nil, fmt.Errorf("history entry %s: unknown kind %q", e.ID.Hex(), e.Entity.Kind)
	}
	if err := bson.Unmarshal(e.Snapshot, doc); err != nil {
		return nil, fmt.Errorf("history entry %s: decode snapshot: %w", e.ID.Hex(), err)
	}
	return doc, nil
}

// HistoryFilter narrows ListHistory. Entries come newest first.
type HistoryFilter struct {
	// EntityID keeps the entries of one project, item or sprint.
	EntityID *bson.ObjectID
	// Before keeps entries older than this entry id, for the next page.
	Before *bson.ObjectID
	// Limit is the page size, 1 to MaxHistoryLimit; 0 means
	// DefaultHistoryLimit.
	Limit int
}

// ListHistory returns history entries of one of the owner's projects,
// newest first.
func (s *Service) ListHistory(ctx context.Context, ownerID, projectID bson.ObjectID, f HistoryFilter) ([]HistoryEntry, error) {
	if f.Limit == 0 {
		f.Limit = DefaultHistoryLimit
	}
	if f.Limit < 1 || f.Limit > MaxHistoryLimit {
		return nil, &ValidationError{Fields: map[string]string{
			"limit": fmt.Sprintf("must be between 1 and %d", MaxHistoryLimit),
		}}
	}
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.ListHistory(ctx, p.ID, f)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		if e := &entries[i]; e.Entity.Kind == KindItem {
			e.Entity.Key = itemKey(p.Key, e.Entity.Number)
		}
	}
	return entries, nil
}

// ReportData is what reports replay (ADR-0005): a project's items as they
// are now, and its history since some time, newest first.
type ReportData struct {
	Project *Project
	Items   []WorkItem
	History []HistoryEntry
}

// ReportData reads the items of one of the owner's projects and its
// history since the given time. Both are read in one transaction, so no
// write falls between them: every change the items show has its entry,
// and every entry's change is in the items.
func (s *Service) ReportData(ctx context.Context, ownerID, projectID bson.ObjectID, since time.Time) (*ReportData, error) {
	var data *ReportData
	err := s.repo.InTransaction(ctx, func(ctx context.Context) error {
		p, err := s.repo.GetProject(ctx, ownerID, projectID)
		if err != nil {
			return err
		}
		items, err := s.repo.ListItems(ctx, p.ID, ItemFilter{})
		if err != nil {
			return err
		}
		entries, err := s.repo.HistorySince(ctx, p.ID, since)
		if err != nil {
			return err
		}
		data = &ReportData{Project: p, Items: items, History: entries}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range data.Items {
		data.Items[i].Key = itemKey(data.Project.Key, data.Items[i].Number)
	}
	for i := range data.History {
		if e := &data.History[i]; e.Entity.Kind == KindItem {
			e.Entity.Key = itemKey(data.Project.Key, e.Entity.Number)
		}
	}
	return data, nil
}

// recorder collects the history entries of one request.
type recorder struct {
	ownerID   bson.ObjectID
	projectID bson.ObjectID
	actionID  bson.ObjectID
	at        time.Time
	entries   []HistoryEntry
}

func (r *recorder) add(ref EntityRef, verb string, changes []FieldChange, doc any, cause string) error {
	var snapshot bson.Raw
	if doc != nil {
		raw, err := bson.Marshal(doc)
		if err != nil {
			return fmt.Errorf("history snapshot of %s %s: %w", ref.Kind, ref.ID.Hex(), err)
		}
		snapshot = raw
	}
	if changes == nil {
		changes = []FieldChange{}
	}
	r.entries = append(r.entries, HistoryEntry{
		ID:        bson.NewObjectID(),
		OwnerID:   r.ownerID,
		ProjectID: r.projectID,
		ActionID:  r.actionID,
		At:        r.at,
		// The owner is the only user until accounts exist (ADR-0004).
		ActorID:  r.ownerID,
		Action:   string(ref.Kind) + "." + verb,
		Entity:   ref,
		Changes:  changes,
		Snapshot: snapshot,
		Cause:    cause,
	})
	return nil
}

func (r *recorder) created(ref EntityRef, doc any) error {
	return r.add(ref, verbCreated, nil, doc, "")
}
func (r *recorder) deleted(ref EntityRef, doc any) error {
	return r.add(ref, verbDeleted, nil, doc, "")
}
func (r *recorder) updated(ref EntityRef, changes []FieldChange) { r.updatedBy(ref, changes, "") }

// updatedBy records an update a workflow rule made, under the same
// action as the change that caused it.
func (r *recorder) updatedBy(ref EntityRef, changes []FieldChange, cause string) {
	_ = r.add(ref, verbUpdated, changes, nil, cause) // no snapshot, so no error
}

// record runs write and stores the history entries it records, in one
// transaction, so a change and its history are saved together or not at
// all. at is the time of the change. write may run more than once when
// the transaction is retried; each run starts with no entries.
func (s *Service) record(ctx context.Context, ownerID, projectID bson.ObjectID, at time.Time, write func(ctx context.Context, rec *recorder) error) error {
	return s.repo.InTransaction(ctx, func(ctx context.Context) error {
		rec := &recorder{ownerID: ownerID, projectID: projectID, actionID: bson.NewObjectID(), at: at}
		if err := write(ctx, rec); err != nil {
			return err
		}
		if len(rec.entries) == 0 {
			return nil
		}
		return s.repo.InsertHistory(ctx, rec.entries)
	})
}

func projectRef(p *Project) EntityRef {
	return EntityRef{Kind: KindProject, ID: p.ID, Version: p.Version}
}

func itemRef(it *WorkItem) EntityRef {
	return EntityRef{Kind: KindItem, ID: it.ID, Number: it.Number, Version: it.Version}
}

func sprintRef(sp *Sprint) EntityRef {
	return EntityRef{Kind: KindSprint, ID: sp.ID, Version: sp.Version}
}

// The diffs list the fields a user controls (ADR-0004). Bookkeeping fields
// (version, timestamps, ancestors, itemCounter) are left out; completedAt
// is kept because reports need it.

func projectChanges(a, b *Project) []FieldChange {
	var c changes
	diff(&c, "name", a.Name, b.Name)
	if !slices.Equal(a.Levels, b.Levels) {
		addChange(&c, "levels", a.Levels, b.Levels)
	}
	if !slices.EqualFunc(a.Columns, b.Columns, columnsEqual) {
		addChange(&c, "columns", a.Columns, b.Columns)
	}
	diff(&c, "rules", a.Rules, b.Rules)
	if !slices.EqualFunc(a.Fields, b.Fields, fieldsEqual) {
		addChange(&c, "fields", a.Fields, b.Fields)
	}
	return c
}

func columnsEqual(a, b Column) bool {
	return a.ID == b.ID && a.Name == b.Name && a.Category == b.Category && equalPtr(a.WIPLimit, b.WIPLimit)
}

func itemChanges(a, b *WorkItem) []FieldChange {
	var c changes
	diff(&c, "title", a.Title, b.Title)
	diff(&c, "description", a.Description, b.Description)
	diffPtr(&c, "parentId", a.ParentID, b.ParentID)
	diff(&c, "columnId", a.ColumnID, b.ColumnID)
	diffPtr(&c, "sprintId", a.SprintID, b.SprintID)
	diff(&c, "rank", a.Rank, b.Rank)
	diffPtr(&c, "estimate", a.Estimate, b.Estimate)
	diffTime(&c, "completedAt", a.CompletedAt, b.CompletedAt)
	diffValues(&c, a.Fields, b.Fields)
	return c
}

func sprintChanges(a, b *Sprint) []FieldChange {
	var c changes
	diff(&c, "name", a.Name, b.Name)
	diff(&c, "goal", a.Goal, b.Goal)
	diff(&c, "startDate", a.StartDate, b.StartDate)
	diff(&c, "endDate", a.EndDate, b.EndDate)
	return c
}

type changes = []FieldChange

func addChange(c *changes, field string, from, to any) {
	*c = append(*c, FieldChange{Field: field, From: from, To: to})
}

func diff[T comparable](c *changes, field string, from, to T) {
	if from != to {
		addChange(c, field, from, to)
	}
}

// diffPtr compares optional values; nil stands for "not set".
func diffPtr[T comparable](c *changes, field string, from, to *T) {
	if !equalPtr(from, to) {
		addChange(c, field, deref(from), deref(to))
	}
}

func diffTime(c *changes, field string, from, to *time.Time) {
	same := from == nil && to == nil || from != nil && to != nil && from.Equal(*to)
	if !same {
		addChange(c, field, deref(from), deref(to))
	}
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// deref returns *p, or an untyped nil for a nil p, so a missing value is
// stored as null.
func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
