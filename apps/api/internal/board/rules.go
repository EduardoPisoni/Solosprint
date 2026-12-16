package board

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// WIPMode is what the board does when a column is over its WIP limit.
type WIPMode string

// WIP modes.
const (
	// WIPWarn only shows a warning on the board.
	WIPWarn WIPMode = "warn"
	// WIPBlock refuses a move that would put a column over its limit.
	WIPBlock WIPMode = "block"
)

func (m WIPMode) valid() bool { return m == WIPWarn || m == WIPBlock }

// Rules are the built-in workflow rules of a project (ADR-0005). Each is
// off by default. Turning one on changes no item: it acts on the next
// write.
type Rules struct {
	WIPLimits WIPMode `bson:"wipLimits"`
	// ParentFollowsChildren moves a parent along with its children: to
	// in progress when one starts, to done when all are done, and back to
	// in progress when one leaves done.
	ParentFollowsChildren bool `bson:"parentFollowsChildren"`
	// EstimateBeforeStart keeps an item without an estimate out of in
	// progress and done columns.
	EstimateBeforeStart bool `bson:"estimateBeforeStart"`
}

// DefaultRules are the rules of a new project: every rule off.
var DefaultRules = Rules{WIPLimits: WIPWarn}

// WithDefaults fills in the values a project stored before rules existed
// lacks.
func (r Rules) WithDefaults() Rules {
	if r.WIPLimits == "" {
		r.WIPLimits = WIPWarn
	}
	return r
}

// RulesPatch lists the rules to change; nil leaves a rule as is.
type RulesPatch struct {
	WIPLimits             *WIPMode
	ParentFollowsChildren *bool
	EstimateBeforeStart   *bool
}

// applyRules returns base with patch applied. Invalid values are added to
// fe.
func applyRules(fe fieldErrors, base Rules, patch RulesPatch) Rules {
	out := base.WithDefaults()
	if patch.WIPLimits != nil {
		if !patch.WIPLimits.valid() {
			fe.add("rules.wipLimits", "must be one of warn, block")
		}
		out.WIPLimits = *patch.WIPLimits
	}
	if patch.ParentFollowsChildren != nil {
		out.ParentFollowsChildren = *patch.ParentFollowsChildren
	}
	if patch.EstimateBeforeStart != nil {
		out.EstimateBeforeStart = *patch.EstimateBeforeStart
	}
	return out
}

// Causes of history entries written by a rule rather than by the user.
const causeParentFollowsChildren = "rule:parentFollowsChildren"

// ErrWIPLimit is what a WIPLimitError matches with errors.Is.
var ErrWIPLimit = errors.New("the column is at its WIP limit")

// WIPLimitError means a move would put a column over its WIP limit while
// the project's wipLimits rule is block.
type WIPLimitError struct {
	Column Column
}

func (e *WIPLimitError) Error() string {
	return fmt.Sprintf("column %q is at its WIP limit of %d, and the project's wipLimits rule is block",
		e.Column.Name, *e.Column.WIPLimit)
}

// Is makes errors.Is(err, ErrWIPLimit) true for a WIPLimitError.
func (e *WIPLimitError) Is(target error) bool { return target == ErrWIPLimit }

// checkEstimate applies estimateBeforeStart to an item entering a column
// of category to.
func checkEstimate(fe fieldErrors, rules Rules, to Category, estimate *float64) {
	if rules.EstimateBeforeStart && estimate == nil && (to == CategoryInProgress || to == CategoryDone) {
		fe.add("estimate", "is required before the item enters an in progress or done column (rule estimateBeforeStart)")
	}
}

