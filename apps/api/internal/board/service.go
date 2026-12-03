package board

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Repository is the storage the service needs. Implementations return
// ErrNotFound for missing documents, ErrKeyTaken for a duplicate project
// key and ErrVersionConflict when an update's expected version no longer
// matches.
type Repository interface {
	InsertProject(ctx context.Context, p *Project) error
	GetProject(ctx context.Context, ownerID, id bson.ObjectID) (*Project, error)
	ListProjects(ctx context.Context, ownerID bson.ObjectID) ([]Project, error)
	// UpdateProject writes name, levels, columns, version and updatedAt of
	// p, if the stored version is still expectedVersion. It never touches
	// itemCounter.
	UpdateProject(ctx context.Context, p *Project, expectedVersion int64) error
	// NextItemNumber atomically takes the next item number of a project.
	NextItemNumber(ctx context.Context, projectID bson.ObjectID) (int64, error)

	InsertItem(ctx context.Context, item *WorkItem) error
	GetItem(ctx context.Context, projectID, id bson.ObjectID) (*WorkItem, error)
	ListItems(ctx context.Context, projectID bson.ObjectID, f ItemFilter) ([]WorkItem, error)
	// UpdateItem writes the editable fields, version and timestamps of
	// item, if the stored version is still expectedVersion.
	UpdateItem(ctx context.Context, item *WorkItem, expectedVersion int64) error
	CountItemsInColumns(ctx context.Context, projectID bson.ObjectID, columnIDs []bson.ObjectID) (int64, error)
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
// defaults.
type NewProject struct {
	Key     string
	Name    string
	Levels  []string
	Columns []ColumnInput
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
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.InsertProject(ctx, p); err != nil {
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
// Columns, when set, is the full new list in board order.
type ProjectPatch struct {
	Name    *string
	Levels  []string
	Columns []ColumnInput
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
	if err := s.repo.UpdateProject(ctx, &updated, version); err != nil {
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
	Estimate    *float64
}

// CreateItem adds a work item to one of the owner's projects.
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

	ancestors := []bson.ObjectID{}
	if in.ParentID != nil && !fe.has("level") {
		parent, err := s.repo.GetItem(ctx, p.ID, *in.ParentID)
		switch {
		case errors.Is(err, ErrNotFound):
			fe.add("parentId", "is not an item of this project")
		case err != nil:
			return nil, err
		case parent.Level >= in.Level:
			fe.add("parentId", "must be at a higher level than the item")
		default:
			ancestors = append(slices.Clone(parent.Ancestors), parent.ID)
		}
	}
	if err := fe.err(); err != nil {
		return nil, err
	}

	number, err := s.repo.NextItemNumber(ctx, p.ID)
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
		Estimate:    in.Estimate,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if column.Category == CategoryDone {
		item.CompletedAt = &now
	}
	if err := s.repo.InsertItem(ctx, item); err != nil {
		return nil, err
	}
	item.Key = itemKey(p.Key, item.Number)
	return item, nil
}

// ItemFilter narrows ListItems. Zero values do not filter. RootsOnly and
// ParentID are exclusive; RootsOnly wins.
type ItemFilter struct {
	RootsOnly  bool
	ParentID   *bson.ObjectID
	AncestorID *bson.ObjectID
	Level      *int
}

// ListItems returns items of one of the owner's projects, ordered by
// number.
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
		items[i].Key = itemKey(p.Key, items[i].Number)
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
	item.Key = itemKey(p.Key, item.Number)
	return item, nil
}

// Nullable is a patch value that can also be cleared. Set false leaves the
// field as is; Set with a nil Value clears it.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// ItemPatch lists the item fields to change; nil leaves a field as is.
type ItemPatch struct {
	Title       *string
	Description *string
	ColumnID    *bson.ObjectID
	Estimate    Nullable[float64]
}

// UpdateItem applies patch if the item is still at version. Moving into a
// done column sets completedAt; moving out of one clears it.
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

	fe := fieldErrors{}
	updated := *item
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

	now := s.timestamp()
	if patch.ColumnID != nil {
		column, ok := p.Column(*patch.ColumnID)
		if !ok {
			fe.add("columnId", "is not a column of this project")
		}
		updated.ColumnID = column.ID
		switch {
		case column.Category != CategoryDone:
			updated.CompletedAt = nil
		case item.CompletedAt == nil:
			updated.CompletedAt = &now
		}
	}
	if err := fe.err(); err != nil {
		return nil, err
	}

	updated.Version = version + 1
	updated.UpdatedAt = now
	if err := s.repo.UpdateItem(ctx, &updated, version); err != nil {
		return nil, err
	}
	updated.Key = itemKey(p.Key, updated.Number)
	return &updated, nil
}
