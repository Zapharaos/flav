package handlers

import (
	"net/http"
	"slices"

	"github.com/Zapharaos/flav/backend/internal/handlers/render"
	"github.com/Zapharaos/flav/backend/internal/notifications"
	"github.com/Zapharaos/flav/backend/internal/planning"
	"github.com/Zapharaos/flav/backend/internal/recipes"
	"github.com/Zapharaos/flav/backend/internal/suggestions"
	"github.com/Zapharaos/flav/backend/internal/wishes"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Dashboard sizing: how many items each home-screen section carries.
const (
	dashboardNewRecipes  = 5
	dashboardCookingSoon = 3
	dashboardSuggestions = 8
	dashboardWishes      = 5
	dashboardThumbs      = 4
)

// DashboardResponse is the aggregated home-screen payload: one call fans out to the
// recipe, planning, wishes and notification domains so the client renders the whole
// dashboard from a single request. Every section is best-effort — a failure in one
// domain leaves that section empty/nil rather than failing the whole response.
type DashboardResponse struct {
	// NewRecipes are the most recently created recipes shared with the viewer (family or
	// explicit share), newest first — never the viewer's own.
	NewRecipes []recipes.RecipeWithRelations `json:"newRecipes"`
	// LatestMealPlan / LatestShoppingList are the viewer's most recently updated active
	// entities (own or accessible), for quick access. Nil when none exist.
	LatestMealPlan     *planning.MealPlan     `json:"latestMealPlan"`
	LatestShoppingList *planning.ShoppingList `json:"latestShoppingList"`
	// LatestMealPlanCovers / LatestShoppingListThumbs illustrate the two above: a few
	// pictures of the plan's recipes, and of the ingredients, those left to buy first.
	LatestMealPlanCovers     []recipes.CollectionCover `json:"latestMealPlanCovers"`
	LatestShoppingListThumbs []recipes.IngredientThumb `json:"latestShoppingListThumbs"`
	// CookingSoon are the nearest dated, not-yet-cooked meal-plan entries across all
	// accessible active plans.
	CookingSoon []planning.UpcomingEntry `json:"cookingSoon"`
	// Suggestions is a short ranked discovery feed (novelty + diversity).
	Suggestions []recipes.SuggestedRecipe `json:"suggestions"`
	// Wishes are the viewer's active meal wishes (own + family), newest first.
	Wishes []wishes.Wish `json:"wishes"`
	// UnreadNotifications is the badge count for the notification bell.
	UnreadNotifications int64 `json:"unreadNotifications"`
	// RecipeCounts are the recipe KPIs: accessible recipes split by origin (mine /
	// family / shared) plus the total.
	RecipeCounts recipes.SourceCounts `json:"recipeCounts"`
}

// GetDashboard godoc
//
//	@ID				GetDashboard
//	@Summary		Home-screen dashboard
//	@Description	Aggregates the authenticated user's home screen in a single call: newly shared/family recipes, the most recently updated meal plan and shopping list, the nearest not-yet-cooked scheduled entries ("cooking soon"), a short ranked suggestion feed, active meal wishes, and the unread-notification count. Each section is best-effort and independent.
//	@Tags			Dashboard
//	@Produce		json
//	@Security		Bearer
//	@Param			familyIds	query	string	false	"comma-separated family group ids restricting the family-flavored sections"
//	@Success		200	{object}	handlers.DashboardResponse	"dashboard"
//	@Failure		401	{string}	string	"Unauthorized"
//	@Router			/api/v1/user/dashboard [get]
func GetDashboard(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserIDFromContext(r)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	// Optional ?familyIds= scopes the family-flavored sections to those groups (empty =
	// every group, the default). The dashboard has no `source` parameter, and familyIds
	// implies the family source anyway.
	familyIDs, ok := queryFamilyIDs(w, r, userID)
	if !ok {
		return
	}

	resp := DashboardResponse{
		NewRecipes:  []recipes.RecipeWithRelations{},
		CookingSoon: []planning.UpcomingEntry{},
		Suggestions: []recipes.SuggestedRecipe{},
		Wishes:      []wishes.Wish{},

		LatestMealPlanCovers:     []recipes.CollectionCover{},
		LatestShoppingListThumbs: []recipes.IngredientThumb{},
	}

	// New shared/family recipes: newest-created first, excluding the viewer's own.
	// familyIds narrows the section to those families only (the shared branch drops out —
	// accessScope treats a non-empty FamilyIDs as "family source only").
	newFilter := recipes.ListFilter{
		Sources: []string{recipes.SourceFamily, recipes.SourceShared},
		SortBy:  "createdAt",
		SortDir: "desc",
		Limit:   dashboardNewRecipes,
	}
	if len(familyIDs) > 0 {
		newFilter.FamilyIDs = familyIDs
	}
	if items, _, err := recipes.R().ListAccessibleRecipes(userID, newFilter, nil); err != nil {
		zap.L().Warn("Dashboard: list new recipes", zap.Error(err))
	} else {
		resp.NewRecipes = items
	}

	// Latest updated active meal plan (own or accessible).
	if plans, err := planning.R().ListMealPlans(userID, planning.MealPlanListFilter{}); err != nil {
		zap.L().Warn("Dashboard: list meal plans", zap.Error(err))
	} else if p := latestMealPlan(plans); p != nil {
		resp.LatestMealPlan = p
		if covers, err := mealPlanCovers(userID, p.ID); err != nil {
			zap.L().Warn("Dashboard: meal plan covers", zap.Error(err))
		} else {
			resp.LatestMealPlanCovers = covers
		}
	}

	// Latest updated active shopping list (own or accessible).
	if lists, err := planning.R().ListShoppingLists(userID, planning.ShoppingListListFilter{}); err != nil {
		zap.L().Warn("Dashboard: list shopping lists", zap.Error(err))
	} else if l := latestShoppingList(lists); l != nil {
		resp.LatestShoppingList = l
		if thumbs, err := shoppingListThumbs(userID, l.ID); err != nil {
			zap.L().Warn("Dashboard: shopping list pictures", zap.Error(err))
		} else {
			resp.LatestShoppingListThumbs = thumbs
		}
	}

	// Cooking soon: nearest not-yet-cooked scheduled entries across accessible plans.
	if entries, err := planning.R().UpcomingEntries(userID, dashboardCookingSoon); err != nil {
		zap.L().Warn("Dashboard: upcoming entries", zap.Error(err))
	} else {
		resp.CookingSoon = entries
	}

	// Ranked suggestions (short feed).
	if ranked, err := suggestions.Rank(userID, recipes.ListFilter{}, nil, nil, dashboardSuggestions); err != nil {
		zap.L().Warn("Dashboard: suggestions", zap.Error(err))
	} else {
		resp.Suggestions = ranked
	}

	// Active meal wishes (own + family), newest first. A familyId narrows to that
	// group's family wishes.
	active := false
	wishFilter := wishes.WishFilter{Fulfilled: &active, Limit: dashboardWishes}
	if len(familyIDs) > 0 {
		wishFilter.FamilyIDs = familyIDs
	}
	if list, _, err := wishes.R().ListWishes(userID, wishFilter); err != nil {
		zap.L().Warn("Dashboard: wishes", zap.Error(err))
	} else {
		resp.Wishes = list
	}

	// Unread notification badge.
	if count, err := notifications.R().CountUnread(userID); err != nil {
		zap.L().Warn("Dashboard: unread notifications", zap.Error(err))
	} else {
		resp.UnreadNotifications = count
	}

	// Recipe KPIs: accessible recipes split by origin.
	if counts, err := recipes.R().CountAccessibleBySource(userID); err != nil {
		zap.L().Warn("Dashboard: recipe counts", zap.Error(err))
	} else {
		resp.RecipeCounts = counts
	}

	render.JSON(w, r, resp)
}

// latestMealPlan returns the plan with the most recent UpdatedAt, or nil when empty.
// ListMealPlans sorts by name, so the pick is done here in Go over the (short) list.
func latestMealPlan(plans []planning.MealPlan) *planning.MealPlan {
	if len(plans) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(plans); i++ {
		if plans[i].UpdatedAt.After(plans[best].UpdatedAt) {
			best = i
		}
	}
	return &plans[best]
}

// latestShoppingList returns the list with the most recent UpdatedAt, or nil when empty.
func latestShoppingList(lists []planning.ShoppingList) *planning.ShoppingList {
	if len(lists) == 0 {
		return nil
	}
	best := 0
	for i := 1; i < len(lists); i++ {
		if lists[i].UpdatedAt.After(lists[best].UpdatedAt) {
			best = i
		}
	}
	return &lists[best]
}

// mealPlanCovers returns a few pictures of the recipes of a plan the user can read.
func mealPlanCovers(userID, planID uuid.UUID) ([]recipes.CollectionCover, error) {
	plan, _, err := planning.R().GetMealPlan(userID, planID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, e := range plan.Entries {
		if e.RecipeID != nil && e.RecipeAccessible && !slices.Contains(ids, *e.RecipeID) {
			ids = append(ids, *e.RecipeID)
		}
	}
	return recipes.R().RecipeCovers(ids, dashboardThumbs)
}

// shoppingListThumbs returns a few pictures of the ingredients of a list, unchecked first.
func shoppingListThumbs(userID, listID uuid.UUID) ([]recipes.IngredientThumb, error) {
	list, _, err := planning.R().GetShoppingList(userID, listID)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, checked := range []bool{false, true} {
		for _, it := range list.Items {
			if it.Checked == checked && it.IngredientID != nil && !slices.Contains(ids, *it.IngredientID) {
				ids = append(ids, *it.IngredientID)
			}
		}
	}
	return recipes.R().IngredientThumbs(ids, dashboardThumbs)
}
