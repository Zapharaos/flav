package recipes

import "testing"

func TestLibraryFilterNormalize(t *testing.T) {
	// Empty → defaults: full page, sort by name ascending.
	var f LibraryFilter
	f.Normalize()
	if f.Limit != MaxLimit || f.SortBy != "name" || f.SortDir != "asc" {
		t.Fatalf("defaults wrong: %+v", f)
	}

	// Sorting by usage defaults to descending (most-used first).
	f = LibraryFilter{SortBy: "usage"}
	f.Normalize()
	if f.SortDir != "desc" {
		t.Errorf("usage sort should default to desc, got %q", f.SortDir)
	}

	// Over-max limit is clamped; unknown sort field falls back to name.
	f = LibraryFilter{Limit: MaxLimit + 500, SortBy: "bogus", SortDir: "sideways"}
	f.Normalize()
	if f.Limit != MaxLimit || f.SortBy != "name" || f.SortDir != "asc" {
		t.Errorf("clamp/fallback wrong: %+v", f)
	}
}

func TestLibraryFilterOrderBy(t *testing.T) {
	cases := map[string]struct {
		by, dir, want string
	}{
		"name":    {"name", "asc", "lower(name) asc"},
		"usage":   {"usage", "desc", "usage_count desc"},
		"created": {"created", "asc", "created_at asc"},
	}
	for name, c := range cases {
		f := LibraryFilter{SortBy: c.by, SortDir: c.dir}
		if got := f.orderBy(); got != c.want {
			t.Errorf("%s: orderBy = %q, want %q", name, got, c.want)
		}
	}
}
