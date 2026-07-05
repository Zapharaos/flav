package imagesearch

import "testing"

func TestTitleSimilarity(t *testing.T) {
	cases := []struct {
		query, title string
		wantAtLeast  float64
		wantAtMost   float64
	}{
		{"whisk", "Whisk", 1.0, 1.0},
		{"tomato", "Tomato", 1.0, 1.0},
		{"date", "Date (fruit)", 1.0, 1.0},       // qualifier stripped → exact
		{"olive oil", "Olive oil", 1.0, 1.0},     // multi-word exact
		{"tomato", "Tomato sauce", 0.4, 0.85},    // partial
		{"saffron", "Rock album XYZ", 0.0, 0.34}, // unrelated
	}
	for _, c := range cases {
		got := titleSimilarity(c.query, c.title)
		if got < c.wantAtLeast || got > c.wantAtMost {
			t.Errorf("titleSimilarity(%q,%q) = %.2f, want in [%.2f,%.2f]",
				c.query, c.title, got, c.wantAtLeast, c.wantAtMost)
		}
	}
}

func TestMatchScoreDomainBonus(t *testing.T) {
	// A partial title gains from a domain-matching description.
	withDomain := matchScore("date", CategoryIngredient, "Date palm", "a fruit tree")
	noDomain := matchScore("date", CategoryIngredient, "Date palm", "a programming concept")
	if !(withDomain > noDomain) {
		t.Errorf("domain bonus not applied: withDomain=%.2f noDomain=%.2f", withDomain, noDomain)
	}

	// The bonus also picks up the title's parenthetical qualifier.
	viaQualifier := matchScore("date", CategoryIngredient, "Date (fruit)", "")
	if viaQualifier < 1.0 {
		t.Errorf("exact-after-strip should be 1.0, got %.2f", viaQualifier)
	}

	// Utensil domain keywords are distinct from ingredient ones.
	utensil := matchScore("peeler", CategoryUtensil, "Peeler", "a kitchen tool")
	if utensil < 1.0 {
		t.Errorf("utensil exact match = %.2f, want >= 1.0", utensil)
	}
}
