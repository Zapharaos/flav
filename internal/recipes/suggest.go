package recipes

import (
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// This file holds the pure, DB-free logic that ranks recipe suggestions for the planning
// UIs. The goal is discovery, not a plain listing: surface recipes that have not been
// cooked recently (or ever), keep the batch varied (avoid several near-identical recipes),
// and stay varied relative to what is already in the current meal plan / shopping list. A
// favorite gets a small nudge but never dominates. The caller supplies the candidate pool
// (already filtered/scoped), the context recipes (what is already planned/listed) and a
// per-recipe "last cooked" map (from the planning domain) — this function does the rest.

// Reason codes explaining why a recipe was suggested (the frontend localizes them).
const (
	ReasonNeverCooked = "never_cooked" // no cooked entry ever references it
	ReasonLongAgo     = "long_ago"     // cooked, but longer ago than the half-life
	ReasonRecent      = "recent"       // cooked recently (rare in suggestions)
)

// Similarity weights (sum to 1): a shared ingredient set dominates, then course, then
// cuisine. Two recipes that share most ingredients read as near-duplicates.
const (
	simWeightIngredients = 0.6
	simWeightCourse      = 0.3
	simWeightCuisine     = 0.1
)

// SuggestParams tunes the ranking. Zero values are not meaningful; build one with
// DefaultSuggestParams and override as needed.
type SuggestParams struct {
	// Now is the reference time for the novelty decay (injected for deterministic tests).
	Now time.Time
	// HalfLifeDays sets how fast a recipe "recovers" after being cooked: at HalfLifeDays
	// since the last cooking its novelty is 0.5, asymptotically approaching 1 with age.
	HalfLifeDays float64
	// FavoriteBonus is added to the novelty of a favorited recipe (a nudge, not a gate).
	FavoriteBonus float64
	// DiversityLambda weights the diversity penalty against the base score during the
	// greedy selection (0 = ignore diversity, higher = stronger variety pressure).
	DiversityLambda float64
	// Jitter is the maximum random amount added to each base score to keep successive
	// batches fresh. Rand must be non-nil for it to apply; nil Rand = deterministic.
	Jitter float64
	// SampleTopK and Temperature drive the stochastic selection so two calls do not return
	// the same batch: at each greedy step the next recipe is drawn from the SampleTopK best
	// (by marginal score) via a softmax weighted by Temperature (higher = more random),
	// instead of always taking the single best. This keeps quality (only strong candidates
	// are eligible) while varying which of them surfaces. Applies only when Rand is set and
	// Temperature > 0; otherwise selection is the deterministic argmax (used by tests).
	SampleTopK  int
	Temperature float64
	Rand        *rand.Rand
}

// DefaultSuggestParams returns sensible defaults for the given clock. Pass a seeded Rand
// separately (left nil here so tests are deterministic).
func DefaultSuggestParams(now time.Time) SuggestParams {
	return SuggestParams{
		Now:             now,
		HalfLifeDays:    30,
		FavoriteBonus:   0.15,
		DiversityLambda: 0.7,
		Jitter:          0.05,
		SampleTopK:      5,
		Temperature:     0.15,
	}
}

// SuggestedRecipe is a ranked suggestion: the recipe plus why it surfaced.
type SuggestedRecipe struct {
	RecipeWithRelations
	LastCookedAt *time.Time `json:"lastCookedAt,omitempty"`
	Reason       string     `json:"reason"`
}

// scored is the internal working row for a candidate during ranking.
type scored struct {
	rec     RecipeWithRelations
	ingSet  map[string]struct{}
	base    float64
	lastAt  *time.Time
	reason  string
	skipped bool // already selected
}

// SuggestRecipes ranks candidates for discovery. It scores each candidate on novelty
// (never cooked > cooked long ago > cooked recently) plus a small favorite bonus, then
// greedily selects up to limit recipes, each time penalizing candidates that are similar
// (shared ingredients / same course / same cuisine) to what is already chosen AND to the
// context (recipes already in the plan/list). The result is ordered best-first. limit <= 0
// (or larger than the pool) returns the whole pool ranked.
func SuggestRecipes(candidates, context []RecipeWithRelations, lastCooked map[uuid.UUID]time.Time, params SuggestParams, limit int) []SuggestedRecipe {
	items := make([]*scored, len(candidates))
	for i, c := range candidates {
		s := &scored{rec: c, ingSet: ingredientSet(c)}
		if t, ok := lastCooked[c.ID]; ok {
			tt := t
			s.lastAt = &tt
			days := params.Now.Sub(t).Hours() / 24
			if days < 0 {
				days = 0
			}
			s.base = days / (days + params.HalfLifeDays)
			if days > params.HalfLifeDays {
				s.reason = ReasonLongAgo
			} else {
				s.reason = ReasonRecent
			}
		} else {
			s.base = 1 // never cooked
			s.reason = ReasonNeverCooked
		}
		if c.IsFavorite {
			s.base += params.FavoriteBonus
		}
		if params.Rand != nil && params.Jitter > 0 {
			s.base += params.Rand.Float64() * params.Jitter
		}
		items[i] = s
	}

	// The "already present" set the diversity penalty measures against: the context
	// recipes to start, growing with each selection.
	present := make([]sig, 0, len(context)+limit)
	for _, c := range context {
		present = append(present, sig{ingSet: ingredientSet(c), course: c.Course, cuisine: c.CuisineID})
	}

	if limit <= 0 || limit > len(items) {
		limit = len(items)
	}

	out := make([]SuggestedRecipe, 0, limit)
	for len(out) < limit {
		// Marginal score of every remaining candidate = base novelty minus the diversity
		// penalty against what is already present (context + already picked).
		remaining := make([]candidate, 0, len(items))
		for i, s := range items {
			if s.skipped {
				continue
			}
			remaining = append(remaining, candidate{idx: i, marginal: s.base - params.DiversityLambda*maxSimilarity(s, present)})
		}
		if len(remaining) == 0 {
			break
		}
		pickIdx := selectCandidate(remaining, params)
		pick := items[pickIdx]
		pick.skipped = true
		present = append(present, sig{ingSet: pick.ingSet, course: pick.rec.Course, cuisine: pick.rec.CuisineID})
		out = append(out, SuggestedRecipe{
			RecipeWithRelations: pick.rec,
			LastCookedAt:        pick.lastAt,
			Reason:              pick.reason,
		})
	}
	return out
}

// candidate is a remaining recipe with its current marginal score during selection.
type candidate struct {
	idx      int
	marginal float64
}

// selectCandidate returns the index (into the items slice) of the next recipe to pick.
// Deterministically it is the argmax marginal (used when Rand is nil or Temperature <= 0,
// e.g. in tests). Stochastically it draws from the SampleTopK best candidates via a
// softmax weighted by Temperature, so repeated calls surface different — but still
// strong — recipes rather than the exact same batch every time.
func selectCandidate(remaining []candidate, params SuggestParams) int {
	if params.Rand == nil || params.Temperature <= 0 {
		best := remaining[0]
		for _, c := range remaining[1:] {
			if c.marginal > best.marginal {
				best = c
			}
		}
		return best.idx
	}

	sort.Slice(remaining, func(i, j int) bool { return remaining[i].marginal > remaining[j].marginal })
	k := params.SampleTopK
	if k <= 0 || k > len(remaining) {
		k = len(remaining)
	}
	top := remaining[:k]

	// Softmax weights, shifted by the max marginal for numerical stability.
	maxM := top[0].marginal
	weights := make([]float64, k)
	sum := 0.0
	for i, c := range top {
		w := math.Exp((c.marginal - maxM) / params.Temperature)
		weights[i] = w
		sum += w
	}
	r := params.Rand.Float64() * sum
	for i, w := range weights {
		r -= w
		if r <= 0 {
			return top[i].idx
		}
	}
	return top[k-1].idx
}

// sig is the minimal signature of a recipe used for similarity comparisons.
type sig struct {
	ingSet  map[string]struct{}
	course  string
	cuisine *uuid.UUID
}

// maxSimilarity returns the worst (highest) similarity between the candidate and any
// recipe already present — so a candidate close to even one planned recipe is penalized.
func maxSimilarity(s *scored, present []sig) float64 {
	max := 0.0
	cand := sig{ingSet: s.ingSet, course: s.rec.Course, cuisine: s.rec.CuisineID}
	for _, p := range present {
		if v := similarity(cand, p); v > max {
			max = v
		}
	}
	return max
}

// similarity blends ingredient overlap (Jaccard), same course and same cuisine into a
// single [0,1] score.
func similarity(a, b sig) float64 {
	score := simWeightIngredients * jaccard(a.ingSet, b.ingSet)
	if a.course != "" && a.course == b.course {
		score += simWeightCourse
	}
	if a.cuisine != nil && b.cuisine != nil && *a.cuisine == *b.cuisine {
		score += simWeightCuisine
	}
	return score
}

// ingredientSet builds the identity set of a recipe's ingredients: the global ingredient
// id when present, else the normalized (lowercased, trimmed) name, so lines for the same
// ingredient match across recipes.
func ingredientSet(r RecipeWithRelations) map[string]struct{} {
	set := make(map[string]struct{}, len(r.Ingredients))
	for _, ing := range r.Ingredients {
		key := "n:" + strings.ToLower(strings.TrimSpace(ing.Name))
		if ing.IngredientID != uuid.Nil {
			key = "i:" + ing.IngredientID.String()
		}
		set[key] = struct{}{}
	}
	return set
}

// jaccard is the size of the intersection over the size of the union of two sets. Two
// empty sets are treated as dissimilar (0) — there is nothing to overlap on.
func jaccard(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	// Iterate the smaller set for the intersection.
	small, large := a, b
	if len(b) < len(a) {
		small, large = b, a
	}
	for k := range small {
		if _, ok := large[k]; ok {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}
