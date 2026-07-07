package recipes

import "testing"

func TestNormalizeLibraryName(t *testing.T) {
	cases := map[string]string{
		"  Courgette  ":       "Courgette",
		"BANANE":              "Banane",
		"dark   chocolate":    "Dark chocolate",
		"\tolive  oil\n":      "Olive oil",
		"crème FRAÎCHE":       "Crème fraîche",
		"égg":                 "Égg",
		"":                    "",
		"   ":                 "",
		"already Normalized ": "Already normalized",
	}
	for in, want := range cases {
		if got := NormalizeLibraryName(in); got != want {
			t.Errorf("NormalizeLibraryName(%q) = %q, want %q", in, got, want)
		}
	}
}
