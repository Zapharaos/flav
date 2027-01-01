import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { Skeleton } from 'primeng/skeleton';
import { ToggleSwitch } from 'primeng/toggleswitch';

import {
  FamilyFamilyGroupDetail,
  FamilyFamilyInvitation,
  FamilyFamilyMember,
  FamilyShareDefaults,
} from '@core/api';
import { FamiliesStore, FamilyFacade } from '@core/family';
import { ImageCache } from '@core/images/image-cache.service';
import { LanguageService } from '@core/i18n/language.service';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';
import { FamilyRoleBadgeComponent } from '@shared/components/family-role-badge/family-role-badge.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { RecipeFacade } from '@core/recipes';
import { ShareExistingDialogComponent } from '../notifications/share-existing-dialog.component';

/**
 * One family group: name, members (with admin controls), pending invitations and
 * an invite-by-email form. Admin-only actions are gated on the caller's own role
 * within this group. Leaving or disbanding returns to the group list.
 */
@Component({
  selector: 'app-family-detail',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    InputText,
    Skeleton,
    ToggleSwitch,
    FamilyAvatarComponent,
    FamilyRoleBadgeComponent,
    UserAvatarComponent,
    ShareExistingDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './family-detail.component.html',
})
export class FamilyDetailComponent implements OnInit {
  private readonly facade = inject(FamilyFacade);
  private readonly store = inject(FamiliesStore);
  private readonly recipes = inject(RecipeFacade);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly language = inject(LanguageService);
  private readonly images = inject(ImageCache);

  /** Bound from the `:groupId` route param via `withComponentInputBinding`. */
  readonly groupId = input.required<string>();

  protected readonly loading = signal(true);
  /** Null once loaded when the group does not exist or the user is not a member (404). */
  protected readonly family = signal<FamilyFamilyGroupDetail | null>(null);
  protected readonly busy = signal(false);
  /** How many recipes the user has; sharing them is offered only when there are some. */
  protected readonly recipeCount = signal(0);
  protected readonly shareExistingOpen = signal(false);

