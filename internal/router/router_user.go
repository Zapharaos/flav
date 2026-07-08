package router

import (
	"github.com/Zapharaos/flav-backend/internal/handlers"
	"github.com/go-chi/chi/v5"
)

func (router *Router) buildUser() func(r chi.Router) {
	return func(r chi.Router) {
		r.Route("/me", func(r chi.Router) {
			r.Group(router.buildUserAccount())
		})
		// Any authenticated user may fetch another user's avatar so it can be shown
		// next to their name (recipe authors, share recipients, …).
		r.Get("/users/{id}/avatar", handlers.DownloadUserAvatar)
		r.Route("/recipes", func(r chi.Router) {
			r.Group(router.buildRecipes())
		})
		// Recipes shared with the current user by others, and whole-notebook
		// sharing management.
		r.Route("/shared/recipes", func(r chi.Router) {
			r.Group(router.buildSharedRecipes())
		})
		r.Route("/notebook/shares", func(r chi.Router) {
			r.Get("/", handlers.ListNotebookShares)
			r.Post("/", handlers.ShareNotebook)
			r.Delete("/{userId}", handlers.UnshareNotebook)
		})
		// Named collections (folders) + recipient-side access to shared collections.
		r.Route("/collections", func(r chi.Router) {
			r.Group(router.buildCollections())
		})
		r.Route("/shared/collections", func(r chi.Router) {
			r.Get("/", handlers.ListSharedCollections)
			r.Get("/{id}", handlers.GetSharedCollection)
		})
		// Meal plans (ordered lists of recipe/free-text entries) + shopping lists
		// (free-form items, generatable from recipes/meal plans). Both are owner-owned
		// and shareable (read/edit); access is resolved per-request (owner or grant),
		// so a single tree serves owners and edit-recipients. The /shared trees only
		// list what has been shared with the current user.
		r.Route("/meal-plans", func(r chi.Router) {
			r.Group(router.buildMealPlans())
		})
		r.Route("/shared/meal-plans", func(r chi.Router) {
			r.Get("/", handlers.ListSharedMealPlans)
		})
		r.Route("/shopping-lists", func(r chi.Router) {
			r.Group(router.buildShoppingLists())
		})
		r.Route("/shared/shopping-lists", func(r chi.Router) {
			r.Get("/", handlers.ListSharedShoppingLists)
		})
		// Family groups — automatic edit-permission sharing within a household.
		r.Route("/family", func(r chi.Router) {
			r.Get("/", handlers.GetMyFamily)
			r.Post("/", handlers.CreateFamily)
			r.Put("/", handlers.UpdateFamilyName)
			r.Delete("/", handlers.DeleteFamily)
			r.Post("/leave", handlers.LeaveFamily)
			r.Route("/members", func(r chi.Router) {
				r.Get("/", handlers.ListFamilyMembers)
				r.Delete("/{userId}", handlers.RemoveFamilyMember)
				r.Put("/{userId}/role", handlers.PromoteFamilyMember)
			})
			r.Route("/invitations", func(r chi.Router) {
				r.Get("/", handlers.ListFamilyInvitations)
				r.Post("/", handlers.InviteToFamily)
				r.Delete("/{id}", handlers.CancelInvitation)
				r.Post("/{id}/accept", handlers.AcceptInvitation)
				r.Post("/{id}/decline", handlers.DeclineInvitation)
			})
		})
		// In-app notifications (e.g. "X shared a recipe with you").
		r.Route("/notifications", func(r chi.Router) {
			r.Get("/", handlers.ListNotifications)
			// Static routes registered before the "/{id}" param routes.
			r.Get("/unread-count", handlers.CountUnreadNotifications)
			r.Post("/read-all", handlers.MarkAllNotificationsRead)
			r.Post("/{id}/read", handlers.MarkNotificationRead)
			r.Delete("/{id}", handlers.DeleteNotification)
		})
		r.Route("/references", func(r chi.Router) {
			r.Group(router.buildReferences())
		})
		r.Route("/ingredients", func(r chi.Router) {
			r.Group(router.buildIngredients())
		})
		r.Route("/utensils", func(r chi.Router) {
			r.Get("/", handlers.ListUtensils)
			r.Post("/", handlers.CreateUtensil)
			r.Get("/{id}/images", handlers.ListUtensilImages)
			r.Post("/{id}/images", handlers.UploadUtensilImageUser)
			r.Get("/{id}/images/{imageId}", handlers.DownloadUtensilImage)
		})
		r.Route("/mcp/tokens", func(r chi.Router) {
			r.Get("/", handlers.ListMCPTokens)
			r.Post("/", handlers.CreateMCPToken)
			r.Delete("/{id}", handlers.RevokeMCPToken)
		})
	}
}

