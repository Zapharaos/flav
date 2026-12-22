import { DestroyRef, inject, Injectable, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter, startWith } from 'rxjs/operators';

import { NotificationsService } from '@core/api';

const COLLAPSED_KEY = 'flav_nav_collapsed';

/**
 * Navigation state shared by the desktop sidebar, the mobile drawer and the bottom
 * bar. Provided by ShellComponent, so it never outlives the signed-in session.
 */
@Injectable()
export class SidebarStore {
  private readonly api = inject(NotificationsService);
  private readonly destroyRef = inject(DestroyRef);

  /** Unread notifications, refreshed on every navigation. */
  readonly unread = signal(0);

  /** Ids of the groups the user collapsed. */
  readonly collapsed = signal(readCollapsed());

  constructor() {
    inject(Router)
      .events.pipe(
        filter((e) => e instanceof NavigationEnd),
        startWith(null),
        takeUntilDestroyed(),
      )
      .subscribe(() => this.refreshUnread());
  }

  toggle(groupId: string): void {
    const next = new Set(this.collapsed());
    if (!next.delete(groupId)) {
      next.add(groupId);
    }
    this.collapsed.set(next);
    try {
      localStorage.setItem(COLLAPSED_KEY, JSON.stringify([...next]));
    } catch {
      // Storage unavailable (private mode, quota): kept for this session only.
    }
  }

  private refreshUnread(): void {
    this.api
      .countUnreadNotifications()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((res) => this.unread.set(unreadFrom(res)));
  }
}

function readCollapsed(): ReadonlySet<string> {
  try {
    return new Set<string>(JSON.parse(localStorage.getItem(COLLAPSED_KEY) ?? '[]'));
  } catch {
    return new Set();
  }
}

/**
 * The unread-count endpoint returns a single-entry `{ key: number }` map, but the
 * key name has varied (`count` / `unread` / `unreadCount`). Read the known keys
 * first, then fall back to the map's only numeric value so the badge is resilient
 * to the exact field name.
 */
function unreadFrom(res: { [key: string]: number }): number {
  return res['count'] ?? res['unread'] ?? res['unreadCount'] ?? Object.values(res ?? {})[0] ?? 0;
}