  protected readonly inviteEmail = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, Validators.email],
  });
  protected editingName = false;
  protected renameValue = '';

  private readonly currentUserId = computed(() => this.auth.currentUser()?.id);

  /** True when the current user administers this group (owner or admin). */
  protected readonly isAdmin = computed(() => {
    const uid = this.currentUserId();
    return (this.family()?.members ?? []).some(
      (m) => m.userId === uid && (m.role === 'admin' || m.role === 'owner'),
    );
  });

  ngOnInit(): void {
    this.load();
    this.recipes.list({ limit: 1 }).subscribe(({ total }) => this.recipeCount.set(total ?? 0));
    // The message is about the address that was submitted; retyping invalidates it.
    this.inviteEmail.valueChanges.subscribe(() => this.inviteError.set(null));
  }

  private load(): void {
    this.loading.set(true);
    this.facade.getFamily(this.groupId()).subscribe({
      next: (f) => {
        this.family.set(f);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        if (err?.status !== 404) {
          this.error(err);
        }
        this.family.set(null);
        this.loading.set(false);
      },
    });
  }

  /** Membership changed, so the cached group list feeding the family selectors is stale. */
  private backToList(): void {
    this.store.invalidate();
    void this.router.navigate(['/app/family']);
  }

  /** Invitation expiry, in the active locale (the `date` pipe was stuck on en-US). */
  protected formatExpires(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '';
  }

  protected isSelf(m: FamilyFamilyMember): boolean {
    return m.userId === this.currentUserId();
  }

  // ── Group avatar (admin only for upload/removal) ──────────────────────────
  protected readonly uploadingAvatar = signal(false);
  /** Bumped after an upload/removal so <app-family-avatar> re-fetches. */
  protected readonly avatarVersion = signal(0);

  /** Handle a file picked from the hidden <input type="file">. */
  protected onAvatarSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = ''; // allow re-selecting the same file later
    if (!file || this.uploadingAvatar()) {
      return;
    }
    this.uploadingAvatar.set(true);
    this.facade.uploadAvatar(this.groupId(), file).subscribe({
      next: () => {
        this.uploadingAvatar.set(false);
        this.afterAvatarChange('family.toast.avatarUpdated');
      },
      error: (err: ApiError) => {
        this.uploadingAvatar.set(false);
        this.error(err);
      },
    });
  }

  protected removeAvatar(): void {
    if (this.uploadingAvatar()) {
      return;
    }
    this.uploadingAvatar.set(true);
    this.facade.deleteAvatar(this.groupId()).subscribe({
      next: () => {
        this.uploadingAvatar.set(false);
        this.afterAvatarChange('family.toast.avatarRemoved');
      },
      error: (err: ApiError) => {
        this.uploadingAvatar.set(false);
        this.error(err);
      },
    });
  }

  /**
   * Refetch the group so `avatarKey` reflects the server, bump the version so the
   * avatar re-downloads, and invalidate the cached list the group cards read from.
   */
  private afterAvatarChange(toastKey: string): void {
    this.images.drop(`family:${this.groupId()}:`);
    this.avatarVersion.update((v) => v + 1);
    this.store.invalidate();
    this.toast(toastKey);
    this.load();
  }

  /** Saved at once, like the switches of the settings. */
  protected setShareDefaults(change: FamilyShareDefaults): void {
    const f = { ...this.family()!, ...change };
    this.family.set(f);
    this.facade
      .setShareDefaults(this.groupId(), {
        shareRecipes: f.shareRecipes,
        sharePlanning: f.sharePlanning,
      })
      .subscribe({
        next: () => this.store.invalidate(),
        error: (err: ApiError) => {
          this.error(err);
          this.load();
        },
      });
  }

  protected startRename(): void {
    this.renameValue = this.family()?.name ?? '';
    this.editingName = true;
  }

  protected cancelRename(): void {
    this.editingName = false;
  }

  protected saveRename(): void {
    const name = this.renameValue.trim();
    if (!name || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.facade.renameFamily(this.groupId(), name).subscribe({
      next: () => {
        this.busy.set(false);
        this.editingName = false;
        this.family.update((f) => (f ? { ...f, name } : f));
        this.toast('family.toast.renamed');
      },
      error: (err: ApiError) => this.fail(err),
    });
  }

  /**
   * Field-level invite failures: 409 (already invited or already a member) and 404
   * (no such account) are about the address the user just typed, so they belong
   * next to the input rather than in a toast.
   */
  protected readonly inviteError = signal<string | null>(null);

  protected invite(): void {
    if (this.inviteEmail.invalid || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.inviteError.set(null);
    this.facade.invite(this.groupId(), this.inviteEmail.value.trim()).subscribe({
      next: () => {
        this.busy.set(false);
        this.inviteEmail.reset();
        this.toast('family.toast.invited');
        this.load();
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        if (err?.status === 409 || err?.status === 404) {
          const fallback =
            err.status === 409 ? 'family.inviteConflict' : 'family.inviteNotFound';
          this.inviteError.set(apiErrorMessage(this.translate, err, fallback));
          return;
        }
        this.error(err);
      },
    });
  }

  protected cancelInvitation(inv: FamilyFamilyInvitation): void {
    if (!inv.id) {
      return;
    }
    this.facade.cancelInvitation(this.groupId(), inv.id).subscribe({
      next: () => this.load(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected promote(m: FamilyFamilyMember): void {
    this.setRole(m, 'admin');
  }

  protected demote(m: FamilyFamilyMember): void {
    this.setRole(m, 'member');
  }

  private setRole(m: FamilyFamilyMember, role: 'admin' | 'member'): void {
    if (!m.userId) {
      return;
    }
    this.facade.setMemberRole(this.groupId(), m.userId, role).subscribe({
      next: () => this.load(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected removeMember(m: FamilyFamilyMember): void {
    if (!m.userId) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('family.removeConfirmHeader'),
      message: this.translate.instant('family.removeConfirm', {
        name: m.userName || m.userEmail,
      }),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.remove'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => {
        this.facade.removeMember(this.groupId(), m.userId!).subscribe({
          next: () => this.load(),
          error: (err: ApiError) => this.error(err),
        });
      },
    });
  }

  protected confirmLeave(): void {
    this.confirmation.confirm({
      header: this.translate.instant('family.leaveConfirmHeader'),
      message: this.translate.instant('family.leaveConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('family.leave'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => {
        this.facade.leaveFamily(this.groupId()).subscribe({
          next: () => {
            this.toast('family.toast.left');
            this.backToList();
          },
          // 400 = last admin: surface the backend message so the user promotes someone first.
          error: (err: ApiError) => this.error(err),
        });
      },
    });
  }

  protected confirmDisband(): void {
    this.confirmation.confirm({
      header: this.translate.instant('family.disbandConfirmHeader'),
      message: this.translate.instant('family.disbandConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('family.disband'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => {
        this.facade.disbandFamily(this.groupId()).subscribe({
          next: () => {
            this.toast('family.toast.disbanded');
            this.backToList();
          },
          error: (err: ApiError) => this.error(err),
        });
      },
    });
  }

  private fail(err: ApiError): void {
    this.busy.set(false);
    this.error(err);
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }

  private error(err: ApiError): void {
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
