package recipes

import (
	"fmt"
	"strings"
	"testing"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

func TestListFilterNormalize(t *testing.T) {
	cases := []struct {
		name        string
		in          ListFilter
		wantLimit   uint64
		wantSortBy  string
		wantSortDir string
	}{
		{"defaults", ListFilter{}, DefaultLimit, "createdAt", "desc"},
		{"clamp over max", ListFilter{Limit: MaxLimit + 500}, MaxLimit, "createdAt", "desc"},
		{"unknown sort falls back", ListFilter{SortBy: "calories"}, DefaultLimit, "createdAt", "desc"},
		{"valid sort kept, asc kept", ListFilter{SortBy: "title", SortDir: "asc"}, DefaultLimit, "title", "asc"},
		{"bad dir → desc", ListFilter{SortBy: "title", SortDir: "sideways"}, DefaultLimit, "title", "desc"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.in
			f.Normalize()
			if f.Limit != c.wantLimit || f.SortBy != c.wantSortBy || f.SortDir != c.wantSortDir {
				t.Fatalf("got limit=%d sortBy=%s dir=%s", f.Limit, f.SortBy, f.SortDir)
			}
		})
	}
}

func TestListFilterOrderBy(t *testing.T) {
	f := ListFilter{SortBy: "title", SortDir: "asc"}
	if got := f.orderBy(); got != "title asc" {
		t.Fatalf("orderBy = %q", got)
	}
	// An unset SortBy defaults to the created_at column.
	if got := (ListFilter{}).orderBy(); got != "created_at " && !strings.HasPrefix(got, "created_at") {
		t.Fatalf("default orderBy = %q", got)
	}
}

// renderConditions renders a filter's WHERE clause to SQL + args for assertions.
func renderConditions(t *testing.T, f ListFilter, uid uuid.UUID) (string, []interface{}) {
	t.Helper()
	sql, args, err := sq.Select("id").From("recipes").
		Where(f.conditions(uid)).PlaceholderFormat(sq.Dollar).ToSql()
	if err != nil {
		t.Fatalf("ToSql: %v", err)
	}
	return sql, args
}

func TestListFilterConditions(t *testing.T) {
	uid := uuid.New()

	// Base filter: always scopes to the user and excludes soft-deleted rows.
	sql, args := renderConditions(t, ListFilter{}, uid)
	if !strings.Contains(sql, "user_id = $1") || !strings.Contains(sql, "deleted_at IS NULL") {
		t.Fatalf("base conditions missing scoping: %s", sql)
	}
	if len(args) != 1 || fmt.Sprintf("%v", args[0]) != uid.String() {
		t.Fatalf("base args = %v (want single %s)", args, uid)
	}

	// Rich filter exercises each branch.
	catID := uuid.New()
	tagID := uuid.New()
	utID := uuid.New()
	maxTotal := 45
	f := ListFilter{
		Statuses:     []string{StatusPublished},
		Difficulties: []string{DifficultyEasy, DifficultyMedium},
		PriceLevels:  []string{PriceLow},
		NutriScores:  []string{"A", "B"},
		CategoryIDs:  []uuid.UUID{catID},
		TagIDs:       []uuid.UUID{tagID},
		UtensilIDs:   []uuid.UUID{utID},
		MaxTotalTime: &maxTotal,
		Search:       "mousse",
	}
	sql, args = renderConditions(t, f, uid)
	for _, frag := range []string{
		"status IN",
		"difficulty IN",
		"price_level IN",
		"nutri_score IN",
		"ILIKE",
		"recipe_category_links",
		"recipe_tag_links",
		"recipe_utensil_links",
		"prep_time_minutes + cook_time_minutes + rest_time_minutes",
	} {
		if !strings.Contains(sql, frag) {
			t.Errorf("conditions SQL missing %q\nSQL: %s", frag, sql)
		}
	}
	// The search term must be passed as a bound %arg% (never inlined).
	found := false
	for _, a := range args {
		if a == "%mousse%" {
			found = true
		}
	}
	if !found {
		t.Errorf("search term not bound as parameter: %v", args)
	}
}
