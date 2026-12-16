package mongodb

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/rank"
)

// Collection names (ADR-0003).
const (
	projectsCollection  = "projects"
	workItemsCollection = "work_items"
	sprintsCollection   = "sprints"
	historyCollection   = "history"
)

// rankIndex is the unique index on item ranks. Its name lets a duplicate
// key error on it be told from one on another index.
const rankIndex = "projectId_rank_unique"

// obsoleteItemIndexes were created by earlier versions, before items were
// ordered by rank. The rank indexes below replace them.
var obsoleteItemIndexes = []string{"projectId_1_parentId_1_number_1", "projectId_1_columnId_1"}

// Store implements board.Repository.
var _ board.Repository = (*Store)(nil)

func (s *Store) projects() *mongo.Collection { return s.db.Collection(projectsCollection) }
func (s *Store) items() *mongo.Collection    { return s.db.Collection(workItemsCollection) }
func (s *Store) sprints() *mongo.Collection  { return s.db.Collection(sprintsCollection) }
func (s *Store) history() *mongo.Collection  { return s.db.Collection(historyCollection) }

// EnsureIndexes creates the indexes the queries rely on, first giving a
// rank to items stored before ranks existed. It is idempotent and runs at
// startup.
func (s *Store) EnsureIndexes(ctx context.Context) error {
	if _, err := s.projects().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "ownerId", Value: 1}, {Key: "key", Value: 1}}, Options: options.Index().SetUnique(true)},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", projectsCollection, err)
	}

	if err := s.backfillRanks(ctx); err != nil {
		return fmt.Errorf("backfill ranks: %w", err)
	}
	for _, name := range obsoleteItemIndexes {
		if err := s.items().Indexes().DropOne(ctx, name); err != nil && !alreadyGone(err) {
			return fmt.Errorf("drop index %s: %w", name, err)
		}
	}

	if _, err := s.items().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "number", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "rank", Value: 1}}, Options: options.Index().SetUnique(true).SetName(rankIndex)},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "parentId", Value: 1}, {Key: "rank", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "ancestors", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "columnId", Value: 1}, {Key: "rank", Value: 1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "sprintId", Value: 1}, {Key: "columnId", Value: 1}, {Key: "rank", Value: 1}}},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", workItemsCollection, err)
	}

	if _, err := s.sprints().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "startDate", Value: 1}}},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", sprintsCollection, err)
	}

	if _, err := s.history().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "entity.id", Value: 1}, {Key: "_id", Value: -1}}},
		{Keys: bson.D{{Key: "projectId", Value: 1}, {Key: "_id", Value: -1}}},
	}); err != nil {
		return fmt.Errorf("create %s indexes: %w", historyCollection, err)
	}
	return nil
}

// alreadyGone reports whether dropping an index failed only because there
// was nothing to drop: no collection yet (code 26) or no such index (27).
func alreadyGone(err error) bool {
	var cmdErr mongo.CommandError
	return errors.As(err, &cmdErr) && (cmdErr.Code == 26 || cmdErr.Code == 27)
}

