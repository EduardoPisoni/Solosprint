package mongodb

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
	"github.com/EduardoPisoni/solosprint/apps/api/internal/realtime"
)

// Server error codes meaning a change stream cannot resume from its token.
const (
	codeChangeStreamFatal       = 280
	codeChangeStreamHistoryLost = 286
)

var _ realtime.Source = (*Store)(nil)

// WatchHistory opens a change stream of history entries as they are
// inserted, after resumeAfter or, when it is nil, from now. Entries come
// without changes and snapshot: clients only need to know what changed.
func (s *Store) WatchHistory(ctx context.Context, resumeAfter bson.Raw) (realtime.Stream, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{{Key: "operationType", Value: "insert"}}}},
		{{Key: "$project", Value: bson.D{
			{Key: "fullDocument.changes", Value: 0},
			{Key: "fullDocument.snapshot", Value: 0},
		}}},
	}
	opts := options.ChangeStream()
	if resumeAfter != nil {
		opts.SetResumeAfter(resumeAfter)
	}
	cs, err := s.history().Watch(ctx, pipeline, opts)
	if err != nil {
		var se mongo.ServerError
		if errors.As(err, &se) && (se.HasErrorCode(codeChangeStreamHistoryLost) || se.HasErrorCode(codeChangeStreamFatal)) {
			return nil, fmt.Errorf("%w: %w", realtime.ErrHistoryLost, err)
		}
		return nil, err
	}
	return historyStream{cs}, nil
}

type historyStream struct {
	*mongo.ChangeStream
}

func (h historyStream) Entry() (*board.HistoryEntry, error) {
	var event struct {
		FullDocument board.HistoryEntry `bson:"fullDocument"`
	}
	if err := h.Decode(&event); err != nil {
		return nil, err
	}
	return &event.FullDocument, nil
}
