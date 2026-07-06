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
  templateUrl: './notification-bell.component.html',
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