// buildRecipes contains the CRUD, listing, stats and image routes for the
// authenticated user's recipes. All routes are scoped to the current user.
func (router *Router) buildRecipes() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListRecipes)
		r.Post("/", handlers.CreateRecipe)
		// Static routes registered before the "/{id}" param route.
		r.Get("/vocabulary", handlers.GetRecipeVocabulary)
		r.Get("/stats", handlers.GetRecipeStats)
		r.Get("/favorites", handlers.ListFavoriteRecipes)
		// Discovery over all accessible recipes (owned + shared): raw feed, ranked
		// suggestions and the randomizer used by meal plans and shopping lists.
		r.Get("/accessible", handlers.ListAccessibleRecipes)
		r.Get("/suggestions", handlers.SuggestRecipes)
		r.Get("/random", handlers.RandomRecipe)
		r.Get("/{id}", handlers.GetRecipe)
		// Read-only projection of an accessible recipe scaled to a target servings count.
		r.Get("/{id}/preview", handlers.GetRecipePreview)
		r.Patch("/{id}", handlers.PatchRecipe)
		r.Delete("/{id}", handlers.DeleteRecipe)

		// Personal favorite marker on one of the user's own recipes.
		r.Put("/{id}/favorite", handlers.AddFavorite)
		r.Delete("/{id}/favorite", handlers.RemoveFavorite)

		// Print-ready PDF export of a single recipe.
		r.Get("/{id}/export/pdf", handlers.ExportRecipePDF)

		r.Route("/{id}/images", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeImages)
			r.Post("/", handlers.UploadRecipeImage)
			// GET /{imageId} is intentionally absent here: it is mounted at the
			// router level with MediaMiddleware so that <video src="...?token=...">
			// can stream authenticated content without an Authorization header.
			r.Patch("/{imageId}", handlers.PatchRecipeImage)
			r.Delete("/{imageId}", handlers.DeleteRecipeImage)
		})

		// Manage who a recipe is shared with (owner only).
		r.Route("/{id}/shares", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeShares)
			r.Post("/", handlers.ShareRecipe)
			r.Delete("/{userId}", handlers.UnshareRecipe)
		})
	}
}

// buildSharedRecipes contains the recipient-side routes for recipes shared with
// the current user: reading, collaborative editing (with an edit grant) and
// copying into one's own collection.
func (router *Router) buildSharedRecipes() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListSharedRecipes)
		r.Get("/{id}", handlers.GetSharedRecipe)
		r.Patch("/{id}", handlers.PatchSharedRecipe)
		r.Post("/{id}/copy", handlers.CopySharedRecipe)
		r.Get("/{id}/export/pdf", handlers.ExportSharedRecipePDF)
	}
}

// buildCollections contains the CRUD, membership and sharing routes for the
// authenticated user's named collections (folders). All routes are owner-scoped.
func (router *Router) buildCollections() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListCollections)
		r.Post("/", handlers.CreateCollection)
		r.Get("/{id}", handlers.GetCollection)
		r.Put("/{id}", handlers.UpdateCollection)
		r.Delete("/{id}", handlers.DeleteCollection)

		// Recipes belonging to a collection.
		r.Get("/{id}/recipes", handlers.ListCollectionRecipes)
		r.Put("/{id}/recipes/{recipeId}", handlers.AddRecipeToCollection)
		r.Delete("/{id}/recipes/{recipeId}", handlers.RemoveRecipeFromCollection)

		// Manage who a collection is shared with (owner only).
		r.Get("/{id}/shares", handlers.ListCollectionShares)
		r.Post("/{id}/shares", handlers.ShareCollection)
		r.Delete("/{id}/shares/{userId}", handlers.UnshareCollection)
	}
}

