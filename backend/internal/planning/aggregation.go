package planning

import (
	"sort"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// newNameCollator compares names like Postgres does: "Épinards" next to "E", not after "Z".
// A collator is not safe for concurrent use, so each sort takes its own.
func newNameCollator() *collate.Collator {
	return collate.New(language.Und, collate.IgnoreCase)
}

// This file holds the pure, DB-free logic that derives two views over a shopping
// list's flat items, both built on the same aggregation (AggregateByIngredient):
//   - ByIngredient: aggregate ALL items → one line per ingredient.
//   - ByRecipe (GroupByRecipe): partition items by originating recipe, then aggregate
//     WITHIN each partition (and within the manual bucket).
// Both are attached to ShoppingListDetail at read time.

// ScaleFactor returns the multiplier to apply to a recipe's ingredient quantities when
// generating shopping-list items for a target number of persons. target is the desired
// servings (nil = use the recipe's own servings, factor 1); recipeServings is the recipe's
// own servings. A non-positive recipeServings (or a nil/non-positive target) yields 1, so
// quantities are copied unchanged rather than divided by zero.
func ScaleFactor(target *int, recipeServings int) float64 {
	if target == nil || *target <= 0 || recipeServings <= 0 {
		return 1
	}
	return float64(*target) / float64(recipeServings)
}

// AggregatedSource is one recipe's (or manual item's) contribution to an aggregated
// ingredient line: the underlying item, its original quantity/unit and checked state.
type AggregatedSource struct {
	ItemID      uuid.UUID  `json:"itemId"`
	RecipeID    *uuid.UUID `json:"recipeId,omitempty"`
	RecipeTitle string     `json:"recipeTitle,omitempty"`
	Quantity    *float64   `json:"quantity,omitempty"`
	Unit        string     `json:"unit"`
	Checked     bool       `json:"checked"`
}

// AggregatedIngredient is one ingredient across the whole list: the summed Quantity in a
// normalized display Unit, plus the individual Sources. Quantity/QuantityKnown are unset
// when any contribution has no quantity (e.g. "to taste"): the sources still list what
// is known. Checked is true only when every contributing item is checked.
//
// RemainingQuantity is the part still to buy: the sum of the UNCHECKED sources, in the
// same Unit as Quantity (so the UI can show "3 kg, 1 kg left" once some sources are
// ticked off while shopping). It is 0 when everything is checked, and left unset (nil)
// with RemainingKnown=false when an unchecked source has no quantity. RemainingKnown is
// tracked independently of QuantityKnown (the remaining total can be known even if the
// grand total is not, when the unquantified lines are already checked).
type AggregatedIngredient struct {
	IngredientID      *uuid.UUID         `json:"ingredientId,omitempty"`
	Name              string             `json:"name"`
	Unit              string             `json:"unit"`
	Quantity          *float64           `json:"quantity,omitempty"`
	QuantityKnown     bool               `json:"quantityKnown"`
	RemainingQuantity *float64           `json:"remainingQuantity,omitempty"`
	RemainingKnown    bool               `json:"remainingKnown"`
	Checked           bool               `json:"checked"`
	Sources           []AggregatedSource `json:"sources"`
}

// RecipeGroup is the shopping list grouped by originating recipe, with the group's items
// aggregated by ingredient (same rule as the by-ingredient view, applied within the
// group). A nil RecipeID (empty RecipeTitle) is the bucket for manually added items.
type RecipeGroup struct {
	RecipeID      *uuid.UUID             `json:"recipeId,omitempty"`
	RecipeTitle   string                 `json:"recipeTitle"`
	RecipeImageID *uuid.UUID             `json:"recipeImageId,omitempty"`
	Servings      *int                   `json:"servings,omitempty"`
	Ingredients   []AggregatedIngredient `json:"ingredients"`
}

// unitFamily maps a unit code to a metric family and its factor to the family's base
// unit (mass→g, volume→ml). Non-metric or unknown units return ok=false and are grouped
// on their exact code instead (the empty unit included). Only metric units are treated
// as convertible; cup/oz/piece/… are intentionally left as-is.
func unitFamily(unit string) (family string, factorToBase float64, ok bool) {
	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "mg":
		return "mass", 0.001, true
	case "g":
		return "mass", 1, true
	case "kg":
		return "mass", 1000, true
	case "ml":
		return "volume", 1, true
	case "cl":
		return "volume", 10, true
	case "dl":
		return "volume", 100, true
	case "l":
		return "volume", 1000, true
	default:
		return "", 0, false
	}
}

