import { Routes } from '@angular/router';

import { adminGuard } from '@core/admin';
import { authGuard, guestGuard, landingGuard } from '@core/auth';
import { unsavedChangesGuard } from '@shared/utils/unsaved-changes.guard';

export const routes: Routes = [
  {
    path: '',
    pathMatch: 'full',
    canActivate: [landingGuard],
    loadComponent: () =>
      import('@pages/landing/landing.component').then((m) => m.LandingComponent),
  },
  {
    path: 'login',
    canActivate: [guestGuard],
    loadComponent: () => import('@pages/auth/login/login.component').then((m) => m.LoginComponent),
  },
  {
    path: 'register',
    canActivate: [guestGuard],
    loadComponent: () =>
      import('@pages/auth/register/register.component').then((m) => m.RegisterComponent),
  },
  {
    path: 'auth/callback',
    loadComponent: () =>
      import('@pages/auth/sso-callback/sso-callback.component').then((m) => m.SsoCallbackComponent),
  },
  {
    // Authenticated shell (sidebar) hosting both the user area and the admin panel.
    path: '',
    canActivate: [authGuard],
    loadComponent: () => import('@pages/shell/shell.component').then((m) => m.ShellComponent),
    children: [
      {
        path: 'app/dashboard',
        loadComponent: () =>
          import('@pages/dashboard/dashboard.component').then((m) => m.DashboardComponent),
      },
      {
        path: 'app/profile',
        loadComponent: () =>
          import('@pages/profile/profile-layout.component').then((m) => m.ProfileLayoutComponent),
        children: [
          {
            path: 'account',
            loadComponent: () =>
              import('@pages/profile/account/account.component').then((m) => m.AccountComponent),
          },
          {
            path: 'security',
            loadComponent: () =>
              import('@pages/profile/security/security.component').then(
                (m) => m.ProfileSecurityComponent,
              ),
          },
          {
            path: 'security/email',
            loadComponent: () =>
              import('@pages/profile/security/change-email.component').then(
                (m) => m.ChangeEmailComponent,
              ),
          },
          {
            path: 'security/password',
            loadComponent: () =>
              import('@pages/profile/security/change-password.component').then(
                (m) => m.ChangePasswordComponent,
              ),
          },
          {
            path: 'security/two-factor',
            loadComponent: () =>
              import('@pages/profile/security/two-factor-setup.component').then(
                (m) => m.TwoFactorSetupComponent,
              ),
          },
          {
            path: 'sessions',
            loadComponent: () =>
              import('@pages/profile/sessions/sessions.component').then(
                (m) => m.ProfileSessionsComponent,
              ),
          },
          {
            path: 'mcp',
            loadComponent: () =>
              import('@pages/profile/mcp/mcp-tokens.component').then(
                (m) => m.ProfileMcpTokensComponent,
              ),
          },
          // Old addresses, still in links people kept.
          { path: 'family', pathMatch: 'full', redirectTo: '/app/family' },
          { path: 'family/:groupId', redirectTo: '/app/family/:groupId' },
          { path: 'sharing', redirectTo: '/app/sharing' },
          { path: '', pathMatch: 'full', redirectTo: 'account' },
        ],
      },
      {
        path: 'app/family',
        loadComponent: () =>
          import('@pages/family/family-page.component').then((m) => m.FamilyPageComponent),
      },
      {
        path: 'app/family/:groupId',
        loadComponent: () =>
          import('@pages/family/family-detail.component').then((m) => m.FamilyDetailComponent),
      },
      {
        path: 'app/sharing',
        loadComponent: () =>
          import('@pages/sharing/sharing-overview.component').then(
            (m) => m.SharingOverviewComponent,
          ),
      },
      {
        path: 'app/recipes',
        loadComponent: () =>
          import('@pages/recipes/recipes-list.component').then((m) => m.RecipesListComponent),
      },
      {
        path: 'app/recipes/new',
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () =>
          import('@pages/recipes/recipe-form.component').then((m) => m.RecipeFormComponent),
      },
      {
        path: 'app/favorites',
        data: { favorites: true },
        loadComponent: () =>
          import('@pages/recipes/recipes-list.component').then((m) => m.RecipesListComponent),
      },
      {
        path: 'app/recipes/:id',
        loadComponent: () =>
          import('@pages/recipes/recipe-detail.component').then((m) => m.RecipeDetailComponent),
      },
      {
        path: 'app/recipes/:id/preview',
        loadComponent: () =>
          import('@pages/recipes/recipe-preview.component').then((m) => m.RecipePreviewComponent),
      },
      {
        path: 'app/recipes/:id/edit',
        canDeactivate: [unsavedChangesGuard],
        loadComponent: () =>
          import('@pages/recipes/recipe-form.component').then((m) => m.RecipeFormComponent),
      },
      {
        path: 'app/references',
        loadComponent: () =>
          import('@pages/recipes/references-manager.component').then(
            (m) => m.ReferencesManagerComponent,
          ),
      },
      {
        path: 'app/collections',
        loadComponent: () =>
          import('@pages/collections/collections-list.component').then(
            (m) => m.CollectionsListComponent,
          ),
      },
      {
        path: 'app/collections/:id',
        loadComponent: () =>
          import('@pages/collections/collection-detail.component').then(
            (m) => m.CollectionDetailComponent,
          ),
      },
      {
        path: 'app/meal-plans',
        loadComponent: () =>
          import('@pages/meal-plans/meal-plans-list.component').then((m) => m.MealPlansListComponent),
      },
      {
        path: 'app/meal-plans/:id',
        loadComponent: () =>
          import('@pages/meal-plans/meal-plan-detail.component').then((m) => m.MealPlanDetailComponent),
      },
      {
        path: 'app/shopping-lists',
        loadComponent: () =>
          import('@pages/shopping-lists/shopping-lists-list.component').then(
            (m) => m.ShoppingListsListComponent,
          ),
      },
      {
        path: 'app/shopping-lists/:id',
        loadComponent: () =>
          import('@pages/shopping-lists/shopping-list-detail.component').then(
            (m) => m.ShoppingListDetailComponent,
          ),
      },
      {
        path: 'app/wishes',
        loadComponent: () =>
          import('@pages/wishes/wishes-list.component').then((m) => m.WishesListComponent),
      },
      {
        path: 'app/notifications',
        loadComponent: () =>
          import('@pages/notifications/notifications-page.component').then(
            (m) => m.NotificationsPageComponent,
          ),
      },
      {
        path: 'app/help',
        loadComponent: () => import('@pages/help/help.component').then((m) => m.HelpComponent),
      },
      {
        path: 'app/help/:page',
        loadComponent: () => import('@pages/help/help.component').then((m) => m.HelpComponent),
      },
      {
        path: 'app/settings',
        loadComponent: () =>
          import('@pages/settings/settings.component').then((m) => m.SettingsComponent),
      },
      {
        path: 'admin',
        canActivate: [adminGuard],
        loadComponent: () =>
          import('@pages/admin/admin-layout.component').then((m) => m.AdminLayoutComponent),
        children: [
          {
            path: 'users',
            loadComponent: () =>
              import('@pages/admin/users/users-list.component').then((m) => m.UsersListComponent),
          },
          {
            path: 'users/:id',
            loadComponent: () =>
              import('@pages/admin/users/user-detail.component').then((m) => m.UserDetailComponent),
          },
          {
            path: 'ingredients',
            data: { kind: 'ingredients' },
            loadComponent: () =>
              import('@pages/admin/libraries/library-list.component').then((m) => m.LibraryListComponent),
          },
          {
            path: 'ingredients/:id',
            data: { kind: 'ingredients' },
            loadComponent: () =>
              import('@pages/admin/libraries/library-detail.component').then(
                (m) => m.LibraryDetailComponent,
              ),
          },
          {
            path: 'utensils',
            data: { kind: 'utensils' },
            loadComponent: () =>
              import('@pages/admin/libraries/library-list.component').then((m) => m.LibraryListComponent),
          },
          {
            path: 'utensils/:id',
            data: { kind: 'utensils' },
            loadComponent: () =>
              import('@pages/admin/libraries/library-detail.component').then(
                (m) => m.LibraryDetailComponent,
              ),
          },
          {
            path: 'security',
            children: [
              {
                path: 'roles',
                loadComponent: () =>
                  import('@pages/admin/security/roles-list.component').then(
                    (m) => m.RolesListComponent,
                  ),
              },
              {
                path: 'roles/:id',
                loadComponent: () =>
                  import('@pages/admin/security/role-detail.component').then(
                    (m) => m.RoleDetailComponent,
                  ),
              },
              {
                path: 'permissions',
                loadComponent: () =>
                  import('@pages/admin/security/permissions-list.component').then(
                    (m) => m.PermissionsListComponent,
                  ),
              },
              { path: '', pathMatch: 'full', redirectTo: 'roles' },
            ],
          },
          {
            path: 'sso',
            loadComponent: () =>
              import('@pages/admin/sso/sso.component').then((m) => m.AdminSsoComponent),
          },
          {
            path: 'audit',
            loadComponent: () =>
              import('@pages/admin/audit/audit.component').then((m) => m.AdminAuditComponent),
          },
          {
            path: '',
            pathMatch: 'full',
            loadComponent: () =>
              import('@pages/admin/overview/overview.component').then((m) => m.AdminOverviewComponent),
          },
        ],
      },
    ],
  },
  { path: '**', redirectTo: 'app/dashboard' },
];
