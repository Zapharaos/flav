import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { Drawer } from 'primeng/drawer';

import { AuthService } from '@core/auth';
import { NotificationNavComponent } from '@pages/notifications/notification-nav.component';

import { BOTTOM_NAV, MAIN_GROUPS, MOBILE_PRIMARY_PATHS, NavItem } from './shell-nav';

/**
 * Mobile-only bottom tab bar. Surfaces the four primary features plus a "More"
 * tab that opens a bottom drawer with the remaining navigation. Hidden at `md`+
 * where the sidebar takes over.
 */
@Component({
  selector: 'app-bottom-nav',
  imports: [
    RouterLink,
    RouterLinkActive,
    TranslatePipe,
    Drawer,
    NotificationNavComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './bottom-nav.component.html',
})
export class BottomNavComponent {
  private readonly auth = inject(AuthService);

  private readonly allItems = MAIN_GROUPS.flatMap((g) => g.items);

  /** The four primary tabs, in the order declared by MOBILE_PRIMARY_PATHS. */
  protected readonly primary: readonly NavItem[] = MOBILE_PRIMARY_PATHS.map(
    (path) => this.allItems.find((item) => item.path === path),
  ).filter((item): item is NavItem => item != null);

  /** Everything not surfaced as a primary tab, shown in the "More" drawer. */
  protected readonly moreItems = computed<readonly NavItem[]>(() => [
    ...this.allItems.filter((item) => !MOBILE_PRIMARY_PATHS.includes(item.path)),
    ...BOTTOM_NAV.filter((item) => !item.adminOnly || this.auth.isAdmin()),
  ]);

  protected readonly moreOpen = signal(false);
}