// prettyMetric renders a base-unit amount (grams / millilitres) in a friendly unit:
// kilograms / litres once it reaches 1000, otherwise the base unit.
func prettyMetric(family string, base float64) (float64, string) {
	switch family {
	case "mass":
		if base >= 1000 {
			return base / 1000, "kg"
		}
		return base, "g"
	case "volume":
		if base >= 1000 {
			return base / 1000, "l"
		}
		return base, "ml"
	default:
		return base, ""
	}
}

// aggBucket accumulates one aggregation group while iterating items.
type aggBucket struct {
	ingredientID   *uuid.UUID
	name           string
	family         string // "" when the bucket is a non-metric exact unit
	exactUnit      string // display/exact unit for non-metric buckets
	baseSum        float64
	quantityKnown  bool
	remainingBase  float64 // sum of the UNCHECKED sources' base quantities
	remainingKnown bool
	checked        bool
	sources        []AggregatedSource
}

// metricDivisor returns the factor to go from a metric family's base unit (g/ml) to the
// given display unit, so a remaining amount can be expressed in the same unit as the total.
func metricDivisor(unit string) float64 {
	switch strings.ToLower(unit) {
	case "kg", "l":
		return 1000
	default:
		return 1
	}
}

// AggregateByIngredient collapses items into one line per (ingredient, unit family).
// Ingredients are matched by their normalized NAME — library names are unique
// (case-insensitive) and recipe lines denormalize that name, so a manually added
// "Courgette" merges with a recipe's "Courgette" regardless of whether the manual item
// carries an ingredient id. Whenever two lines match, their quantities sum, no matter the
// context (across recipes, twice within one recipe, or manual + recipe). Metric families
// convert to a common base (400 g + 0.6 kg = 1 kg); every other unit groups on its exact
// code. Each contributing item is kept in Sources; the result is sorted by name.
func AggregateByIngredient(items []ShoppingListItem) []AggregatedIngredient {
	buckets := make(map[string]*aggBucket)
	var order []string

	for _, it := range items {
		family, factor, metric := unitFamily(it.Unit)

		// Identity: the normalized name (unique per library ingredient, and consistent
		// with what a manual entry types), never the id — that is what lets manual and
		// recipe lines for the same ingredient merge.
		idKey := "n:" + strings.ToLower(strings.TrimSpace(it.Name))
		// Unit bucket: metric family, else the exact (trimmed, lowercased) unit.
		unitKey := "u:" + strings.ToLower(strings.TrimSpace(it.Unit))
		if metric {
			unitKey = "f:" + family
		}
		key := idKey + "|" + unitKey

		b := buckets[key]
		if b == nil {
			b = &aggBucket{
				name:           it.Name,
				quantityKnown:  true,
				remainingKnown: true,
				checked:        true,
			}
			if metric {
				b.family = family
			} else {
				b.exactUnit = it.Unit
			}
			buckets[key] = b
			order = append(order, key)
		}
		// Keep the first known ingredient id for the aggregated line (a manual line may
		// not have one, but a recipe line for the same name does).
		if b.ingredientID == nil && it.IngredientID != nil {
			b.ingredientID = it.IngredientID
		}

		base := 0.0
		if it.Quantity != nil {
			if metric {
				base = *it.Quantity * factor
			} else {
				base = *it.Quantity
			}
		}
		if it.Quantity == nil {
			b.quantityKnown = false
		} else {
			b.baseSum += base
		}
		if !it.Checked {
			// Only the unchecked contributions count toward what is still to buy.
			if it.Quantity == nil {
				b.remainingKnown = false
			} else {
				b.remainingBase += base
			}
			b.checked = false
		}
		b.sources = append(b.sources, AggregatedSource{
			ItemID:      it.ID,
			RecipeID:    it.SourceRecipeID,
			RecipeTitle: it.SourceRecipeTitle,
			Quantity:    it.Quantity,
			Unit:        it.Unit,
			Checked:     it.Checked,
		})
	}

	result := make([]AggregatedIngredient, 0, len(order))
	for _, key := range order {
		b := buckets[key]
		agg := AggregatedIngredient{
			IngredientID:   b.ingredientID,
			Name:           b.name,
			QuantityKnown:  b.quantityKnown,
			RemainingKnown: b.remainingKnown,
			Checked:        b.checked,
			Sources:        b.sources,
		}
		if b.family != "" {
			if b.quantityKnown {
				qty, unit := prettyMetric(b.family, b.baseSum)
				agg.Quantity = &qty
				agg.Unit = unit
			} else {
				// Total unknown: fall back to the family's base unit as a label.
				_, unit := prettyMetric(b.family, 0)
				agg.Unit = unit
			}
			if b.remainingKnown {
				// Express the remaining amount in the same unit as the displayed total.
				rem := b.remainingBase / metricDivisor(agg.Unit)
				agg.RemainingQuantity = &rem
			}
		} else {
			agg.Unit = b.exactUnit
			if b.quantityKnown {
				sum := b.baseSum
				agg.Quantity = &sum
			}
			if b.remainingKnown {
				rem := b.remainingBase
				agg.RemainingQuantity = &rem
			}
		}
		result = append(result, agg)
	}

	names := newNameCollator()
	sort.SliceStable(result, func(i, j int) bool {
		if c := names.CompareString(result[i].Name, result[j].Name); c != 0 {
			return c < 0
		}
		return result[i].Unit < result[j].Unit
	})
	return result
}

