package router

import (
	"github.com/Zapharaos/flav-backend/internal/handlers"
	"github.com/go-chi/chi/v5"
)

func (router *Router) buildUser() func(r chi.Router) {
	return func(r chi.Router) {
		// Profile, security and session management for the authenticated user.
		r.Route("/me", func(r chi.Router) {
			r.Group(router.buildUserAccount())
		})
		// Any authenticated user may fetch another user's avatar so it can be shown
		// next to their name (recipe authors, share recipients, …).
		r.Get("/users/{id}/avatar", handlers.DownloadUserAvatar)

		// ── Recipes ──────────────────────────────────────────────────────────────
		// Owner-scoped CRUD plus access-scoped discovery (GET /recipes/accessible,
		// /recipes/random, /recipes/suggestions support ?source=) and export. The
		// unified listing covers own + family + shared recipes; detail, editing,
		// copy and export are all access-scoped under /recipes/{id}.
		r.Route("/recipes", func(r chi.Router) {
			r.Group(router.buildRecipes())
		})
		// Whole-notebook sharing management (owner side).
		r.Route("/notebook/shares", func(r chi.Router) {
			r.Get("/", handlers.ListNotebookShares)
			r.Post("/", handlers.ShareNotebook)
			r.Delete("/{userId}", handlers.UnshareNotebook)
		})

		// ── Collections ───────────────────────────────────────────────────────────
		// Named recipe folders. GET / is a unified listing (own + family + shared,
		// filterable with ?source=). Detail, mutations and sharing are all on the
		// same /collections tree; GET /{id} and GET /{id}/recipes are access-scoped
		// (owner + family + shared).
		r.Route("/collections", func(r chi.Router) {
			r.Group(router.buildCollections())
		})

		// ── References ────────────────────────────────────────────────────────────
		// Per-user cuisine and tag taxonomy. ?scope=family on GET /{kind} unions
		// family members' references (deduplicated by name) for filter/autocomplete UIs.
		r.Route("/references", func(r chi.Router) {
			r.Route("/{kind}", func(r chi.Router) {
				r.Get("/", handlers.ListReferences)
				r.Post("/", handlers.CreateReference)
				r.Route("/{id}", func(r chi.Router) {
					r.Put("/", handlers.UpdateReference)
					r.Delete("/", handlers.DeleteReference)
				})
			})
		})

		// ── Planning ─────────────────────────────────────────────────────────────
		// Meal plans (ordered lists of recipe/free-text entries) and shopping lists
		// (free-form items, generatable from recipes/meal plans). Both are owner-
		// owned and shareable (read/edit); access is resolved per-request (owner or
		// grant), so a single tree serves owners and edit-recipients. The unified
		// list endpoints return own/family/shared together, filterable with ?source=.
		r.Route("/meal-plans", func(r chi.Router) {
			r.Group(router.buildMealPlans())
		})
		r.Route("/shopping-lists", func(r chi.Router) {
			r.Group(router.buildShoppingLists())
		})
		// Wish lists — lightweight, unplanned meal wishes, family-shared (no
		// individual sharing). A single access-scoped tree serves owners and family.
		r.Route("/wish-lists", func(r chi.Router) {
			r.Group(router.buildWishLists())
		})

		// ── Family ───────────────────────────────────────────────────────────────
		// Family groups — automatic edit-permission sharing within a household.
		r.Route("/family", func(r chi.Router) {
			r.Group(router.buildFamily())
		})

		// ── Notifications ─────────────────────────────────────────────────────────
		// In-app notifications (e.g. "X shared a recipe with you").
		r.Route("/notifications", func(r chi.Router) {
			r.Get("/", handlers.ListNotifications)
			// Static routes registered before the "/{id}" param route.
			r.Get("/unread-count", handlers.CountUnreadNotifications)
			r.Post("/read-all", handlers.MarkAllNotificationsRead)
			r.Route("/{id}", func(r chi.Router) {
				r.Post("/read", handlers.MarkNotificationRead)
				r.Delete("/", handlers.DeleteNotification)
			})
		})

		// ── Shared library ────────────────────────────────────────────────────────
		// Ingredients and utensils are app-level; any user may read and add entries.
		// Image uploads are open to all users; replacing/deleting and renaming/
		// deleting entries stay admin-only.
		r.Route("/ingredients", func(r chi.Router) {
			r.Get("/", handlers.ListIngredients)
			r.Post("/", handlers.CreateIngredient)
			r.Route("/{id}/images", func(r chi.Router) {
				r.Get("/", handlers.ListIngredientImages)
				r.Post("/", handlers.UploadIngredientImageUser)
				r.Get("/{imageId}", handlers.DownloadIngredientImage)
			})
		})
		r.Route("/utensils", func(r chi.Router) {
			r.Get("/", handlers.ListUtensils)
			r.Post("/", handlers.CreateUtensil)
			r.Route("/{id}/images", func(r chi.Router) {
				r.Get("/", handlers.ListUtensilImages)
				r.Post("/", handlers.UploadUtensilImageUser)
				r.Get("/{imageId}", handlers.DownloadUtensilImage)
			})
		})

		// ── MCP ───────────────────────────────────────────────────────────────────
		// Personal API tokens for the MCP server.
		r.Route("/mcp/tokens", func(r chi.Router) {
			r.Get("/", handlers.ListMCPTokens)
			r.Post("/", handlers.CreateMCPToken)
			r.Delete("/{id}", handlers.RevokeMCPToken)
		})
	}
}

