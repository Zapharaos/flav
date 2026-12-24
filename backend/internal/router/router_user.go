package router

import (
	"time"

	"github.com/Zapharaos/flav/backend/internal/handlers"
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

		// ── Dashboard ────────────────────────────────────────────────────────────
		// Aggregated home screen: new shared/family recipes, latest meal plan &
		// shopping list, cooking-soon entries, a random recipe, ranked suggestions,
		// wish lists and the unread-notification count — all in one call.
		r.Get("/dashboard", handlers.GetDashboard)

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

		// ── Sharing supervision ────────────────────────────────────────────────────
		// Recipient-axis, read-only view of recipe & collection sharing: "who reaches
		// what of mine, and through which grant". Overview lists every user & family;
		// the sub-routes drill into one recipient with the grant that reaches each item.
		r.Route("/sharing", func(r chi.Router) {
			r.Get("/overview", handlers.GetSharingOverview)
			r.Get("/recipients/{userId}", handlers.GetSharingWithUser)
			r.Get("/families/{familyId}", handlers.GetSharingWithFamily)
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
		// Wishes — a single flat, family-shared pool of meal wishes (recipe or free
		// text). No list container; reads unify own + family, filterable by source and
		// completion. Visibility implies mutability (any family member can tick/remove).
		r.Route("/wishes", func(r chi.Router) {
			r.Group(router.buildWishes())
		})

		// ── Family ───────────────────────────────────────────────────────────────
		// Family groups — automatic edit-permission sharing within a household.
		// A user may belong to several groups (multi-membership).
		r.Route("/families", func(r chi.Router) {
			r.Group(router.buildFamily())
		})
		// Invitation recipient actions (the caller is not yet a member, so these are
		// user-scoped, not nested under a group).
		r.Route("/invitations/{id}", func(r chi.Router) {
			r.Post("/accept", handlers.AcceptInvitation)
			r.Post("/decline", handlers.DeclineInvitation)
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
			r.Get("/{id}/activity", handlers.ListMCPTokenActivity)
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
		r.Get("/favorites", handlers.ListFavoriteRecipes)

		// The import contacts other sites: limited, so that the server cannot be used to flood them.
		r.With(limitByIP(20, time.Minute)).Post("/import", handlers.ImportRecipe)
		r.Get("/export", handlers.GetRecipesExport)
		r.Post("/export", handlers.CreateRecipesExport)

		// Discovery: unified accessible feed (own + family + shared, ?source=),
		// ranked suggestions, and the random picker used by planning UIs.
		r.Get("/authors", handlers.ListRecipeAuthors)
		r.Get("/accessible", handlers.ListAccessibleRecipes)
		r.Get("/suggestions", handlers.SuggestRecipes)
		r.Get("/random", handlers.RandomRecipe)

		// Bulk sharing over a selection (owner side). Static — before "/{id}".
		r.Post("/shares/bulk", handlers.BulkShareRecipes)
		r.Delete("/shares/bulk", handlers.BulkUnshareRecipes)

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

		// "I cooked it", outside any meal plan.
		r.Put("/cooked", handlers.MarkRecipeCooked)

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
		// Family sharing (owner only): one grant per family group. The same set is
		// also settable via the recipe's create/update `familyIds`.
		r.Route("/family-shares", func(r chi.Router) {
			r.Get("/", handlers.ListRecipeFamilyShares)
			r.Put("/", handlers.SetRecipeFamilyShares)
			r.Put("/{familyId}", handlers.ShareRecipeWithFamily)
			r.Delete("/{familyId}", handlers.UnshareRecipeFromFamily)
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

		// Static route — registered before "/{id}" to avoid param capture.
		r.Get("/authors", handlers.ListCollectionAuthors)

		// Bulk sharing over a selection (owner side). Static — before "/{id}".
		r.Post("/shares/bulk", handlers.BulkShareCollections)
		r.Delete("/shares/bulk", handlers.BulkUnshareCollections)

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
			r.Route("/family-shares", func(r chi.Router) {
				r.Get("/", handlers.ListCollectionFamilyShares)
				r.Put("/", handlers.SetCollectionFamilyShares)
				r.Put("/{familyId}", handlers.ShareCollectionWithFamily)
				r.Delete("/{familyId}", handlers.UnshareCollectionFromFamily)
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

		// Static route — registered before "/{id}" to avoid param capture.
		r.Get("/authors", handlers.ListMealPlanAuthors)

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
			r.Route("/family-shares", func(r chi.Router) {
				r.Get("/", handlers.ListMealPlanFamilyShares)
				r.Put("/", handlers.SetMealPlanFamilyShares)
				r.Put("/{familyId}", handlers.ShareMealPlanWithFamily)
				r.Delete("/{familyId}", handlers.UnshareMealPlanFromFamily)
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
		r.Get("/authors", handlers.ListShoppingListAuthors)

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
			r.Route("/family-shares", func(r chi.Router) {
				r.Get("/", handlers.ListShoppingListFamilyShares)
				r.Put("/", handlers.SetShoppingListFamilyShares)
				r.Put("/{familyId}", handlers.ShareShoppingListWithFamily)
				r.Delete("/{familyId}", handlers.UnshareShoppingListFromFamily)
			})
		})
	}
}

// buildWishes wires the flat wishes pool. Every wish is owned by its author and visible
// to the family (unless private); visibility implies mutability, so any family member can
// edit, fulfill or delete a visible wish. The to-meal-plan / to-shopping-list gateways
// turn a wish into a plan entry or shopping items (optionally marking it fulfilled).
func (router *Router) buildWishes() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListWishes)
		r.Post("/", handlers.CreateWish)

		// Static route — registered before "/{id}" to avoid param capture.
		r.Get("/authors", handlers.ListWishAuthors)

		r.Route("/{id}", func(r chi.Router) {
			r.Put("/", handlers.UpdateWish)
			r.Delete("/", handlers.DeleteWish)
			// Mark done / active again (any family member can tick it off).
			r.Put("/fulfill", handlers.FulfillWish)
			r.Delete("/fulfill", handlers.UnfulfillWish)
			// Family sharing (visible to the viewer; grants are filtered against the
			// wish author's own family groups).
			r.Route("/family-shares", func(r chi.Router) {
				r.Get("/", handlers.ListWishFamilyShares)
				r.Put("/", handlers.SetWishFamilyShares)
			})
			// Gateways to planning entities.
			r.Post("/to-meal-plan/{mealPlanId}", handlers.AddWishToMealPlan)
			r.Post("/to-shopping-list/{shoppingListId}", handlers.AddWishToShoppingList)
		})
	}
}

func (router *Router) buildFamily() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListMyFamilies)
		r.Post("/", handlers.CreateFamily)
		r.Route("/{groupId}", func(r chi.Router) {
			r.Get("/", handlers.GetFamily)
			r.Put("/", handlers.UpdateFamilyName)
			r.Delete("/", handlers.DeleteFamily)
			r.Post("/leave", handlers.LeaveFamily)
			r.Put("/share-defaults", handlers.UpdateFamilyShareDefaults)
			// Group avatar (single-image; upload/delete require admin, download is member-open).
			r.Route("/avatar", func(r chi.Router) {
				r.Get("/", handlers.DownloadFamilyAvatar)
				r.Post("/", handlers.UploadFamilyAvatar)
				r.Delete("/", handlers.DeleteFamilyAvatar)
			})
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
				r.Delete("/{id}", handlers.CancelInvitation)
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
		r.Put("/email", handlers.ChangeEmail)

		// Two-factor authentication (authenticator app + recovery codes).
		r.Route("/2fa", func(r chi.Router) {
			r.Get("/", handlers.GetTwoFactorStatus)
			r.Post("/setup", handlers.BeginTwoFactorSetup)
			r.Post("/setup/confirm", handlers.ConfirmTwoFactorSetup)
			r.Post("/disable", handlers.DisableTwoFactor)
			r.Post("/recovery-codes", handlers.RegenerateRecoveryCodes)
		})

		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", handlers.GetUserSessions)
			r.Delete("/{jti}", handlers.RevokeUserSession)
		})
	}
}
