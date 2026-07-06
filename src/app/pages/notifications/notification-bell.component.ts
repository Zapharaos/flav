import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { NavigationEnd, Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { filter } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { Popover } from 'primeng/popover';

import { NotificationsNotification, NotificationsService } from '@core/api';
import { notificationLink, notificationResource } from './notification-target';

/** Header bell: unread badge + recent-notifications popover with deep links. */
@Component({
  selector: 'app-notification-bell',
  imports: [DatePipe, RouterLink, TranslatePipe, ButtonModule, Popover],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      type="button"
      (click)="pop.toggle($event); onOpen()"
      class="relative inline-flex items-center justify-center w-10 h-10 rounded-lg text-surface-500 hover:bg-surface-100 dark:hover:bg-surface-800">
      <i class="pi pi-bell"></i>
      @if (unread() > 0) {
        <span class="absolute top-1 right-1 min-w-[1.1rem] h-[1.1rem] px-1 rounded-full bg-red-500 text-white text-[10px] flex items-center justify-center">
          {{ unread() > 99 ? '99+' : unread() }}
        </span>
      }
    </button>

    <p-popover #pop [style]="{ width: '22rem' }">
      <div class="flex items-center justify-between mb-2">
        <span class="text-sm font-semibold">{{ 'notifications.title' | translate }}</span>
        @if (unread() > 0) {
          <button type="button" class="text-xs text-primary-500 hover:underline" (click)="markAll()">
            {{ 'notifications.markAll' | translate }}
          </button>
        }
      </div>
      <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 max-h-80 overflow-auto">
        @for (n of items(); track n.id) {
          <li
            class="flex flex-col gap-0.5 py-2.5 cursor-pointer hover:bg-surface-50 dark:hover:bg-surface-800/40 -mx-2 px-2 rounded"
            [class.opacity-60]="n.readAt"
            (click)="openNotification(n)">
            <span class="text-sm">
              <strong>{{ n.actorName || n.actorEmail }}</strong>
              {{ 'notifications.type.' + n.type | translate }}
              @if (resource(n); as res) { <em class="text-surface-500">{{ res }}</em> }
            </span>
            <span class="text-xs text-surface-400">{{ n.createdAt | date: 'short' }}</span>
          </li>
        } @empty {
          <li class="py-6 text-center text-sm text-surface-500">{{ 'notifications.empty' | translate }}</li>
        }
      </ul>
      <a routerLink="/app/notifications" class="block text-center text-xs text-primary-500 hover:underline mt-2" (click)="pop.hide()">
        {{ 'notifications.seeAll' | translate }}
      </a>
    </p-popover>
  `,
})
export class NotificationBellComponent implements OnInit {
  private readonly api = inject(NotificationsService);
  private readonly router = inject(Router);

  protected readonly unread = signal(0);
  protected readonly items = signal<NotificationsNotification[]>([]);

  ngOnInit(): void {
    this.refreshCount();
    this.router.events
      .pipe(filter((e) => e instanceof NavigationEnd))
      .subscribe(() => this.refreshCount());
  }

  protected onOpen(): void {
    this.api.listNotifications(undefined, 8, 0).subscribe((res) => this.items.set(res.items ?? []));
  }

  protected resource(n: NotificationsNotification): string {
    return notificationResource(n);
  }

  protected openNotification(n: NotificationsNotification): void {
    if (n.id && !n.readAt) {
      this.api.markNotificationRead(n.id).subscribe(() => this.refreshCount());
    }
    const link = notificationLink(n);
    if (link) {
      void this.router.navigate(link);
    }
  }

  protected markAll(): void {
    this.api.markAllNotificationsRead().subscribe(() => {
      this.unread.set(0);
      this.onOpen();
    });
  }

  private refreshCount(): void {
    this.api.countUnreadNotifications().subscribe((res) => this.unread.set(res['count'] ?? 0));
  }
}