// buildRecipes contains the CRUD, listing, discovery, stats and image routes for
// the authenticated user's recipes. All owner-scoped routes live here; recipient-
// side access is under /shared/recipes.
func (router *Router) buildRecipes() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListRecipes)
		r.Post("/", handlers.CreateRecipe)

		// Static utility routes — registered before "/{id}" to avoid param capture.
		r.Get("/vocabulary", handlers.GetRecipeVocabulary)
		r.Get("/stats", handlers.GetRecipeStats)
		r.Get("/favorites", handlers.ListFavoriteRecipes)

		// Discovery: unified accessible feed (own + family + shared, ?source=),
		// ranked suggestions, and the random picker used by planning UIs.
		r.Get("/accessible", handlers.ListAccessibleRecipes)
		r.Get("/suggestions", handlers.SuggestRecipes)
		r.Get("/random", handlers.RandomRecipe)

		r.Route("/{id}", func(r chi.Router) {
			r.Group(router.buildRecipeDetails())
		})
	}
}

func (router *Router) buildRecipeDetails() func(r chi.Router) {
	return func(r chi.Router) {
		// Per-recipe CRUD (access-scoped: owner + family + shared).
		r.Get("/", handlers.GetRecipe)
		r.Patch("/", handlers.PatchRecipe)
		r.Delete("/", handlers.DeleteRecipe)

		// Copy an accessible recipe into the viewer's own collection.
		r.Post("/copy", handlers.CopyRecipe)

		// Read-only projection scaled to a target servings count.
		r.Get("/preview", handlers.GetRecipePreview)

		// Personal favorite marker (idempotent add / no-op remove).
		r.Put("/favorite", handlers.AddFavorite)
		r.Delete("/favorite", handlers.RemoveFavorite)

		// Print-ready PDF export (access-scoped).
		r.Get("/export/pdf", handlers.ExportRecipePDF)

		// Media (images and videos).
		r.Route("/images", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeImages)
			r.Post("/", handlers.UploadRecipeImage)
			// GET /{imageId} is mounted at the router level with MediaMiddleware
			// so that <video src="...?token=..."> can stream without an
			// Authorization header; only Patch and Delete live here.
			r.Route("/{imageId}", func(r chi.Router) {
				r.Patch("/", handlers.PatchRecipeImage)
				r.Delete("/", handlers.DeleteRecipeImage)
			})
		})

		// Sharing management (owner only).
		r.Route("/shares", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeShares)
			r.Post("/", handlers.ShareRecipe)
			r.Delete("/{userId}", handlers.UnshareRecipe)
		})
	}
}