// buildMealPlans contains the CRUD, entry and sharing routes for meal plans. CRUD and
// sharing management are owner-scoped; detail reads and entry mutations are access-
// scoped (owner or a matching share, edit required to mutate).
func (router *Router) buildMealPlans() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListMealPlans)
		r.Post("/", handlers.CreateMealPlan)
		r.Get("/{id}", handlers.GetMealPlan)
		r.Put("/{id}", handlers.UpdateMealPlan)
		r.Delete("/{id}", handlers.DeleteMealPlan)

		// Archive / restore (owner only).
		r.Put("/{id}/archive", handlers.ArchiveMealPlan)
		r.Delete("/{id}/archive", handlers.UnarchiveMealPlan)

		// Ordered entries (owner or edit-recipient).
		r.Post("/{id}/entries", handlers.AddMealPlanEntry)
		r.Put("/{id}/entries/{entryId}", handlers.UpdateMealPlanEntry)
		r.Put("/{id}/entries/{entryId}/status", handlers.PatchMealPlanEntry)
		r.Delete("/{id}/entries/{entryId}", handlers.RemoveMealPlanEntry)

		// Manage who a meal plan is shared with (owner only).
		r.Get("/{id}/shares", handlers.ListMealPlanShares)
		r.Post("/{id}/shares", handlers.ShareMealPlan)
		r.Delete("/{id}/shares/{userId}", handlers.UnshareMealPlan)
	}
}

// buildShoppingLists contains the CRUD, item, generation and sharing routes for
// shopping lists. CRUD and sharing management are owner-scoped; item mutations and
// generation are access-scoped (owner or a matching edit share).
func (router *Router) buildShoppingLists() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListShoppingLists)
		r.Post("/", handlers.CreateShoppingList)
		// One-shot: create a new list populated from a meal plan (static, before "/{id}").
		r.Post("/from-meal-plan/{mealPlanId}", handlers.CreateShoppingListFromMealPlan)
		r.Get("/{id}", handlers.GetShoppingList)
		r.Put("/{id}", handlers.UpdateShoppingList)
		r.Delete("/{id}", handlers.DeleteShoppingList)

		// Archive / restore (owner only).
		r.Put("/{id}/archive", handlers.ArchiveShoppingList)
		r.Delete("/{id}/archive", handlers.UnarchiveShoppingList)

		// Items (owner or edit-recipient). Static generation routes are registered
		// before the "/{itemId}" param routes.
		r.Post("/{id}/items", handlers.AddShoppingListItem)
		r.Post("/{id}/items/from-recipe/{recipeId}", handlers.AddShoppingListItemsFromRecipe)
		r.Put("/{id}/items/from-recipe/{recipeId}", handlers.ReplaceShoppingListItemsFromRecipe)
		r.Delete("/{id}/items/from-recipe/{recipeId}", handlers.RemoveShoppingListRecipe)
		r.Post("/{id}/items/from-meal-plan/{mealPlanId}", handlers.AddShoppingListItemsFromMealPlan)
		r.Put("/{id}/items/{itemId}", handlers.UpdateShoppingListItem)
		r.Delete("/{id}/items/{itemId}", handlers.RemoveShoppingListItem)

		// Manage who a shopping list is shared with (owner only).
		r.Get("/{id}/shares", handlers.ListShoppingListShares)
		r.Post("/{id}/shares", handlers.ShareShoppingList)
		r.Delete("/{id}/shares/{userId}", handlers.UnshareShoppingList)
	}
}

// buildReferences contains CRUD routes for the user's personal reusable references
// (cuisine, category, tag) used to annotate recipes.
func (router *Router) buildReferences() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/{kind}", handlers.ListReferences)
		r.Post("/{kind}", handlers.CreateReference)
		r.Put("/{kind}/{id}", handlers.UpdateReference)
		r.Delete("/{kind}/{id}", handlers.DeleteReference)
	}
}

// buildIngredients contains the shared-library read/add routes plus image reads and
// a user image upload (any user may add a FIRST image; replacing/deleting an existing
// image and renaming/deleting the entry stay admin-only).
func (router *Router) buildIngredients() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListIngredients)
		r.Post("/", handlers.CreateIngredient)
		r.Get("/{id}/images", handlers.ListIngredientImages)
		r.Post("/{id}/images", handlers.UploadIngredientImageUser)
		r.Get("/{id}/images/{imageId}", handlers.DownloadIngredientImage)
	}
}

// buildUserAccount contains profile, security and session management routes for
// the authenticated user.
func (router *Router) buildUserAccount() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.GetUserSelf)
		r.Put("/", handlers.UpdateUserSelf)
		r.Delete("/", handlers.DeleteUserSelf)
		r.Post("/logout", handlers.LogoutUser)

		// Profile picture (avatar): single-image, a new upload replaces the previous.
		r.Get("/avatar", handlers.DownloadAvatar)
		r.Post("/avatar", handlers.UploadAvatar)
		r.Delete("/avatar", handlers.DeleteAvatar)

		// Change password (authenticated).
		r.Put("/password", handlers.ChangePassword)

		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", handlers.GetUserSessions)
			r.Delete("/{jti}", handlers.RevokeUserSession)
		})
	}
}
