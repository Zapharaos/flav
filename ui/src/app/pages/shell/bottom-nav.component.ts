import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { CommandPaletteService } from '@core/search';

import { MAIN_GROUPS, MOBILE_PRIMARY_PATHS, NavItem, NOTIFICATIONS_NAV } from './shell-nav';
import { SidebarStore } from './sidebar.store';

/**
 * Mobile-only bottom tab bar: the four primary features, notifications and a
 * search action, icon + tiny label. Secondary navigation and profile live in the topbar burger
 * menu ({@link MobileMenuComponent}). Hidden at `md`+ where the sidebar takes over.
 */
@Component({
  selector: 'app-bottom-nav',
  imports: [RouterLink, RouterLinkActive, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './bottom-nav.component.html',
})
export class BottomNavComponent {
  protected readonly palette = inject(CommandPaletteService);
  protected readonly unread = inject(SidebarStore).unread;
  protected readonly notifications = NOTIFICATIONS_NAV;

  private readonly allItems = MAIN_GROUPS.flatMap((g) => g.items);

  /** The primary tabs, in the order declared by MOBILE_PRIMARY_PATHS, then notifications. */
  protected readonly primary: readonly NavItem[] = [
    ...MOBILE_PRIMARY_PATHS.map((path) => this.allItems.find((item) => item.path === path)),
    NOTIFICATIONS_NAV,
  ].filter((item): item is NavItem => item != null);
}
