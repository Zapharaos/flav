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
  template: `
    <div class="flex flex-col gap-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-col gap-1">
          <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'notifications.title' | translate }}</h1>
          <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'notifications.subtitle' | translate }}</p>
        </div>
        <div class="flex items-center gap-4">
          <label class="flex items-center gap-2 text-sm text-surface-500">
            <p-toggleswitch [(ngModel)]="unreadOnly" (ngModelChange)="reload()" />
            {{ 'notifications.unreadOnly' | translate }}
          </label>
          <p-button size="small" severity="secondary" icon="pi pi-check" [label]="'notifications.markAll' | translate" (onClick)="markAll()" />
        </div>
      </header>

      @if (loading()) {
        <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
      } @else {
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 rounded-xl border border-surface-200 dark:border-surface-800">
          @for (n of items(); track n.id) {
            <li class="flex items-center gap-3 p-4" [class.bg-primary-50/40]="!n.readAt">
              <span class="inline-flex items-center justify-center w-9 h-9 rounded-full bg-surface-100 dark:bg-surface-800 shrink-0" [class.text-primary-500]="!n.readAt">
                <i class="pi pi-share-alt text-sm"></i>
              </span>
              <button type="button" class="flex flex-col items-start flex-1 min-w-0 text-left" (click)="open(n)">
                <span class="text-sm">
                  <strong>{{ n.actorName || n.actorEmail }}</strong>
                  {{ 'notifications.type.' + n.type | translate }}
                  @if (resource(n); as res) { <em class="text-surface-500">{{ res }}</em> }
                </span>
                <span class="text-xs text-surface-400">{{ n.createdAt | date: 'medium' }}</span>
              </button>
              @if (!n.readAt) {
                <p-button size="small" [text]="true" icon="pi pi-check" (onClick)="markRead(n)" />
              }
              <p-button size="small" severity="danger" [text]="true" icon="pi pi-trash" (onClick)="remove(n)" />
            </li>
          } @empty {
            <li class="py-12 text-center text-sm text-surface-500">{{ 'notifications.empty' | translate }}</li>
          }
        </ul>
        <p-paginator [rows]="pageSize" [totalRecords]="total()" [first]="offset()" (onPageChange)="onPage($event)" />
      }
    </div>
  `,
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