// buildCollections contains the CRUD, membership and sharing routes for the
// authenticated user's named collections (folders). GET / is the unified listing
// (own + family + shared, filterable with ?source=). All owner-scoped mutations
// live here; the recipient-side detail view is at GET /shared/collections/{id}.
func (router *Router) buildCollections() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListCollections)
		r.Post("/", handlers.CreateCollection)

		r.Route("/{id}", func(r chi.Router) {
			// Per-collection CRUD (owner only).
			r.Get("/", handlers.GetCollection)
			r.Put("/", handlers.UpdateCollection)
			r.Delete("/", handlers.DeleteCollection)

			// Recipe membership (owner only).
			r.Route("/recipes", func(r chi.Router) {
				r.Get("/", handlers.ListCollectionRecipes)
				r.Put("/{recipeId}", handlers.AddRecipeToCollection)
				r.Delete("/{recipeId}", handlers.RemoveRecipeFromCollection)
			})

			// Sharing management (owner only).
			r.Route("/shares", func(r chi.Router) {
				r.Get("/", handlers.ListCollectionShares)
				r.Post("/", handlers.ShareCollection)
				r.Delete("/{userId}", handlers.UnshareCollection)
			})
		})
	}
}

// buildMealPlans contains the CRUD, entry and sharing routes for meal plans. CRUD
// and sharing management are owner-scoped; detail reads and entry mutations are
// access-scoped (owner or a matching share, edit required to mutate).
func (router *Router) buildMealPlans() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListMealPlans)
		r.Post("/", handlers.CreateMealPlan)

		r.Route("/{id}", func(r chi.Router) {
			// Per-plan CRUD (owner only for mutations).
			r.Get("/", handlers.GetMealPlan)
			r.Put("/", handlers.UpdateMealPlan)
			r.Delete("/", handlers.DeleteMealPlan)

			// Archive / restore (owner only).
			r.Put("/archive", handlers.ArchiveMealPlan)
			r.Delete("/archive", handlers.UnarchiveMealPlan)

			// Ordered entries (owner or edit-recipient).
			r.Route("/entries", func(r chi.Router) {
				r.Post("/", handlers.AddMealPlanEntry)
				r.Route("/{entryId}", func(r chi.Router) {
					r.Put("/", handlers.UpdateMealPlanEntry)
					r.Put("/status", handlers.PatchMealPlanEntry)
					r.Delete("/", handlers.RemoveMealPlanEntry)
				})
			})

			// Sharing management (owner only).
			r.Route("/shares", func(r chi.Router) {
				r.Get("/", handlers.ListMealPlanShares)
				r.Post("/", handlers.ShareMealPlan)
				r.Delete("/{userId}", handlers.UnshareMealPlan)
			})
		})
	}
}

// buildShoppingLists contains the CRUD, item, generation and sharing routes for
// shopping lists. CRUD and sharing management are owner-scoped; item mutations and
// generation are access-scoped (owner or a matching edit share).
func (router *Router) buildShoppingLists() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListShoppingLists)
		r.Post("/", handlers.CreateShoppingList)
		// One-shot creation from a meal plan (static, registered before "/{id}").
		r.Post("/from-meal-plan/{mealPlanId}", handlers.CreateShoppingListFromMealPlan)

		r.Route("/{id}", func(r chi.Router) {
			// Per-list CRUD (owner only for mutations).
			r.Get("/", handlers.GetShoppingList)
			r.Put("/", handlers.UpdateShoppingList)
			r.Delete("/", handlers.DeleteShoppingList)

			// Archive / restore (owner only).
			r.Put("/archive", handlers.ArchiveShoppingList)
			r.Delete("/archive", handlers.UnarchiveShoppingList)

			// Items (owner or edit-recipient). Static generation routes registered
			// before "/{itemId}" to avoid param capture.
			r.Route("/items", func(r chi.Router) {
				r.Post("/", handlers.AddShoppingListItem)
				r.Post("/from-recipe/{recipeId}", handlers.AddShoppingListItemsFromRecipe)
				r.Put("/from-recipe/{recipeId}", handlers.ReplaceShoppingListItemsFromRecipe)
				r.Delete("/from-recipe/{recipeId}", handlers.RemoveShoppingListRecipe)
				r.Post("/from-meal-plan/{mealPlanId}", handlers.AddShoppingListItemsFromMealPlan)
				r.Route("/{itemId}", func(r chi.Router) {
					r.Put("/", handlers.UpdateShoppingListItem)
					r.Delete("/", handlers.RemoveShoppingListItem)
				})
			})

			// Sharing management (owner only).
			r.Route("/shares", func(r chi.Router) {
				r.Get("/", handlers.ListShoppingListShares)
				r.Post("/", handlers.ShareShoppingList)
				r.Delete("/{userId}", handlers.UnshareShoppingList)
			})
		})
	}
}