// backfillRanks gives items without a rank one after the project's last,
// in item number order, so data from before ranks keeps its order. The
// version is left alone: no client could have seen a rank to conflict
// with.
func (s *Store) backfillRanks(ctx context.Context) error {
	cur, err := s.items().Find(ctx,
		bson.D{{Key: "rank", Value: bson.D{{Key: "$exists", Value: false}}}},
		options.Find().
			SetSort(bson.D{{Key: "projectId", Value: 1}, {Key: "number", Value: 1}}).
			SetProjection(bson.D{{Key: "projectId", Value: 1}}),
	)
	if err != nil {
		return err
	}
	var missing []struct {
		ID        bson.ObjectID `bson:"_id"`
		ProjectID bson.ObjectID `bson:"projectId"`
	}
	if err := cur.All(ctx, &missing); err != nil {
		return err
	}

	last := map[bson.ObjectID]string{}
	for _, it := range missing {
		prev, ok := last[it.ProjectID]
		if !ok {
			if prev, err = s.LastRank(ctx, it.ProjectID); err != nil {
				return err
			}
		}
		r, err := rank.Between(prev, "")
		if err != nil {
			return err
		}
		if _, err := s.items().UpdateByID(ctx, it.ID, bson.D{{Key: "$set", Value: bson.D{{Key: "rank", Value: r}}}}); err != nil {
			return err
		}
		last[it.ProjectID] = r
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
			{Key: "rules", Value: p.Rules},
			{Key: "fields", Value: p.Fields},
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
	return rankError(err)
}

// rankError turns a duplicate key error on the rank index into
// board.ErrRankTaken.
func rankError(err error) error {
	if mongo.IsDuplicateKeyError(err) && strings.Contains(err.Error(), rankIndex) {
		return board.ErrRankTaken
	}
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

// ListItems returns a project's items matching f, ordered by rank.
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
	switch {
	case f.BacklogOnly:
		// Also matches items stored before sprints, which lack the field.
		filter = append(filter, bson.E{Key: "sprintId", Value: nil})
	case f.SprintID != nil:
		filter = append(filter, bson.E{Key: "sprintId", Value: *f.SprintID})
	}

	cur, err := s.items().Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "rank", Value: 1}}))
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
			{Key: "parentId", Value: item.ParentID},
			{Key: "ancestors", Value: item.Ancestors},
			{Key: "columnId", Value: item.ColumnID},
			{Key: "sprintId", Value: item.SprintID},
			{Key: "rank", Value: item.Rank},
			{Key: "estimate", Value: item.Estimate},
			{Key: "completedAt", Value: item.CompletedAt},
			{Key: "fields", Value: item.Fields},
			{Key: "version", Value: item.Version},
			{Key: "updatedAt", Value: item.UpdatedAt},
		}}},
	)
	if err != nil {
		return rankError(err)
	}
	if res.MatchedCount == 0 {
		return board.ErrVersionConflict
	}
	return nil
}

// MoveItem writes item like UpdateItem and, in the same transaction,
// gives every descendant the item's new path: item.Ancestors, the item,
// then the part of its path below the item.
func (s *Store) MoveItem(ctx context.Context, item *board.WorkItem, expectedVersion int64) error {
	prefix := item.Ancestors
	if prefix == nil {
		prefix = []bson.ObjectID{} // $concatArrays of null is null
	}
	return s.InTransaction(ctx, func(ctx context.Context) error {
		if err := s.UpdateItem(ctx, item, expectedVersion); err != nil {
			return err
		}
		pathBelow := bson.D{{Key: "$slice", Value: bson.A{
			"$ancestors",
			bson.D{{Key: "$indexOfArray", Value: bson.A{"$ancestors", item.ID}}},
			board.LevelCount,
		}}}
		_, err := s.items().UpdateMany(ctx,
			bson.D{{Key: "projectId", Value: item.ProjectID}, {Key: "ancestors", Value: item.ID}},
			mongo.Pipeline{{{Key: "$set", Value: bson.D{
				{Key: "ancestors", Value: bson.D{{Key: "$concatArrays", Value: bson.A{prefix, pathBelow}}}},
				{Key: "version", Value: bson.D{{Key: "$add", Value: bson.A{"$version", 1}}}},
				{Key: "updatedAt", Value: item.UpdatedAt},
			}}}},
		)
		return err
	})
}

// HasChildren reports whether any item of the project has id as parent.
func (s *Store) HasChildren(ctx context.Context, projectID, id bson.ObjectID) (bool, error) {
	n, err := s.items().CountDocuments(ctx,
		bson.D{{Key: "projectId", Value: projectID}, {Key: "parentId", Value: id}},
		options.Count().SetLimit(1),
	)
	return n > 0, err
}

// DeleteItem deletes the item if the stored version is still
// expectedVersion; with withSubtree, its descendants too, in one
// transaction.
func (s *Store) DeleteItem(ctx context.Context, projectID, id bson.ObjectID, expectedVersion int64, withSubtree bool) error {
	deleteItem := func(ctx context.Context) error {
		res, err := s.items().DeleteOne(ctx, bson.D{
			{Key: "_id", Value: id}, {Key: "projectId", Value: projectID}, {Key: "version", Value: expectedVersion},
		})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return board.ErrVersionConflict
		}
		return nil
	}
	if !withSubtree {
		return deleteItem(ctx)
	}
	return s.InTransaction(ctx, func(ctx context.Context) error {
		if err := deleteItem(ctx); err != nil {
			return err
		}
		_, err := s.items().DeleteMany(ctx, bson.D{{Key: "projectId", Value: projectID}, {Key: "ancestors", Value: id}})
		return err
	})
}

