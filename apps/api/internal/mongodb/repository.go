package mongodb

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Collection names (ADR-0003).
const (
	projectsCollection  = "projects"
	workItemsCollection = "work_items"
)

// Store implements board.Repository.
var _ board.Repository = (*Store)(nil)

func (s *Store) projects() *mongo.Collection { return s.db.Collection(projectsCollection) }
func (s *Store) items() *mongo.Collection    { return s.db.Collection(workItemsCollection) }

// EnsureIndexes creates the indexes the queries rely on. It is idempotent
// and runs at startup.
func (s *Store) EnsureIndexes(ctx context.Context) error {
	if _, err := s.projects().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "ownerId", Value: 1}, {Key: "key", Value: 1}}, Options: options.Index().SetUnique(true)},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", projectsCollection, err)
	}

	// Children are ordered by number until ranks arrive with drag and drop.
	if _, err := s.items().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "number", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "parentId", Value: 1}, {Key: "number", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "ancestors", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "columnId", Value: 1}}},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", workItemsCollection, err)
	}
	return nil
}

// InsertProject stores a new project.
func (s *Store) InsertProject(ctx context.Context, p *board.Project) error {
	_, err := s.projects().InsertOne(ctx, p)
	if mongo.IsDuplicateKeyError(err) {
		return board.ErrKeyTaken
	}
	return err
}

// GetProject returns a project of the owner.
func (s *Store) GetProject(ctx context.Context, ownerID, id bson.ObjectID) (*board.Project, error) {
	var p board.Project
	err := s.projects().FindOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "ownerId", Value: ownerID}}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, board.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ListProjects returns the owner's projects ordered by key.
func (s *Store) ListProjects(ctx context.Context, ownerID bson.ObjectID) ([]board.Project, error) {
	cur, err := s.projects().Find(ctx,
		bson.D{{Key: "ownerId", Value: ownerID}},
		options.Find().SetSort(bson.D{{Key: "key", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	projects := []board.Project{}
	if err := cur.All(ctx, &projects); err != nil {
		return nil, err
	}
	return projects, nil
}

// UpdateProject writes the editable fields of p if the stored version is
// still expectedVersion. itemCounter is left alone, so item creation and
// project edits never overwrite each other.
func (s *Store) UpdateProject(ctx context.Context, p *board.Project, expectedVersion int64) error {
	res, err := s.projects().UpdateOne(ctx,
		bson.D{{Key: "_id", Value: p.ID}, {Key: "ownerId", Value: p.OwnerID}, {Key: "version", Value: expectedVersion}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "name", Value: p.Name},
			{Key: "levels", Value: p.Levels},
			{Key: "columns", Value: p.Columns},
			{Key: "version", Value: p.Version},
			{Key: "updatedAt", Value: p.UpdatedAt},
		}}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return board.ErrVersionConflict
	}
	return nil
}

// NextItemNumber increments and returns the project's item counter.
func (s *Store) NextItemNumber(ctx context.Context, projectID bson.ObjectID) (int64, error) {
	var out struct {
		ItemCounter int64 `bson:"itemCounter"`
	}
	err := s.projects().FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: projectID}},
		bson.D{{Key: "$inc", Value: bson.D{{Key: "itemCounter", Value: 1}}}},
		options.FindOneAndUpdate().
			SetReturnDocument(options.After).
			SetProjection(bson.D{{Key: "itemCounter", Value: 1}}),
	).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, board.ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return out.ItemCounter, nil
}

// InsertItem stores a new work item.
func (s *Store) InsertItem(ctx context.Context, item *board.WorkItem) error {
	_, err := s.items().InsertOne(ctx, item)
	return err
}

// GetItem returns an item of a project.
func (s *Store) GetItem(ctx context.Context, projectID, id bson.ObjectID) (*board.WorkItem, error) {
	var item board.WorkItem
	err := s.items().FindOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "projectId", Value: projectID}}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, board.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// ListItems returns a project's items matching f, ordered by number.
func (s *Store) ListItems(ctx context.Context, projectID bson.ObjectID, f board.ItemFilter) ([]board.WorkItem, error) {
	filter := bson.D{{Key: "projectId", Value: projectID}}
	switch {
	case f.RootsOnly:
		filter = append(filter, bson.E{Key: "parentId", Value: nil})
	case f.ParentID != nil:
		filter = append(filter, bson.E{Key: "parentId", Value: *f.ParentID})
	}
	if f.AncestorID != nil {
		filter = append(filter, bson.E{Key: "ancestors", Value: *f.AncestorID})
	}
	if f.Level != nil {
		filter = append(filter, bson.E{Key: "level", Value: *f.Level})
	}

	cur, err := s.items().Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "number", Value: 1}}))
	if err != nil {
		return nil, err
	}
	items := []board.WorkItem{}
	if err := cur.All(ctx, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// UpdateItem writes the editable fields of item if the stored version is
// still expectedVersion.
func (s *Store) UpdateItem(ctx context.Context, item *board.WorkItem, expectedVersion int64) error {
	res, err := s.items().UpdateOne(ctx,
		bson.D{{Key: "_id", Value: item.ID}, {Key: "projectId", Value: item.ProjectID}, {Key: "version", Value: expectedVersion}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "title", Value: item.Title},
			{Key: "description", Value: item.Description},
			{Key: "columnId", Value: item.ColumnID},
			{Key: "estimate", Value: item.Estimate},
			{Key: "completedAt", Value: item.CompletedAt},
			{Key: "version", Value: item.Version},
			{Key: "updatedAt", Value: item.UpdatedAt},
		}}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return board.ErrVersionConflict
	}
	return nil
}

// CountItemsInColumns counts a project's items in any of the columns.
func (s *Store) CountItemsInColumns(ctx context.Context, projectID bson.ObjectID, columnIDs []bson.ObjectID) (int64, error) {
	return s.items().CountDocuments(ctx, bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "columnId", Value: bson.D{{Key: "$in", Value: columnIDs}}},
	})
}