// buildWishLists wires the wish-list routes. Wish lists are user-owned and shared with
// the owner's family only (no individual sharing): a single access-scoped tree serves
// owners and family co-members (who hold implicit edit access). The to-meal-plan /
// to-shopping-list gateways turn a wish into a plan entry or shopping items in one call.
func (router *Router) buildWishLists() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListWishLists)
		r.Post("/", handlers.CreateWishList)

		r.Route("/{id}", func(r chi.Router) {
			// Per-list CRUD (owner only for mutations).
			r.Get("/", handlers.GetWishList)
			r.Put("/", handlers.UpdateWishList)
			r.Delete("/", handlers.DeleteWishList)

			// Archive / restore (owner only).
			r.Put("/archive", handlers.ArchiveWishList)
			r.Delete("/archive", handlers.UnarchiveWishList)

			// Items (owner or family). Static gateway routes registered before
			// "/{itemId}" to avoid param capture.
			r.Route("/items", func(r chi.Router) {
				r.Post("/", handlers.AddWishListItem)
				r.Route("/{itemId}", func(r chi.Router) {
					r.Put("/", handlers.UpdateWishListItem)
					r.Delete("/", handlers.RemoveWishListItem)
					// Mark done / active again (any family member can tick it off).
					r.Put("/fulfill", handlers.FulfillWishListItem)
					r.Delete("/fulfill", handlers.UnfulfillWishListItem)
					// Gateways to planning entities.
					r.Post("/to-meal-plan/{mealPlanId}", handlers.AddWishToMealPlan)
					r.Post("/to-shopping-list/{shoppingListId}", handlers.AddWishToShoppingList)
				})
			})
		})
	}
}

func (router *Router) buildFamily() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.GetMyFamily)
		r.Post("/", handlers.CreateFamily)
		r.Put("/", handlers.UpdateFamilyName)
		r.Delete("/", handlers.DeleteFamily)
		r.Post("/leave", handlers.LeaveFamily)
		r.Route("/members", func(r chi.Router) {
			r.Get("/", handlers.ListFamilyMembers)
			r.Route("/{userId}", func(r chi.Router) {
				r.Delete("/", handlers.RemoveFamilyMember)
				r.Put("/role", handlers.PromoteFamilyMember)
			})
		})
		r.Route("/invitations", func(r chi.Router) {
			r.Get("/", handlers.ListFamilyInvitations)
			r.Post("/", handlers.InviteToFamily)
			r.Route("/{id}", func(r chi.Router) {
				r.Delete("/", handlers.CancelInvitation)
				r.Post("/accept", handlers.AcceptInvitation)
				r.Post("/decline", handlers.DeclineInvitation)
			})
		})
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
		r.Route("/avatar", func(r chi.Router) {
			r.Get("/", handlers.DownloadAvatar)
			r.Post("/", handlers.UploadAvatar)
			r.Delete("/", handlers.DeleteAvatar)
		})

		// Change password (authenticated).
		r.Put("/password", handlers.ChangePassword)

		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", handlers.GetUserSessions)
			r.Delete("/{jti}", handlers.RevokeUserSession)
		})
	}
}
