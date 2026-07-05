package imagesearch

import (
	"math"
	"regexp"
	"strings"
)

// Category is a coarse domain hint used to bias a match toward the right sense of
// an ambiguous name (e.g. "date" the fruit vs the calendar date).
type Category string

const (
	CategoryIngredient Category = "ingredient"
	CategoryUtensil    Category = "utensil"
)

// domainKeywords lists words whose presence in a candidate's description (or its
// title's parenthetical qualifier) marks it as belonging to the expected domain.
var domainKeywords = map[Category][]string{
	CategoryIngredient: {
		"food", "ingredient", "edible", "vegetable", "fruit", "berry", "spice",
		"herb", "meat", "poultry", "fish", "seafood", "dairy", "cheese", "cereal",
		"grain", "flour", "legume", "bean", "nut", "seed", "oil", "sauce", "dish",
		"cuisine", "cooking", "culinary", "condiment", "sweetener", "beverage",
	},
	CategoryUtensil: {
		"utensil", "tool", "kitchen", "cookware", "tableware", "cutlery",
		"appliance", "container", "implement", "knife", "pot", "pan", "bowl",
		"gadget", "cooking",
	},
}

const (
	// domainBonus is added to a candidate's title score when its description or
	// title qualifier matches the expected domain.
	domainBonus = 0.2
)

var (
	nonAlnum   = regexp.MustCompile(`[^a-z0-9]+`)
	parensExpr = regexp.MustCompile(`\(([^)]*)\)`)
)

// normalize lowercases s and reduces it to space-separated alphanumeric tokens.
func normalize(s string) string {
	s = strings.ToLower(s)
	s = nonAlnum.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// stripParens removes any "(...)" qualifier from a title.
func stripParens(s string) string {
	return strings.TrimSpace(parensExpr.ReplaceAllString(s, ""))
}

// parenText returns the concatenated text found inside "(...)" qualifiers of s.
func parenText(s string) string {
	var b strings.Builder
	for _, m := range parensExpr.FindAllStringSubmatch(s, -1) {
		b.WriteString(m[1])
		b.WriteByte(' ')
	}
	return b.String()
}

// titleSimilarity scores how well an article title matches the query name in
// [0,1]: 1 for an exact (normalized) match, a Jaccard token overlap otherwise,
// with a floor of 0.8 when one fully contains the other.
func titleSimilarity(query, title string) float64 {
	q := normalize(query)
	t := normalize(stripParens(title))
	if q == "" || t == "" {
		return 0
	}
	if q == t {
		return 1.0
	}

	qt := toSet(strings.Fields(q))
	tt := toSet(strings.Fields(t))
	inter := 0
	for w := range qt {
		if tt[w] {
			inter++
		}
	}
	union := len(qt) + len(tt) - inter
	score := 0.0
	if union > 0 {
		score = float64(inter) / float64(union)
	}
	if strings.Contains(t, q) || strings.Contains(q, t) {
		score = math.Max(score, 0.8)
	}
	return score
}

// matchScore combines the title similarity with a domain bonus (from the
// description and any title qualifier) to rank a candidate for the given category.
func matchScore(query string, category Category, title, description string) float64 {
	score := titleSimilarity(query, title)
	domainText := normalize(description + " " + parenText(title))
	if containsAnyToken(domainText, domainKeywords[category]) {
		score = math.Min(1.0, score+domainBonus)
	}
	return score
}

func toSet(words []string) map[string]bool {
	set := make(map[string]bool, len(words))
	for _, w := range words {
		set[w] = true
	}
	return set
}

// containsAnyToken reports whether normalizedText contains any of keywords as a
// whole space-delimited token.
func containsAnyToken(normalizedText string, keywords []string) bool {
	if normalizedText == "" {
		return false
	}
	tokens := toSet(strings.Fields(normalizedText))
	for _, k := range keywords {
		if tokens[k] {
			return true
		}
	}
	return false
}
