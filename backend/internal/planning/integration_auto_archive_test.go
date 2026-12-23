package planning

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestAutoArchive checks what the janitor closes, and above all what it must leave open.
func TestAutoArchive(t *testing.T) {
	_, db, user := newTestRepo(t)
	old := time.Now().Add(-10 * 24 * time.Hour)
	recent := time.Now().Add(-time.Hour)

	list := func(updated time.Time, checked ...bool) uuid.UUID {
		id := uuid.New()
		db.MustExec(`INSERT INTO shopping_lists (id, user_id, name, updated_at) VALUES ($1, $2, $3, $4)`, id, user, id.String(), updated)
		for i, c := range checked {
			db.MustExec(`INSERT INTO shopping_list_items (id, shopping_list_id, name, checked, position, updated_at)
			             VALUES ($1, $2, 'x', $3, $4, $5)`, uuid.New(), id, c, i, updated)
		}
		return id
	}
	type meal struct {
		at     *time.Time
		cooked bool
	}
	plan := func(updated time.Time, meals ...meal) uuid.UUID {
		id := uuid.New()
		db.MustExec(`INSERT INTO meal_plans (id, user_id, name, updated_at) VALUES ($1, $2, $3, $4)`, id, user, id.String(), updated)
		for _, m := range meals {
			db.MustExec(`INSERT INTO meal_plan_entries (id, meal_plan_id, label, cooked, scheduled_at, updated_at)
			             VALUES ($1, $2, 'x', $3, $4, $5)`, uuid.New(), id, m.cooked, m.at, updated)
		}
		return id
	}
	future := time.Now().Add(48 * time.Hour)

	cases := []struct {
		what, table string
		id          uuid.UUID
		archived    bool
	}{
		{"list all checked", "shopping_lists", list(old, true, true), true},
		{"list with an item left", "shopping_lists", list(old, true, false), false},
		{"list just finished", "shopping_lists", list(recent, true), false},
		{"empty list", "shopping_lists", list(old), false},
		{"plan with past meals", "meal_plans", plan(old, meal{at: &old}, meal{cooked: true}), true},
		{"plan with a meal to come", "meal_plans", plan(old, meal{at: &old}, meal{at: &future}), false},
		{"plan with a meal to date", "meal_plans", plan(old, meal{at: &old}, meal{}), false},
		{"plan changed recently", "meal_plans", plan(recent, meal{at: &old}), false},
		{"empty plan", "meal_plans", plan(old), false},
	}
	db.MustExec(ArchiveDoneShoppingListsSQL)
	db.MustExec(ArchivePastMealPlansSQL)
	for _, c := range cases {
		var got bool
		if err := db.Get(&got, `SELECT archived_at IS NOT NULL FROM `+c.table+` WHERE id = $1`, c.id); err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		if got != c.archived {
			t.Errorf("%s: archived = %v, want %v", c.what, got, c.archived)
		}
	}
}
