import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { AuthService } from '@core/auth';
import { CommandPaletteService } from '@core/search';
import { NotificationNavComponent } from '@pages/notifications/notification-nav.component';
import { CommandPaletteComponent } from '@shared/components/command-palette/command-palette.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

interface NavItem {
  path: string;
  icon: string;
  labelKey: string;
  adminOnly?: boolean;
}

interface NavGroup {
  labelKey: string;
  items: readonly NavItem[];
}

/** Primary app features, grouped by domain (top of the sidebar). */
const MAIN_GROUPS: readonly NavGroup[] = [
  {
    labelKey: 'nav.group.home',
    items: [{ path: '/app/dashboard', icon: 'pi pi-home', labelKey: 'nav.dashboard' }],
  },
  {
    labelKey: 'nav.group.recipes',
    items: [
      { path: '/app/recipes', icon: 'pi pi-book', labelKey: 'nav.recipes' },
      { path: '/app/favorites', icon: 'pi pi-star', labelKey: 'nav.favorites' },
      { path: '/app/collections', icon: 'pi pi-folder', labelKey: 'nav.collections' },
      { path: '/app/references', icon: 'pi pi-tags', labelKey: 'nav.references' },
    ],
  },
  {
    labelKey: 'nav.group.planning',
    items: [
      { path: '/app/wishes', icon: 'pi pi-heart', labelKey: 'nav.wishes' },
      { path: '/app/meal-plans', icon: 'pi pi-calendar', labelKey: 'nav.mealPlans' },
      { path: '/app/shopping-lists', icon: 'pi pi-shopping-cart', labelKey: 'nav.shoppingLists' },
    ],
  },
];

/** Administration & settings, pinned just above the profile footer. */
const BOTTOM_NAV: readonly NavItem[] = [
  { path: '/admin', icon: 'pi pi-shield', labelKey: 'nav.admin', adminOnly: true },
  { path: '/app/settings', icon: 'pi pi-cog', labelKey: 'nav.settings' },
];

@Component({
  selector: 'app-shell',
  imports: [
    RouterOutlet,
    RouterLink,
    RouterLinkActive,
    TranslatePipe,
    NotificationNavComponent,
    CommandPaletteComponent,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shell.component.html',
})
export class ShellComponent {
  private readonly auth = inject(AuthService);
  protected readonly palette = inject(CommandPaletteService);

  protected readonly mainGroups = MAIN_GROUPS;
  protected readonly bottomNav = computed(() =>
    BOTTOM_NAV.filter((item) => !item.adminOnly || this.auth.isAdmin()),
  );
  protected readonly user = this.auth.currentUser;
  protected readonly avatarVersion = this.auth.avatarVersion;
}
