package board

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/rank"
)

// Repository is the storage the service needs. Implementations return
// ErrNotFound for missing documents, ErrKeyTaken for a duplicate project
// key, ErrRankTaken when an item write would give two items of a project
// the same rank, and ErrVersionConflict when an update's expected version
// no longer matches.
type Repository interface {
	InsertProject(ctx context.Context, p *Project) error
	GetProject(ctx context.Context, ownerID, id bson.ObjectID) (*Project, error)
	ListProjects(ctx context.Context, ownerID bson.ObjectID) ([]Project, error)
	// UpdateProject writes name, levels, columns, rules, fields, version
	// and updatedAt of p, if the stored version is still expectedVersion.
	// It never touches itemCounter.
	UpdateProject(ctx context.Context, p *Project, expectedVersion int64) error
	// NextItemNumber atomically takes the next item number of a project.
	NextItemNumber(ctx context.Context, projectID bson.ObjectID) (int64, error)

	InsertItem(ctx context.Context, item *WorkItem) error
	GetItem(ctx context.Context, projectID, id bson.ObjectID) (*WorkItem, error)
	// ListItems returns the project's items matching f, ordered by rank.
	ListItems(ctx context.Context, projectID bson.ObjectID, f ItemFilter) ([]WorkItem, error)
	// UpdateItem writes the editable and custom fields, parent, ancestors, rank,
	// version and timestamps of item, if the stored version is still
	// expectedVersion.
	UpdateItem(ctx context.Context, item *WorkItem, expectedVersion int64) error
	// MoveItem is UpdateItem for an item whose parent changed: in the
	// same transaction it rewrites the ancestors of every descendant to
	// start with item.Ancestors, and bumps their versions.
	MoveItem(ctx context.Context, item *WorkItem, expectedVersion int64) error
	// HasChildren reports whether any item has id as its parent.
	HasChildren(ctx context.Context, projectID, id bson.ObjectID) (bool, error)
	// DeleteItem deletes the item if the stored version is still
	// expectedVersion, and with withSubtree all its descendants in the
	// same transaction.
	DeleteItem(ctx context.Context, projectID, id bson.ObjectID, expectedVersion int64, withSubtree bool) error
	// LastRank returns the highest rank in the project, or "" when it has
	// no items.
	LastRank(ctx context.Context, projectID bson.ObjectID) (string, error)
	// RankAfter returns the lowest rank above r, and RankBefore the
	// highest rank below r, among the project's items other than exclude.
	// Both return "" when there is none.
	RankAfter(ctx context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error)
	RankBefore(ctx context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error)
	CountItemsInColumns(ctx context.Context, projectID bson.ObjectID, columnIDs []bson.ObjectID) (int64, error)

	InsertSprint(ctx context.Context, sp *Sprint) error
	GetSprint(ctx context.Context, projectID, id bson.ObjectID) (*Sprint, error)
	// ListSprints returns the project's sprints ordered by start date.
	ListSprints(ctx context.Context, projectID bson.ObjectID) ([]Sprint, error)
	// OverlappingSprint returns a sprint of the project other than
	// exclude that shares a day with start..end (both included), or nil.
	OverlappingSprint(ctx context.Context, projectID bson.ObjectID, start, end string, exclude bson.ObjectID) (*Sprint, error)
	// UpdateSprint writes name, goal, dates, version and updatedAt of sp,
	// if the stored version is still expectedVersion.
	UpdateSprint(ctx context.Context, sp *Sprint, expectedVersion int64) error
	// DeleteSprint deletes the sprint if the stored version is still
	// expectedVersion and, in the same transaction, moves its items back
	// to the backlog, bumping their versions and setting updatedAt to now.
	DeleteSprint(ctx context.Context, projectID, id bson.ObjectID, expectedVersion int64, now time.Time) error

	// InTransaction runs fn in a transaction: repository calls made with
	// the ctx fn receives commit together or not at all. fn may run more
	// than once on transient errors. Methods that use a transaction of
	// their own join the caller's.
	InTransaction(ctx context.Context, fn func(ctx context.Context) error) error
	// InsertHistory appends history entries.
	InsertHistory(ctx context.Context, entries []HistoryEntry) error
	// ListHistory returns the project's entries matching f, newest first,
	// at most f.Limit of them.
	ListHistory(ctx context.Context, projectID bson.ObjectID, f HistoryFilter) ([]HistoryEntry, error)
	// HistorySince returns every entry of the project written at or after
	// since, newest first. It may also return a few entries from up to a
	// second before since.
	HistorySince(ctx context.Context, projectID bson.ObjectID, since time.Time) ([]HistoryEntry, error)
}