// checkWIPLimit refuses an item entering column when the project blocks
// on WIP limits and the column is full. It counts every item of the
// project in the column, at every level, in a sprint or not. Call it in
// the write's transaction, before the item is written.
//
// Two moves into the same column at the same moment write different
// documents, so neither transaction conflicts and both can pass: the
// column can end one over its limit. At personal scale that race needs
// two tabs dropping cards in the same instant, so it is accepted rather
// than serialized through a counter on the project.
func (s *Service) checkWIPLimit(ctx context.Context, p *Project, column Column) error {
	if p.Rules.WithDefaults().WIPLimits != WIPBlock || column.WIPLimit == nil {
		return nil
	}
	n, err := s.repo.CountItemsInColumns(ctx, p.ID, []bson.ObjectID{column.ID})
	if err != nil {
		return err
	}
	if n >= int64(*column.WIPLimit) {
		return &WIPLimitError{Column: column}
	}
	return nil
}

// followChildren applies parentFollowsChildren after a child of parentID
// changed category from one to another. "" stands for not being a child:
// from is "" for a child added to the parent (created or moved under it),
// to is "" for one taken away (deleted or moved elsewhere). A parent the
// rule moves is a changed child of its own parent in turn, up to the top
// of the hierarchy. Call it in the write's transaction, after the change
// is written, so the children read include it.
//
// Rule moves are never refused by other rules: a WIP limit or a missing
// estimate on the parent was not touched by the user.
func (s *Service) followChildren(ctx context.Context, rec *recorder, p *Project, parentID *bson.ObjectID, from, to Category, now time.Time) error {
	if !p.Rules.ParentFollowsChildren {
		return nil
	}
	for parentID != nil && from != to {
		parent, err := s.repo.GetItem(ctx, p.ID, *parentID)
		if err != nil {
			return err
		}
		parent.Fields = p.knownValues(parent.Fields)
		current := p.category(parent.ColumnID)
		target, err := s.parentTarget(ctx, p.ID, parent.ID, current, from, to)
		if err != nil {
			return err
		}
		if target == current {
			return nil
		}

		moved := *parent
		moved.ColumnID = p.firstColumn(target).ID
		moved.CompletedAt = nil
		if target == CategoryDone {
			moved.CompletedAt = &now
		}
		moved.Version = parent.Version + 1
		moved.UpdatedAt = now
		if err := s.repo.UpdateItem(ctx, &moved, parent.Version); err != nil {
			return err
		}
		rec.updatedBy(itemRef(&moved), itemChanges(parent, &moved), causeParentFollowsChildren)

		parentID, from, to = parent.ParentID, current, target
	}
	return nil
}

// parentTarget returns the category a parent in current moves to after
// one of its children went from one category to another, or current when
// it stays.
func (s *Service) parentTarget(ctx context.Context, projectID, parentID bson.ObjectID, current, from, to Category) (Category, error) {
	switch {
	// A child started: a parent not started yet starts too.
	case to == CategoryInProgress && current == CategoryTodo:
		return CategoryInProgress, nil
	// A done parent has open work again: a child left done, or an open
	// child was added. A child moving between todo and in progress
	// leaves it alone, so a parent the user closed by hand stays closed.
	case current == CategoryDone && (from == CategoryDone || from == "") && to != CategoryDone && to != "":
		return CategoryInProgress, nil
	// A child was finished, or an open child taken away: the parent is
	// done if every child it has left is.
	case current != CategoryDone && (to == CategoryDone || to == "" && from != CategoryDone):
		done, err := s.allChildrenDone(ctx, projectID, parentID)
		if err != nil || !done {
			return current, err
		}
		return CategoryDone, nil
	}
	return current, nil
}

// allChildrenDone reports whether the item has children and all of them
// are done.
func (s *Service) allChildrenDone(ctx context.Context, projectID, parentID bson.ObjectID) (bool, error) {
	children, err := s.repo.ListItems(ctx, projectID, ItemFilter{ParentID: &parentID})
	if err != nil || len(children) == 0 {
		return false, err
	}
	for _, c := range children {
		if c.CompletedAt == nil {
			return false, nil
		}
	}
	return true, nil
}
