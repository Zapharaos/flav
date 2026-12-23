import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { PERM } from '@core/admin';
import { AuthService } from '@core/auth';

interface AdminLink {
  path: string;
  label: string;
  icon: string;
  /** Needed to see the link; none for the overview, whose blocks have their own. */
  permission?: string;
}

const GROUPS: { label: string; links: AdminLink[] }[] = [
  {
    label: 'admin.nav.general',
    links: [{ path: '/admin', label: 'admin.overview.title', icon: 'pi-th-large' }],
  },
  {
    label: 'admin.nav.access',
    links: [
      { path: '/admin/users', label: 'admin.users.title', icon: 'pi-users', permission: PERM.users.list },
      { path: '/admin/security/roles', label: 'admin.roles.title', icon: 'pi-key', permission: PERM.roles.list },
      { path: '/admin/security/permissions', label: 'admin.permissions.title', icon: 'pi-lock', permission: PERM.permissions.list },
      { path: '/admin/sso', label: 'admin.sso.title', icon: 'pi-sign-in', permission: PERM.settings.read },
    ],
  },
  {
    label: 'admin.nav.data',
    links: [
      { path: '/admin/ingredients', label: 'admin.library.ingredients.title', icon: 'pi-box', permission: PERM.ingredients.list },
      { path: '/admin/utensils', label: 'admin.library.utensils.title', icon: 'pi-wrench', permission: PERM.utensils.list },
    ],
  },
  {
    label: 'admin.nav.system',
    links: [{ path: '/admin/audit', label: 'admin.audit.title', icon: 'pi-history', permission: PERM.audit.read }],
  },
];

/** Admin shell: page header, grouped side navigation (a scrollable row on small screens) and the outlet. */
@Component({
  selector: 'app-admin-layout',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-8 max-md:gap-4">
      <header class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'admin.title' | translate }}</h1>
        <p class="max-md:hidden text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'admin.subtitle' | translate }}</p>
      </header>

      <div class="grid grid-cols-1 lg:grid-cols-[13rem_minmax(0,1fr)] gap-6 lg:gap-10 items-start">
        <nav
          [attr.aria-label]="'admin.title' | translate"
          class="flex lg:flex-col gap-1 lg:gap-5 min-w-0 overflow-x-auto lg:sticky lg:top-6 pb-1 lg:pb-0 border-b lg:border-b-0 border-surface-200 dark:border-surface-800">
          @for (group of groups(); track group.label) {
            <div class="flex lg:flex-col gap-1 lg:gap-0.5">
              <span class="hidden lg:block px-3 pb-1 text-xs font-medium uppercase tracking-wide text-surface-400">{{ group.label | translate }}</span>
              @for (link of group.links; track link.path) {
                <a
                  [routerLink]="link.path"
                  routerLinkActive="!bg-primary-500/10 !text-primary-600 dark:!text-primary-400 font-medium"
                  [routerLinkActiveOptions]="{ exact: link.path === '/admin' }"
                  ariaCurrentWhenActive="page"
                  class="flex items-center gap-2.5 px-3 py-2 rounded-lg text-sm text-surface-600 dark:text-surface-300 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors whitespace-nowrap">
                  <i class="pi text-sm" [class]="link.icon" aria-hidden="true"></i>
                  {{ link.label | translate }}
                </a>
              }
            </div>
          }
        </nav>

        <div class="min-w-0">
          <router-outlet />
        </div>
      </div>
    </div>
  `,
})
export class AdminLayoutComponent {
  private readonly auth = inject(AuthService);

  protected readonly groups = computed(() =>
    GROUPS.map((group) => ({
      ...group,
      links: group.links.filter((l) => !l.permission || this.auth.hasPermission(l.permission)),
    })).filter((group) => group.links.length),
  );
}
