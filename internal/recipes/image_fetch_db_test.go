package recipes

import "testing"

// TestImageFetchStatusMatchesDB guards against drift between ImageFetchStatuses (the
// Go source of truth) and the CHECK constraints on ingredients/utensils that mirror
// it. Reads the live constraint definitions and compares the allowed value sets.
// Skips without FLAV_TEST_DB_DSN.
func TestImageFetchStatusMatchesDB(t *testing.T) {
	repo, _ := newTestRepo(t)

	check := func(constraint string) {
		t.Helper()
		var def string
		if err := repo.conn.QueryRow(
			`SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, constraint,
		).Scan(&def); err != nil {
			t.Fatalf("load constraint %s: %v", constraint, err)
		}
		if got := extractQuoted(def); !equalStringSets(got, ImageFetchStatuses) {
			t.Errorf("%s allows %v, want %v\n(def: %s)", constraint, got, ImageFetchStatuses, def)
		}
	}

	check("ingredients_image_fetch_status_check")
	check("utensils_image_fetch_status_check")
}