// GroupByRecipe groups the list's items by their originating recipe, preserving item
// order within each group. Groups are sorted alphabetically by recipe title; manually
// added items (no source recipe) go into a trailing nil-recipe bucket.
func GroupByRecipe(items []ShoppingListItem) []RecipeGroup {
	type partition struct {
		recipeID *uuid.UUID
		title    string
		imageID  *uuid.UUID
		servings *int
		items    []ShoppingListItem
	}
	parts := make(map[string]*partition)
	var order []string

	for _, it := range items {
		key := "manual"
		if it.SourceRecipeID != nil {
			key = it.SourceRecipeID.String()
		}
		p := parts[key]
		if p == nil {
			p = &partition{
				recipeID: it.SourceRecipeID,
				title:    it.SourceRecipeTitle,
				imageID:  it.SourceRecipeImageID,
				servings: it.SourceRecipeServings,
			}
			parts[key] = p
			order = append(order, key)
		}
		p.items = append(p.items, it)
	}

	result := make([]RecipeGroup, 0, len(order))
	for _, key := range order {
		p := parts[key]
		// Aggregate within the group: the same ingredient repeated in one recipe (or
		// among the manual items) collapses into a single summed line.
		result = append(result, RecipeGroup{
			RecipeID:      p.recipeID,
			RecipeTitle:   p.title,
			RecipeImageID: p.imageID,
			Servings:      p.servings,
			Ingredients:   AggregateByIngredient(p.items),
		})
	}
	titles := newNameCollator()
	sort.SliceStable(result, func(i, j int) bool {
		// Manual bucket (nil recipe / empty title) sorts last.
		mi, mj := result[i].RecipeID == nil, result[j].RecipeID == nil
		if mi != mj {
			return !mi
		}
		return titles.CompareString(result[i].RecipeTitle, result[j].RecipeTitle) < 0
	})
	return result
}
