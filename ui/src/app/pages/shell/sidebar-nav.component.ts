import { ChangeDetectionStrategy, Component, computed, inject, output } from '@angular/core';
import { isActive, Router, RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { AuthService } from '@core/auth';
import { CommandPaletteService } from '@core/search';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

import { BOTTOM_NAV, MAIN_GROUPS, NOTIFICATIONS_NAV } from './shell-nav';
import { SidebarStore } from './sidebar.store';

/**
 * Sidebar content, shared by the desktop sidebar and the mobile drawer: search
 * launcher, collapsible groups, bottom links and profile footer.
 */
@Component({
  selector: 'app-sidebar-nav',
  imports: [RouterLink, RouterLinkActive, TranslatePipe, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'flex-1 min-h-0 flex flex-col' },
  templateUrl: './sidebar-nav.component.html',
})
export class SidebarNavComponent {
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly palette = inject(CommandPaletteService);
  protected readonly store = inject(SidebarStore);

  /** Emitted when a link or the search launcher is used, so a drawer can close. */
  readonly dismiss = output<void>();

  // The active look hangs on aria-current, not on `!` classes: styles.scss layers the
  // plain utilities, so an important one would also beat its `dark:` counterpart.
  protected readonly linkClass =
    'flex items-center gap-3 h-9 shrink-0 px-3 rounded-lg text-sm text-surface-600 dark:text-surface-400 hover:bg-surface-100 dark:hover:bg-surface-800/50 hover:text-surface-900 dark:hover:text-surface-100 aria-[current=page]:bg-primary-500/10 dark:aria-[current=page]:bg-primary-500/10 aria-[current=page]:text-primary-600 dark:aria-[current=page]:text-primary-400 aria-[current=page]:font-medium transition-colors';

  /** A group holding the active page always stays open. */
  protected readonly groups = MAIN_GROUPS.map((group) => {
    const links = group.items.map((item) => isActive(item.path, this.router));
    const active = computed(() => links.some((link) => link()));
    const open = computed(
      () => !group.labelKey || active() || !this.store.collapsed().has(group.id),
    );
    return { ...group, active, open };
  });

  protected readonly bottomNav = computed(() => [
    NOTIFICATIONS_NAV,
    ...BOTTOM_NAV.filter((item) => !item.adminOnly || this.auth.isAdmin()),
  ]);
  protected readonly notifications = NOTIFICATIONS_NAV;

  protected readonly user = this.auth.currentUser;
  protected readonly avatarVersion = this.auth.avatarVersion;

  private readonly inProfile = isActive('/app/profile', this.router);
  /** Family and Sharing live under /app/profile but have their own links above. */
  protected readonly profileActive = computed(
    () => this.inProfile() && !this.groups.some((group) => group.active()),
  );

  protected openSearch(): void {
    this.dismiss.emit();
    this.palette.open();
  }
}
