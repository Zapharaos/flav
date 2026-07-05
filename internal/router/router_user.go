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
		// Static route registered before the "/{id}" param route.
		r.Get("/stats", handlers.GetRecipeStats)
		r.Get("/{id}", handlers.GetRecipe)
		r.Patch("/{id}", handlers.PatchRecipe)
		r.Delete("/{id}", handlers.DeleteRecipe)

		r.Route("/{id}/images", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeImages)
			r.Post("/", handlers.UploadRecipeImage)
			r.Get("/{imageId}", handlers.DownloadRecipeImage)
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

// buildIngredients contains the shared-library read/add routes plus image reads.
// Editing/deleting ingredients and managing their images is admin-only.
func (router *Router) buildIngredients() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListIngredients)
		r.Post("/", handlers.CreateIngredient)
		r.Get("/{id}/images", handlers.ListIngredientImages)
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

		// Change password (authenticated).
		r.Put("/password", handlers.ChangePassword)

		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", handlers.GetUserSessions)
			r.Delete("/{jti}", handlers.RevokeUserSession)
		})
	}
}
