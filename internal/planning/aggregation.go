package planning

import (
	"sort"
	"strings"

	"github.com/google/uuid"
)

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
type AggregatedIngredient struct {
	IngredientID  *uuid.UUID         `json:"ingredientId,omitempty"`
	Name          string             `json:"name"`
	Unit          string             `json:"unit"`
	Quantity      *float64           `json:"quantity,omitempty"`
	QuantityKnown bool               `json:"quantityKnown"`
	Checked       bool               `json:"checked"`
	Sources       []AggregatedSource `json:"sources"`
}

// RecipeGroup is the shopping list grouped by originating recipe, with the group's items
// aggregated by ingredient (same rule as the by-ingredient view, applied within the
// group). A nil RecipeID (empty RecipeTitle) is the bucket for manually added items.
type RecipeGroup struct {
	RecipeID    *uuid.UUID             `json:"recipeId,omitempty"`
	RecipeTitle string                 `json:"recipeTitle"`
	Ingredients []AggregatedIngredient `json:"ingredients"`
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
	ingredientID  *uuid.UUID
	name          string
	family        string // "" when the bucket is a non-metric exact unit
	exactUnit     string // display/exact unit for non-metric buckets
	baseSum       float64
	quantityKnown bool
	checked       bool
	sources       []AggregatedSource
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
				name:          it.Name,
				quantityKnown: true,
				checked:       true,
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

		if it.Quantity == nil {
			b.quantityKnown = false
		} else if metric {
			b.baseSum += *it.Quantity * factor
		} else {
			b.baseSum += *it.Quantity
		}
		if !it.Checked {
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
			IngredientID:  b.ingredientID,
			Name:          b.name,
			QuantityKnown: b.quantityKnown,
			Checked:       b.checked,
			Sources:       b.sources,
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
		} else {
			agg.Unit = b.exactUnit
			if b.quantityKnown {
				sum := b.baseSum
				agg.Quantity = &sum
			}
		}
		result = append(result, agg)
	}

	sort.SliceStable(result, func(i, j int) bool {
		ni, nj := strings.ToLower(result[i].Name), strings.ToLower(result[j].Name)
		if ni != nj {
			return ni < nj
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
			p = &partition{recipeID: it.SourceRecipeID, title: it.SourceRecipeTitle}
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
			RecipeID:    p.recipeID,
			RecipeTitle: p.title,
			Ingredients: AggregateByIngredient(p.items),
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		// Manual bucket (nil recipe / empty title) sorts last.
		mi, mj := result[i].RecipeID == nil, result[j].RecipeID == nil
		if mi != mj {
			return !mi
		}
		return strings.ToLower(result[i].RecipeTitle) < strings.ToLower(result[j].RecipeTitle)
	})
	return result
}
