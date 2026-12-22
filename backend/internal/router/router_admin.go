package router

import (
	"github.com/Zapharaos/flav/backend/internal/handlers"
	"github.com/go-chi/chi/v5"
)

func (router *Router) buildAdmin() func(r chi.Router) {
	return func(r chi.Router) {
		r.Route("/security", func(r chi.Router) {
			r.Group(router.buildAdminSecurity())
		})

		r.Route("/users", func(r chi.Router) {
			r.Group(router.buildAdminUsers())
		})

		// Shared recipe libraries (ingredients, utensils): supervision +
		// moderation (rename, delete, merge, images).
		r.Route("/ingredients", func(r chi.Router) {
			r.Get("/", handlers.ListIngredientsAdmin)
			r.Get("/count", handlers.GetIngredientsCount)
			r.Get("/{id}", handlers.GetIngredientAdmin)
			r.Put("/{id}", handlers.UpdateIngredient)
			r.Delete("/{id}", handlers.DeleteIngredient)
			r.Post("/{id}/merge", handlers.MergeIngredient)
			r.Post("/{id}/images", handlers.UploadIngredientImage)
			r.Delete("/{id}/images/{imageId}", handlers.DeleteIngredientImage)
		})
		r.Route("/utensils", func(r chi.Router) {
			r.Get("/", handlers.ListUtensilsAdmin)
			r.Get("/count", handlers.GetUtensilsCount)
			r.Get("/{id}", handlers.GetUtensilAdmin)
			r.Put("/{id}", handlers.UpdateUtensil)
			r.Delete("/{id}", handlers.DeleteUtensil)
			r.Post("/{id}/merge", handlers.MergeUtensil)
			r.Post("/{id}/images", handlers.UploadUtensilImage)
			r.Delete("/{id}/images/{imageId}", handlers.DeleteUtensilImage)
		})

		// Settings changed at runtime
		r.Route("/settings", func(r chi.Router) {
			r.Put("/signup", handlers.UpdateSignupSettings)
			r.Get("/sso", handlers.GetSSOSettings)
			r.Put("/sso", handlers.UpdateSSOSettings)
		})
	}
}

func (router *Router) buildAdminSecurity() func(r chi.Router) {
	return func(r chi.Router) {
		// Permission
		r.Route("/permission", func(r chi.Router) {
			r.Group(router.buildAdminSecurityPermission())
		})

		// Role
		r.Route("/role", func(r chi.Router) {
			r.Group(router.buildAdminSecurityRole())
		})

		// Security audit trail (suspicious logins, per-user event history, country stats).
		r.Route("/audit", func(r chi.Router) {
			r.Get("/suspicious-logins", handlers.ListSuspiciousLoginsAdmin)
			r.Get("/events", handlers.ListAuditEventsAdmin)
			r.Get("/logins-by-country", handlers.GetLoginCountryStatsAdmin)
		})
	}
}

func (router *Router) buildAdminSecurityPermission() func(r chi.Router) {
	return func(r chi.Router) {
		r.Post("/", handlers.CreatePermission)
		r.Get("/", handlers.ListPermissions)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", handlers.GetPermission)
			r.Put("/", handlers.UpdatePermission)
			r.Delete("/", handlers.DeletePermission)
		})
	}
}

func (router *Router) buildAdminSecurityRole() func(r chi.Router) {
	return func(r chi.Router) {
		r.Post("/", handlers.CreateRole)
		r.Get("/", handlers.ListRoles)
		r.Get("/count", handlers.GetRolesCount)

		r.Route("/{id}", func(r chi.Router) {
			r.Get("/", handlers.GetRole)
			r.Put("/", handlers.UpdateRole)
			r.Delete("/", handlers.DeleteRole)

			// Permissions
			r.Route("/permission", func(r chi.Router) {
				r.Get("/", handlers.GetRolePermissions)
				r.Put("/", handlers.SetRolePermissions)
			})

			// Users
			r.Route("/user", func(r chi.Router) {
				r.Get("/", handlers.ListUsersForRole)
				r.Put("/", handlers.AddUsersToRole)
				r.Delete("/", handlers.RemoveUsersFromRole)
			})
		})
	}
}

func (router *Router) buildAdminUsers() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.ListUsers)
		r.Get("/count", handlers.GetUsersCount)
		r.Get("/search", handlers.SearchUsers)

		// User specific
		r.Route("/{id}", func(r chi.Router) {
			r.Group(router.buildAdminSpecificUser())
		})
	}
}

func (router *Router) buildAdminSpecificUser() func(r chi.Router) {
	return func(r chi.Router) {
		r.Get("/", handlers.GetUser)
		r.Put("/", handlers.UpdateUser)
		r.Delete("/", handlers.DeleteUser)

		// Password reset
		r.Put("/password", handlers.ResetUserPassword)

		// Two-factor authentication (lost device: there is no recovery by email)
		r.Get("/2fa", handlers.GetAdminUserTwoFactor)
		r.Delete("/2fa", handlers.DisableAdminUserTwoFactor)

		// Roles
		r.Route("/roles", func(r chi.Router) {
			r.Get("/", handlers.GetUserRoles)
			r.Put("/", handlers.SetUserRoles)
		})

		// Sessions
		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", handlers.GetAdminUserSessions)
			r.Delete("/", handlers.RevokeAdminUserSessions)
			r.Delete("/{jti}", handlers.RevokeAdminUserSession)
		})
	}
}
