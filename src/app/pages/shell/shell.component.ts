import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { AuthService } from '@core/auth';
import { CommandPaletteService } from '@core/search';
import { ThemeService } from '@core/theme/theme.service';
import { NotificationBellComponent } from '@pages/notifications/notification-bell.component';
import { CommandPaletteComponent } from '@shared/components/command-palette/command-palette.component';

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
    labelKey: 'nav.group.recipes',
    items: [
      { path: '/app/recipes', icon: 'pi pi-book', labelKey: 'nav.recipes' },
      { path: '/app/collections', icon: 'pi pi-folder', labelKey: 'nav.collections' },
      { path: '/app/shared/recipes', icon: 'pi pi-users', labelKey: 'nav.shared' },
      { path: '/app/references', icon: 'pi pi-tags', labelKey: 'nav.references' },
    ],
  },
  {
    labelKey: 'nav.group.planning',
    items: [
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
    NotificationBellComponent,
    CommandPaletteComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shell.component.html',
})
export class ShellComponent {
  private readonly auth = inject(AuthService);
  protected readonly palette = inject(CommandPaletteService);
  protected readonly theme = inject(ThemeService);

  protected readonly mainGroups = MAIN_GROUPS;
  protected readonly bottomNav = computed(() =>
    BOTTOM_NAV.filter((item) => !item.adminOnly || this.auth.isAdmin()),
  );
  protected readonly user = this.auth.currentUser;

  protected initials(first?: string, last?: string): string {
    return `${first?.[0] ?? ''}${last?.[0] ?? ''}`.toUpperCase() || '·';
  }

  /** Quick light/dark switch for the topbar (bypasses the 'system' preference). */
  protected toggleTheme(): void {
    this.theme.set(this.theme.isDark() ? 'light' : 'dark');
  }
}
