package recipes

import (
	"regexp"
	"sort"
	"testing"
)

var quotedLiteral = regexp.MustCompile(`'([^']*)'`)

// TestCourseDietVocabularyMatchesDB guards against drift between the Go canonical
// vocabularies (recipes.Courses / recipes.Diets — the single source of truth) and
// the database CHECK constraints that mirror them. It reads the live constraint
// definitions and compares the allowed value sets. Skips without FLAV_TEST_DB_DSN.
func TestCourseDietVocabularyMatchesDB(t *testing.T) {
	repo, _ := newTestRepo(t)

	check := func(constraint string, want []string) {
		t.Helper()
		var def string
		if err := repo.conn.QueryRow(
			`SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, constraint,
		).Scan(&def); err != nil {
			t.Fatalf("load constraint %s: %v", constraint, err)
		}
		got := extractQuoted(def)
		if !equalStringSets(got, want) {
			t.Errorf("%s allows %v, want %v\n(def: %s)", constraint, got, want, def)
		}
	}

	// Course additionally permits the empty "unset" value.
	check("recipes_course_check", append([]string{""}, Courses...))
	check("recipe_diet_links_diet_check", Diets)
}

func extractQuoted(s string) []string {
	matches := quotedLiteral.FindAllStringSubmatch(s, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

func equalStringSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	ac := append([]string(nil), a...)
	bc := append([]string(nil), b...)
	sort.Strings(ac)
	sort.Strings(bc)
	for i := range ac {
		if ac[i] != bc[i] {
			return false
		}
	}
	return true
}
