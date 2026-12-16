package mongodb

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/EduardoPisoni/solosprint/apps/api/internal/board"
)

// Projects and items stored before custom fields existed have no fields
// key. They read as having none, and can be given some.
func TestCustomFieldsOnOldDocuments(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	svc := board.NewService(store, time.Now)

	p, err := svc.CreateProject(ctx, board.DevOwnerID, board.NewProject{Key: "LIFE", Name: "Goals"})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	item, err := svc.CreateItem(ctx, board.DevOwnerID, p.ID, board.NewItem{Level: 3, Title: "Old"})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	unset := bson.D{{Key: "$unset", Value: bson.D{{Key: "fields", Value: ""}}}}
	if _, err := store.projects().UpdateByID(ctx, p.ID, unset); err != nil {
		t.Fatalf("unset project fields: %v", err)
	}
	if _, err := store.items().UpdateByID(ctx, item.ID, unset); err != nil {
		t.Fatalf("unset item fields: %v", err)
	}

	got, err := svc.GetItem(ctx, board.DevOwnerID, p.ID, item.ID)
	if err != nil || got.Fields == nil || len(got.Fields) != 0 {
		t.Fatalf("GetItem = %+v, %v; want empty fields", got, err)
	}
	p, err = svc.UpdateProject(ctx, board.DevOwnerID, p.ID, p.Version, board.ProjectPatch{
		Fields: []board.FieldInput{{Name: "Note", Type: board.FieldText}},
	})
	if err != nil {
		t.Fatalf("UpdateProject: %v", err)
	}
	note := p.Fields[0].ID
	got, err = svc.UpdateItem(ctx, board.DevOwnerID, p.ID, item.ID, item.Version, board.ItemPatch{
		Fields: board.FieldValues{note: "x"},
	})
	if err != nil || got.Fields[note] != "x" {
		t.Fatalf("UpdateItem = %+v, %v; want the note set", got, err)
	}
}
