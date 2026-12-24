import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { Skeleton } from 'primeng/skeleton';

import { NotificationsNotification, NotificationsService } from '@core/api';
import { FamiliesStore, FamilyFacade } from '@core/family';
import { LanguageService } from '@core/i18n/language.service';
import { RecipeFacade } from '@core/recipes';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { notificationLink, notificationResource } from './notification-target';
import { ShareExistingDialogComponent } from './share-existing-dialog.component';

const UNREAD_ONLY_KEY = 'notifications.unreadOnly';

const PAGE_SIZE = 25;

@Component({
  selector: 'app-notifications-page',
  imports: [DatePipe, FormsModule, TranslatePipe, ButtonModule, Paginator, ToggleSwitch, Skeleton, ShareExistingDialogComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './notifications-page.component.html',
})
export class NotificationsPageComponent implements OnInit {
  private readonly api = inject(NotificationsService);
  private readonly family = inject(FamilyFacade);
  private readonly families = inject(FamiliesStore);
  private readonly recipes = inject(RecipeFacade);
  private readonly router = inject(Router);
  protected readonly language = inject(LanguageService);

  protected readonly pageSize = PAGE_SIZE;
  protected readonly items = signal<NotificationsNotification[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  /** Persisted across sessions so the user's filter preference sticks. */
  protected unreadOnly = localStorage.getItem(UNREAD_ONLY_KEY) === 'true';

  ngOnInit(): void {
    this.load();
  }

  protected reload(): void {
    localStorage.setItem(UNREAD_ONLY_KEY, String(this.unreadOnly));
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

  /** Accept a pending family invitation carried by a `family_invited` notification. */
  protected acceptInvite(n: NotificationsNotification): void {
    if (!n.familyInvitationId) {
      return;
    }
    this.family.acceptInvitation(n.familyInvitationId).subscribe(() => {
      this.markRead(n);
      this.families.invalidate();
      this.offerExistingRecipes(n);
    });
  }

  /** The family just joined, while its member is asked about the recipes they already have. */
  protected readonly joined = signal<{ id: string; name: string; recipes: number } | null>(null);

  private offerExistingRecipes(n: NotificationsNotification): void {
    this.recipes.list({ limit: 1 }).subscribe({
      next: ({ total }) => {
        if (total && n.familyGroupId) {
          this.joined.set({ id: n.familyGroupId, name: n.familyGroupName ?? '', recipes: total });
        } else {
          this.showFamilies();
        }
      },
      error: () => this.showFamilies(),
    });
  }

  protected showFamilies(): void {
    void this.router.navigate(['/app/family']);
  }

  /** Decline a pending family invitation carried by a `family_invited` notification. */
  protected declineInvite(n: NotificationsNotification): void {
    if (!n.familyInvitationId) {
      return;
    }
    this.family.declineInvitation(n.familyInvitationId).subscribe(() => {
      this.markRead(n);
    });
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