// Service applies the board rules on top of a Repository.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService returns a Service. now supplies the current time; pass
// time.Now outside tests.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// timestamp returns the current time at the precision MongoDB stores, so
// a value returned to the caller equals the value read back later.
func (s *Service) timestamp() time.Time {
	return s.now().UTC().Truncate(time.Millisecond)
}

// NewProject is the input for CreateProject. Nil Levels or Columns take the
// defaults; rules left out of Rules are off.
type NewProject struct {
	Key     string
	Name    string
	Levels  []string
	Columns []ColumnInput
	Rules   RulesPatch
	Fields  []FieldInput
}

// CreateProject creates a project owned by ownerID.
func (s *Service) CreateProject(ctx context.Context, ownerID bson.ObjectID, in NewProject) (*Project, error) {
	fe := fieldErrors{}
	key := validateKey(fe, in.Key)
	name := validateText(fe, "name", in.Name, maxProjectName, true)

	levels := slices.Clone(DefaultLevels)
	if in.Levels != nil {
		levels = validateLevels(fe, in.Levels)
	}
	columns := defaultColumns()
	if in.Columns != nil {
		columns = buildColumns(fe, in.Columns, nil)
	}
	rules := applyRules(fe, DefaultRules, in.Rules)
	fields := buildFields(fe, in.Fields, nil)
	if err := fe.err(); err != nil {
		return nil, err
	}

	now := s.timestamp()
	p := &Project{
		ID:        bson.NewObjectID(),
		OwnerID:   ownerID,
		Key:       key,
		Name:      name,
		Levels:    levels,
		Columns:   columns,
		Rules:     rules,
		Fields:    fields,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	err := s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
		if err := s.repo.InsertProject(ctx, p); err != nil {
			return err
		}
		return rec.created(projectRef(p), p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ListProjects returns the owner's projects, ordered by key.
func (s *Service) ListProjects(ctx context.Context, ownerID bson.ObjectID) ([]Project, error) {
	return s.repo.ListProjects(ctx, ownerID)
}

// GetProject returns one of the owner's projects.
func (s *Service) GetProject(ctx context.Context, ownerID, id bson.ObjectID) (*Project, error) {
	return s.repo.GetProject(ctx, ownerID, id)
}

// ProjectPatch lists the fields to change; nil leaves a field as is.
// Columns, when set, is the full new list in board order. Rules changes
// only the rules it sets. Fields, when set, is the full new list; values
// of a field or option it leaves out stay on the items, hidden.
type ProjectPatch struct {
	Name    *string
	Levels  []string
	Columns []ColumnInput
	Rules   RulesPatch
	Fields  []FieldInput
}

// UpdateProject applies patch if the project is still at version.
func (s *Service) UpdateProject(ctx context.Context, ownerID, id bson.ObjectID, version int64, patch ProjectPatch) (*Project, error) {
	p, err := s.repo.GetProject(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if p.Version != version {
		return nil, ErrVersionConflict
	}
	// A project stored before rules existed gets its defaults here, so
	// the history entry records only the rules the patch changes.
	p.Rules = p.Rules.WithDefaults()
	if p.Fields == nil {
		p.Fields = []Field{}
	}

	fe := fieldErrors{}
	updated := *p
	if patch.Name != nil {
		updated.Name = validateText(fe, "name", *patch.Name, maxProjectName, true)
	}
	if patch.Levels != nil {
		updated.Levels = validateLevels(fe, patch.Levels)
	}
	if patch.Columns != nil {
		updated.Columns = buildColumns(fe, patch.Columns, p.Columns)
	}
	updated.Rules = applyRules(fe, p.Rules, patch.Rules)
	if patch.Fields != nil {
		updated.Fields = buildFields(fe, patch.Fields, p.Fields)
	}
	if err := fe.err(); err != nil {
		return nil, err
	}

	if patch.Columns != nil {
		if ids := columnsThatMustBeEmpty(p.Columns, updated.Columns); len(ids) > 0 {
			n, err := s.repo.CountItemsInColumns(ctx, p.ID, ids)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, ErrColumnInUse
			}
		}
	}

	updated.Version = version + 1
	updated.UpdatedAt = s.timestamp()
	err = s.record(ctx, ownerID, p.ID, updated.UpdatedAt, func(ctx context.Context, rec *recorder) error {
		if err := s.repo.UpdateProject(ctx, &updated, version); err != nil {
			return err
		}
		rec.updated(projectRef(&updated), projectChanges(p, &updated))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// NewItem is the input for CreateItem. A nil ColumnID puts the item in the
// project's first todo column.
type NewItem struct {
	Level       int
	Title       string
	Description string
	ParentID    *bson.ObjectID
	ColumnID    *bson.ObjectID
	SprintID    *bson.ObjectID
	Estimate    *float64
	// Fields are custom field values, as in ItemPatch.
	Fields FieldValues
}

// CreateItem adds a work item to one of the owner's projects. The
// project's workflow rules apply as to an item entering its column.
func (s *Service) CreateItem(ctx context.Context, ownerID, projectID bson.ObjectID, in NewItem) (*WorkItem, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}

	fe := fieldErrors{}
	if in.Level < 0 || in.Level >= LevelCount {
		fe.add("level", fmt.Sprintf("is required and must be between 0 and %d", LevelCount-1))
	}
	title := validateText(fe, "title", in.Title, maxTitle, true)
	description := validateText(fe, "description", in.Description, maxDescription, false)
	validateEstimate(fe, in.Estimate)

	column := p.firstColumn(CategoryTodo)
	if in.ColumnID != nil {
		c, ok := p.Column(*in.ColumnID)
		if !ok {
			fe.add("columnId", "is not a column of this project")
		}
		column = c
	}
	checkEstimate(fe, p.Rules, column.Category, in.Estimate)

	if in.SprintID != nil {
		if err := s.sprintOfProject(ctx, fe, p.ID, *in.SprintID); err != nil {
			return nil, err
		}
	}

	ancestors := []bson.ObjectID{}
	var values FieldValues
	if !fe.has("level") {
		values = p.mergeValues(fe, in.Level, nil, in.Fields)
		ancestors, err = s.ancestorsUnder(ctx, fe, p.ID, in.Level, in.ParentID, nil)
		if err != nil {
			return nil, err
		}
	}
	if err := fe.err(); err != nil {
		return nil, err
	}

	number, err := s.repo.NextItemNumber(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	// New items go to the end of every list.
	lastRank, err := s.repo.LastRank(ctx, p.ID)
	if err != nil {
		return nil, err
	}

	now := s.timestamp()
	item := &WorkItem{
		ID:          bson.NewObjectID(),
		ProjectID:   p.ID,
		Number:      number,
		Level:       in.Level,
		Title:       title,
		Description: description,
		ParentID:    in.ParentID,
		Ancestors:   ancestors,
		ColumnID:    column.ID,
		SprintID:    in.SprintID,
		Estimate:    in.Estimate,
		Fields:      values,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if column.Category == CategoryDone {
		item.CompletedAt = &now
	}
	err = withRank(lastRank, "", func(r string) error {
		item.Rank = r
		return s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
			if err := s.checkWIPLimit(ctx, p, column); err != nil {
				return err
			}
			if err := s.repo.InsertItem(ctx, item); err != nil {
				return err
			}
			if err := rec.created(itemRef(item), item); err != nil {
				return err
			}
			return s.followChildren(ctx, rec, p, item.ParentID, "", column.Category, now)
		})
	})
	if err != nil {
		return nil, err
	}
	item.Key = itemKey(p.Key, item.Number)
	return item, nil
}

// ItemFilter narrows ListItems. Zero values do not filter. RootsOnly and
// ParentID are exclusive; RootsOnly wins. So are BacklogOnly (items in no
// sprint) and SprintID; BacklogOnly wins.
type ItemFilter struct {
	RootsOnly   bool
	ParentID    *bson.ObjectID
	AncestorID  *bson.ObjectID
	Level       *int
	BacklogOnly bool
	SprintID    *bson.ObjectID
}

// ListItems returns items of one of the owner's projects, ordered by
// rank.
func (s *Service) ListItems(ctx context.Context, ownerID, projectID bson.ObjectID, f ItemFilter) ([]WorkItem, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	items, err := s.repo.ListItems(ctx, p.ID, f)
	if err != nil {
		return nil, err
	}
	for i := range items {
		p.present(&items[i])
	}
	return items, nil
}

// GetItem returns one item of one of the owner's projects.
func (s *Service) GetItem(ctx context.Context, ownerID, projectID, id bson.ObjectID) (*WorkItem, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.GetItem(ctx, p.ID, id)
	if err != nil {
		return nil, err
	}
	p.present(item)
	return item, nil
}

// Nullable is a patch value that can also be cleared. Set false leaves the
// field as is; Set with a nil Value clears it.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// Position places an item between two neighbours in a list the caller
// shows, such as a board column or a parent's children. Either neighbour
// may be nil, for the start or the end of that list, but not both.
type Position struct {
	AfterID  *bson.ObjectID
	BeforeID *bson.ObjectID
}

// ItemPatch lists the item fields to change; nil leaves a field as is.
// ParentID set with a nil Value makes the item a root; SprintID set with
// a nil Value moves it back to the backlog.
type ItemPatch struct {
	Title       *string
	Description *string
	ParentID    Nullable[bson.ObjectID]
	ColumnID    *bson.ObjectID
	SprintID    Nullable[bson.ObjectID]
	Estimate    Nullable[float64]
	Position    *Position
	// Fields is a merge patch of the custom field values: a value sets a
	// field, nil unsets it, fields left out stay as they are. The value
	// of a select is the option id as a hex string.
	Fields FieldValues
}

// UpdateItem applies patch if the item is still at version. Moving into a
// done column sets completedAt; moving out of one clears it. A position
// gives the item a new rank and can come with a column change, so a card
// dropped on another column is one write. A new parent moves the item
// with its whole subtree. The project's workflow rules can refuse the
// change or move the item's ancestors in the same transaction (rules.go).
func (s *Service) UpdateItem(ctx context.Context, ownerID, projectID, id bson.ObjectID, version int64, patch ItemPatch) (*WorkItem, error) {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return nil, err
	}
	item, err := s.repo.GetItem(ctx, p.ID, id)
	if err != nil {
		return nil, err
	}
	if item.Version != version {
		return nil, ErrVersionConflict
	}
	// Values of deleted fields are dropped by this write. The user did not
	// change them, so they are gone from both sides of the diff.
	item.Fields = p.knownValues(item.Fields)

	fe := fieldErrors{}
	updated := *item
	updated.Fields = p.mergeValues(fe, item.Level, item.Fields, patch.Fields)
	if patch.Title != nil {
		updated.Title = validateText(fe, "title", *patch.Title, maxTitle, true)
	}
	if patch.Description != nil {
		updated.Description = validateText(fe, "description", *patch.Description, maxDescription, false)
	}
	if patch.Estimate.Set {
		validateEstimate(fe, patch.Estimate.Value)
		updated.Estimate = patch.Estimate.Value
	}
	if patch.SprintID.Set {
		if id := patch.SprintID.Value; id != nil && !sameID(item.SprintID, id) {
			if err := s.sprintOfProject(ctx, fe, p.ID, *id); err != nil {
				return nil, err
			}
		}
		updated.SprintID = patch.SprintID.Value
	}
	reparent := patch.ParentID.Set && !sameID(item.ParentID, patch.ParentID.Value)
	if reparent {
		ancestors, err := s.ancestorsUnder(ctx, fe, p.ID, item.Level, patch.ParentID.Value, &item.ID)
		if err != nil {
			return nil, err
		}
		updated.ParentID = patch.ParentID.Value
		updated.Ancestors = ancestors
	}

	now := s.timestamp()
	// newColumn is set when the item enters another column, which the
	// workflow rules check.
	var newColumn *Column
	if patch.ColumnID != nil {
		column, ok := p.Column(*patch.ColumnID)
		if !ok {
			fe.add("columnId", "is not a column of this project")
		}
		if ok && column.ID != item.ColumnID {
			newColumn = &column
			checkEstimate(fe, p.Rules, column.Category, updated.Estimate)
		}
		updated.ColumnID = column.ID
		switch {
		case column.Category != CategoryDone:
			updated.CompletedAt = nil
		case item.CompletedAt == nil:
			updated.CompletedAt = &now
		}
	}

	var lower, upper string
	var posErr error
	if patch.Position != nil {
		lower, upper, posErr = s.rankBounds(ctx, fe, p.ID, item.ID, *patch.Position)
		if posErr != nil && !errors.Is(posErr, ErrPositionStale) {
			return nil, posErr
		}
	}
	if err := fe.err(); err != nil {
		return nil, err
	}
	if posErr != nil {
		return nil, posErr
	}

	updated.Version = version + 1
	updated.UpdatedAt = now
	write := func(r string) error {
		updated.Rank = r
		return s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
			if newColumn != nil {
				if err := s.checkWIPLimit(ctx, p, *newColumn); err != nil {
					return err
				}
			}
			var err error
			if reparent {
				err = s.repo.MoveItem(ctx, &updated, version)
			} else {
				err = s.repo.UpdateItem(ctx, &updated, version)
			}
			if err != nil {
				return err
			}
			// Descendants of a moved item only get a new ancestors path,
			// which follows from parentId, so they get no entry.
			rec.updated(itemRef(&updated), itemChanges(item, &updated))

			from, to := p.category(item.ColumnID), p.category(updated.ColumnID)
			if !reparent {
				return s.followChildren(ctx, rec, p, item.ParentID, from, to, now)
			}
			if err := s.followChildren(ctx, rec, p, item.ParentID, from, "", now); err != nil {
				return err
			}
			return s.followChildren(ctx, rec, p, updated.ParentID, "", to, now)
		})
	}
	if patch.Position != nil {
		err = withRank(lower, upper, write)
	} else {
		err = write(item.Rank)
	}
	if err != nil {
		return nil, err
	}
	updated.Key = itemKey(p.Key, updated.Number)
	return &updated, nil
}

// DeleteItem deletes an item if it is still at version. An item with
// children is deleted only with withSubtree, which deletes all its
// descendants too.
func (s *Service) DeleteItem(ctx context.Context, ownerID, projectID, id bson.ObjectID, version int64, withSubtree bool) error {
	p, err := s.repo.GetProject(ctx, ownerID, projectID)
	if err != nil {
		return err
	}
	item, err := s.repo.GetItem(ctx, p.ID, id)
	if err != nil {
		return err
	}
	if item.Version != version {
		return ErrVersionConflict
	}
	item.Fields = p.knownValues(item.Fields) // for the snapshot
	if !withSubtree {
		has, err := s.repo.HasChildren(ctx, p.ID, item.ID)
		if err != nil {
			return err
		}
		if has {
			return ErrHasChildren
		}
	}
	now := s.timestamp()
	return s.record(ctx, ownerID, p.ID, now, func(ctx context.Context, rec *recorder) error {
		// Read in the transaction, so the entries match what is deleted.
		var descendants []WorkItem
		if withSubtree {
			var err error
			if descendants, err = s.repo.ListItems(ctx, p.ID, ItemFilter{AncestorID: &item.ID}); err != nil {
				return err
			}
		}
		if err := s.repo.DeleteItem(ctx, p.ID, item.ID, version, withSubtree); err != nil {
			return err
		}
		if err := rec.deleted(itemRef(item), item); err != nil {
			return err
		}
		for i := range descendants {
			descendants[i].Fields = p.knownValues(descendants[i].Fields)
			if err := rec.deleted(itemRef(&descendants[i]), &descendants[i]); err != nil {
				return err
			}
		}
		return s.followChildren(ctx, rec, p, item.ParentID, p.category(item.ColumnID), "", now)
	})
}

// ancestorsUnder returns the ancestors of an item at level placed under
// parentID: none for a nil parentID. self is the item when it already
// exists, so it cannot go under itself or its own subtree. Invalid
// parents are added to fe.
func (s *Service) ancestorsUnder(ctx context.Context, fe fieldErrors, projectID bson.ObjectID, level int, parentID, self *bson.ObjectID) ([]bson.ObjectID, error) {
	if parentID == nil {
		return []bson.ObjectID{}, nil
	}
	parent, err := s.repo.GetItem(ctx, projectID, *parentID)
	switch {
	case errors.Is(err, ErrNotFound):
		fe.add("parentId", "is not an item of this project")
	case err != nil:
		return nil, err
	case self != nil && (parent.ID == *self || slices.Contains(parent.Ancestors, *self)):
		fe.add("parentId", "cannot be the item itself or one of its descendants")
	case parent.Level >= level:
		fe.add("parentId", "must be at a higher level than the item")
	default:
		return append(slices.Clone(parent.Ancestors), parent.ID), nil
	}
	return nil, nil
}

func sameID(a, b *bson.ObjectID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// rankBounds returns the ranks that the new rank of item itemID must lie
// strictly between ("" for an open end). Invalid neighbours are added to
// fe; neighbours out of order give ErrPositionStale.
//
// Ranks are global to the project, so with one neighbour the other bound
// is the adjacent rank in the whole project. It lies outside the caller's
// list or is its next item, so the result is right for any list.
func (s *Service) rankBounds(ctx context.Context, fe fieldErrors, projectID, itemID bson.ObjectID, pos Position) (lower, upper string, err error) {
	if pos.AfterID == nil && pos.BeforeID == nil {
		fe.add("position", "needs afterId, beforeId or both")
		return "", "", nil
	}
	neighbour := func(field string, id *bson.ObjectID) (*WorkItem, error) {
		if id == nil {
			return nil, nil
		}
		if *id == itemID {
			fe.add(field, "cannot be the item itself")
			return nil, nil
		}
		n, err := s.repo.GetItem(ctx, projectID, *id)
		if errors.Is(err, ErrNotFound) {
			fe.add(field, "is not an item of this project")
			return nil, nil
		}
		return n, err
	}
	after, err := neighbour("position.afterId", pos.AfterID)
	if err != nil {
		return "", "", err
	}
	before, err := neighbour("position.beforeId", pos.BeforeID)
	if err != nil {
		return "", "", err
	}
	if fe.has("position.afterId") || fe.has("position.beforeId") {
		return "", "", nil
	}

	switch {
	case after != nil && before != nil:
		if after.Rank >= before.Rank {
			return "", "", ErrPositionStale
		}
		return after.Rank, before.Rank, nil
	case after != nil:
		upper, err := s.repo.RankAfter(ctx, projectID, after.Rank, itemID)
		return after.Rank, upper, err
	default:
		lower, err := s.repo.RankBefore(ctx, projectID, before.Rank, itemID)
		return lower, before.Rank, err
	}
}

// maxRankAttempts bounds the retries when concurrent writes pick the same
// rank.
const maxRankAttempts = 5

// withRank makes a rank between lower and upper ("" for an open end) and
// calls write with it. If another item took that rank first, it tries
// again with a rank between the taken one and upper.
func withRank(lower, upper string, write func(r string) error) error {
	for range maxRankAttempts {
		r, err := rank.Between(lower, upper)
		if err != nil {
			return fmt.Errorf("rank between %q and %q: %w", lower, upper, err)
		}
		err = write(r)
		if !errors.Is(err, ErrRankTaken) {
			return err
		}
		lower = r
	}
	return fmt.Errorf("no free rank after %d attempts: %w", maxRankAttempts, ErrRankTaken)
}
