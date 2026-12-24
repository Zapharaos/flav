import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { Skeleton } from 'primeng/skeleton';
import { concatMap, last, range } from 'rxjs';

import { NotificationsNotification, NotificationsService, RecipeSharingService } from '@core/api';
import { ApiError } from '@core/auth';
import { FamiliesStore, FamilyFacade } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { RecipeFacade } from '@core/recipes';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { notificationLink, notificationResource } from './notification-target';

const UNREAD_ONLY_KEY = 'notifications.unreadOnly';

const PAGE_SIZE = 25;
/** Most recipes the server returns at once. */
const RECIPES_PER_REQUEST = 200;

@Component({
  selector: 'app-notifications-page',
  imports: [DatePipe, FormsModule, TranslatePipe, ButtonModule, Paginator, ToggleSwitch, Skeleton, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './notifications-page.component.html',
})
export class NotificationsPageComponent implements OnInit {
  private readonly api = inject(NotificationsService);
  private readonly family = inject(FamilyFacade);
  private readonly families = inject(FamiliesStore);
  private readonly recipes = inject(RecipeFacade);
  private readonly sharing = inject(RecipeSharingService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly messages = inject(MessageService);
  private readonly translate = inject(TranslateService);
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
      void this.router.navigate(['/app/family']);
      this.offerExistingRecipes(n);
    });
  }

  /** Only new recipes are shared by default: ask about the ones written before joining. */
  private offerExistingRecipes(n: NotificationsNotification): void {
    this.recipes.list({ limit: 1 }).subscribe(({ total }) => {
      if (!total || !n.familyGroupId) {
        return;
      }
      const params = { count: total, family: n.familyGroupName };
      this.confirmation.confirm({
        header: this.translate.instant('family.shareExisting.title', params),
        message: this.translate.instant('family.shareExisting.message', params),
        rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
        acceptLabel: this.translate.instant('family.shareExisting.accept'),
        rejectLabel: this.translate.instant('family.shareExisting.reject'),
        accept: () => this.shareAllRecipes(n.familyGroupId!, total),
      });
    });
  }

  private shareAllRecipes(familyId: string, total: number): void {
    range(0, Math.ceil(total / RECIPES_PER_REQUEST))
      .pipe(
        concatMap((page) =>
          this.recipes.list({ limit: RECIPES_PER_REQUEST, offset: page * RECIPES_PER_REQUEST }),
        ),
        concatMap(({ items }) =>
          this.sharing.bulkShareRecipes({
            recipeIds: (items ?? []).map((r) => r.id!),
            familyIds: [familyId],
          }),
        ),
        last(),
      )
      .subscribe({
        next: () =>
          this.messages.add({
            severity: 'success',
            summary: this.translate.instant('toast.success'),
            detail: this.translate.instant('family.shareExisting.done'),
          }),
        error: (err: ApiError) =>
          this.messages.add({
            severity: 'error',
            summary: this.translate.instant('toast.error'),
            detail: apiErrorMessage(this.translate, err),
          }),
      });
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
