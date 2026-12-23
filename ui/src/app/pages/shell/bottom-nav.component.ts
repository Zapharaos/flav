import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { Drawer } from 'primeng/drawer';

import { CommandPaletteService } from '@core/search';

import { MAIN_GROUPS, MOBILE_PRIMARY_PATHS, NavItem } from './shell-nav';
import { SidebarNavComponent } from './sidebar-nav.component';
import { SidebarStore } from './sidebar.store';

/**
 * The only navigation bar on a phone: the four primary features, the search and "More", a
 * drawer with the content of the desktop sidebar (every page, notifications, profile).
 * Hidden at `md`+ where the sidebar takes over.
 */
@Component({
  selector: 'app-bottom-nav',
  imports: [Drawer, RouterLink, RouterLinkActive, SidebarNavComponent, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './bottom-nav.component.html',
})
export class BottomNavComponent {
  protected readonly palette = inject(CommandPaletteService);
  protected readonly unread = inject(SidebarStore).unread;
  protected readonly menuOpen = signal(false);

  private readonly allItems = MAIN_GROUPS.flatMap((g) => g.items);

  /** The primary tabs, in the order declared by MOBILE_PRIMARY_PATHS. */
  protected readonly primary: readonly NavItem[] = MOBILE_PRIMARY_PATHS.map((path) =>
    this.allItems.find((item) => item.path === path),
  ).filter((item): item is NavItem => item != null);
}
