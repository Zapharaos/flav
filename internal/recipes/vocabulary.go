package recipes

// Vocabulary is the set of controlled/suggested value lists a client needs to build
// its recipe pickers and filters (statuses, difficulties, courses, units, …). It is
// assembled from the canonical constants in this package, so it never drifts from the
// values the API actually uses. Both the HTTP `GET /recipes/vocabulary` endpoint and
// the MCP `recipe_vocabulary` tool derive from BuildVocabulary — do not re-list values
// elsewhere.
type Vocabulary struct {
	Statuses       []string `json:"statuses"`
	Difficulties   []string `json:"difficulties"`
	PriceLevels    []string `json:"priceLevels"`
	Courses        []string `json:"courses"`
	Diets          []string `json:"diets"`
	Units          []string `json:"units"`
	Scores         []string `json:"scores"`
	ReferenceKinds []string `json:"referenceKinds"`
	ImageRoles     []string `json:"imageRoles"`
	SortFields     []string `json:"sortFields"`
}

// BuildVocabulary returns the client-facing vocabulary. Courses/Diets are closed
// controlled lists; Units is a suggested (free-form) list — see Units.
func BuildVocabulary() Vocabulary {
	return Vocabulary{
		Statuses:       []string{StatusDraft, StatusPublished, StatusArchived},
		Difficulties:   []string{DifficultyEasy, DifficultyMedium, DifficultyHard},
		PriceLevels:    []string{PriceLow, PriceMedium, PriceHigh},
		Courses:        Courses,
		Diets:          Diets,
		Units:          Units,
		Scores:         []string{"A", "B", "C", "D", "E"},
		ReferenceKinds: []string{KindCuisine, KindCategory, KindTag},
		ImageRoles:     []string{ImageCover, ImageGallery, ImageStep},
		SortFields:     []string{"createdAt", "title", "prepTimeMinutes", "cookTimeMinutes", "difficulty", "status", "course"},
	}
}