// InTransaction runs fn in a transaction, retried by the driver on
// transient errors. An error from fn aborts it and is returned as is.
// Called with the ctx of a running transaction, it runs fn in that one,
// so methods that need a transaction of their own can join the caller's.
func (s *Store) InTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if mongo.SessionFromContext(ctx) != nil {
		return fn(ctx)
	}
	sess, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(ctx context.Context) (any, error) {
		return nil, fn(ctx)
	})
	return err
}

// LastRank returns the highest rank in the project, or "" without items.
func (s *Store) LastRank(ctx context.Context, projectID bson.ObjectID) (string, error) {
	return s.findRank(ctx, bson.D{{Key: "projectId", Value: projectID}}, -1)
}

// RankAfter returns the lowest rank above r among the project's items
// other than exclude, or "".
func (s *Store) RankAfter(ctx context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error) {
	return s.findRank(ctx, bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "rank", Value: bson.D{{Key: "$gt", Value: r}}},
		{Key: "_id", Value: bson.D{{Key: "$ne", Value: exclude}}},
	}, 1)
}

// RankBefore returns the highest rank below r among the project's items
// other than exclude, or "".
func (s *Store) RankBefore(ctx context.Context, projectID bson.ObjectID, r string, exclude bson.ObjectID) (string, error) {
	return s.findRank(ctx, bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "rank", Value: bson.D{{Key: "$lt", Value: r}}},
		{Key: "_id", Value: bson.D{{Key: "$ne", Value: exclude}}},
	}, -1)
}

// findRank returns the rank of the first item matching filter in rank
// order (dir 1 ascending, -1 descending), or "" when none matches.
func (s *Store) findRank(ctx context.Context, filter bson.D, dir int) (string, error) {
	var out struct {
		Rank string `bson:"rank"`
	}
	err := s.items().FindOne(ctx, filter, options.FindOne().
		SetSort(bson.D{{Key: "rank", Value: dir}}).
		SetProjection(bson.D{{Key: "rank", Value: 1}}),
	).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", nil
	}
	return out.Rank, err
}

// CountItemsInColumns counts a project's items in any of the columns.
func (s *Store) CountItemsInColumns(ctx context.Context, projectID bson.ObjectID, columnIDs []bson.ObjectID) (int64, error) {
	return s.items().CountDocuments(ctx, bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "columnId", Value: bson.D{{Key: "$in", Value: columnIDs}}},
	})
}

// InsertSprint stores a new sprint.
func (s *Store) InsertSprint(ctx context.Context, sp *board.Sprint) error {
	_, err := s.sprints().InsertOne(ctx, sp)
	return err
}

// GetSprint returns a sprint of a project.
func (s *Store) GetSprint(ctx context.Context, projectID, id bson.ObjectID) (*board.Sprint, error) {
	var sp board.Sprint
	err := s.sprints().FindOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "projectId", Value: projectID}}).Decode(&sp)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, board.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &sp, nil
}

