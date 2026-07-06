import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { ProgressSpinner } from 'primeng/progressspinner';

import { NotificationsNotification, NotificationsService } from '@core/api';
import { notificationLink, notificationResource } from './notification-target';

const PAGE_SIZE = 25;

@Component({
  selector: 'app-notifications-page',
  imports: [DatePipe, FormsModule, TranslatePipe, ButtonModule, Paginator, ToggleSwitch, ProgressSpinner],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './notifications-page.component.html',
})
export class NotificationsPageComponent implements OnInit {
  private readonly api = inject(NotificationsService);
  private readonly router = inject(Router);

  protected readonly pageSize = PAGE_SIZE;
  protected readonly items = signal<NotificationsNotification[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected unreadOnly = false;

  ngOnInit(): void {
    this.load();
  }

  protected reload(): void {
    this.offset.set(0);
    this.load();
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  protected resource(n: NotificationsNotification): string {
    return notificationResource(n);
  }

  protected open(n: NotificationsNotification): void {
    this.markRead(n);
    const link = notificationLink(n);
    if (link) {
      void this.router.navigate(link);
    }
  }

  protected markRead(n: NotificationsNotification): void {
    if (!n.id || n.readAt) {
      return;
    }
    this.api.markNotificationRead(n.id).subscribe(() => this.load());
  }

  protected markAll(): void {
    this.api.markAllNotificationsRead().subscribe(() => this.load());
  }

  protected remove(n: NotificationsNotification): void {
    if (!n.id) {
      return;
    }
    this.api.deleteNotification(n.id).subscribe(() => this.load());
  }

  private load(): void {
    this.loading.set(true);
    this.api.listNotifications(this.unreadOnly || undefined, this.pageSize, this.offset()).subscribe({
      next: (res) => {
        this.items.set(res.items ?? []);
        this.total.set(res.total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }
}