// ListSprints returns a project's sprints ordered by start date.
func (s *Store) ListSprints(ctx context.Context, projectID bson.ObjectID) ([]board.Sprint, error) {
	cur, err := s.sprints().Find(ctx,
		bson.D{{Key: "projectId", Value: projectID}},
		options.Find().SetSort(bson.D{{Key: "startDate", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	sprints := []board.Sprint{}
	if err := cur.All(ctx, &sprints); err != nil {
		return nil, err
	}
	return sprints, nil
}

// OverlappingSprint returns a sprint of the project other than exclude
// that shares a day with start..end, or nil. Dates are YYYY-MM-DD strings,
// which compare in date order.
func (s *Store) OverlappingSprint(ctx context.Context, projectID bson.ObjectID, start, end string, exclude bson.ObjectID) (*board.Sprint, error) {
	var sp board.Sprint
	err := s.sprints().FindOne(ctx, bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "_id", Value: bson.D{{Key: "$ne", Value: exclude}}},
		{Key: "startDate", Value: bson.D{{Key: "$lte", Value: end}}},
		{Key: "endDate", Value: bson.D{{Key: "$gte", Value: start}}},
	}, options.FindOne().SetSort(bson.D{{Key: "startDate", Value: 1}})).Decode(&sp)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sp, nil
}

// UpdateSprint writes the editable fields of sp if the stored version is
// still expectedVersion.
func (s *Store) UpdateSprint(ctx context.Context, sp *board.Sprint, expectedVersion int64) error {
	res, err := s.sprints().UpdateOne(ctx,
		bson.D{{Key: "_id", Value: sp.ID}, {Key: "projectId", Value: sp.ProjectID}, {Key: "version", Value: expectedVersion}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "name", Value: sp.Name},
			{Key: "goal", Value: sp.Goal},
			{Key: "startDate", Value: sp.StartDate},
			{Key: "endDate", Value: sp.EndDate},
			{Key: "version", Value: sp.Version},
			{Key: "updatedAt", Value: sp.UpdatedAt},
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

// DeleteSprint deletes the sprint if the stored version is still
// expectedVersion and, in the same transaction, moves its items back to
// the backlog. The items' versions go up, so a tab holding one of them
// cannot write the deleted sprint back with a stale edit.
func (s *Store) DeleteSprint(ctx context.Context, projectID, id bson.ObjectID, expectedVersion int64, now time.Time) error {
	return s.InTransaction(ctx, func(ctx context.Context) error {
		res, err := s.sprints().DeleteOne(ctx, bson.D{
			{Key: "_id", Value: id}, {Key: "projectId", Value: projectID}, {Key: "version", Value: expectedVersion},
		})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return board.ErrVersionConflict
		}
		_, err = s.items().UpdateMany(ctx,
			bson.D{{Key: "projectId", Value: projectID}, {Key: "sprintId", Value: id}},
			bson.D{
				{Key: "$set", Value: bson.D{{Key: "sprintId", Value: nil}, {Key: "updatedAt", Value: now}}},
				{Key: "$inc", Value: bson.D{{Key: "version", Value: 1}}},
			},
		)
		return err
	})
}

// InsertHistory appends history entries.
func (s *Store) InsertHistory(ctx context.Context, entries []board.HistoryEntry) error {
	_, err := s.history().InsertMany(ctx, entries)
	return err
}

// ListHistory returns a project's history entries matching f, newest
// first. Entry ids grow with time, so they order the log and page it.
func (s *Store) ListHistory(ctx context.Context, projectID bson.ObjectID, f board.HistoryFilter) ([]board.HistoryEntry, error) {
	filter := bson.D{{Key: "projectId", Value: projectID}}
	if f.EntityID != nil {
		filter = append(filter, bson.E{Key: "entity.id", Value: *f.EntityID})
	}
	if f.Before != nil {
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$lt", Value: *f.Before}}})
	}
	cur, err := s.history().Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).SetLimit(int64(f.Limit)),
	)
	if err != nil {
		return nil, err
	}
	entries := []board.HistoryEntry{}
	if err := cur.All(ctx, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// HistorySince returns a project's entries written at or after since,
// newest first. It ranges over entry ids, whose time is in whole seconds,
// so it serves from the { projectId, _id } index and may include entries
// from up to a second before since.
func (s *Store) HistorySince(ctx context.Context, projectID bson.ObjectID, since time.Time) ([]board.HistoryEntry, error) {
	filter := bson.D{
		{Key: "projectId", Value: projectID},
		{Key: "_id", Value: bson.D{{Key: "$gte", Value: lowestObjectIDAt(since)}}},
	}
	cur, err := s.history().Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}))
	if err != nil {
		return nil, err
	}
	entries := []board.HistoryEntry{}
	if err := cur.All(ctx, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// lowestObjectIDAt is the smallest id with t's second: the timestamp and
// zeros. bson.NewObjectIDFromTimestamp fills the rest like a new id, which
// would sort after ids made earlier in that second.
func lowestObjectIDAt(t time.Time) bson.ObjectID {
	var id bson.ObjectID
	binary.BigEndian.PutUint32(id[:4], uint32(t.Unix()))
	return id
}
