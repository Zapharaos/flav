import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { DatePipe } from '@angular/common';
import { FormControl, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { Skeleton } from 'primeng/skeleton';

import {
  FamilyFamilyGroupDetail,
  FamilyFamilyInvitation,
  FamilyFamilyMember,
} from '@core/api';
import { FamilyFacade } from '@core/family';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

/**
 * Family group management. Shows a create-family prompt when the user belongs to no
 * group, otherwise the group name, members (with admin controls), pending invitations
 * and an invite-by-email form. Admin-only actions are gated on the caller's own role.
 */
@Component({
  selector: 'app-family-page',
  imports: [
    DatePipe,
    FormsModule,
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    InputText,
    Skeleton,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './family-page.component.html',
})
export class FamilyPageComponent implements OnInit {
  private readonly facade = inject(FamilyFacade);
  private readonly auth = inject(AuthService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  protected readonly loading = signal(true);
  /** Null once loaded when the user belongs to no family group (server 404). */
  protected readonly family = signal<FamilyFamilyGroupDetail | null>(null);
  protected readonly busy = signal(false);

  protected readonly createName = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required],
  });
  protected readonly inviteEmail = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, Validators.email],
  });
  protected editingName = false;
  protected renameValue = '';

  private readonly currentUserId = computed(() => this.auth.currentUser()?.id);

  /** True when the current user administers the group (owner or admin). */
  protected readonly isAdmin = computed(() => {
    const uid = this.currentUserId();
    return (this.family()?.members ?? []).some(
      (m) => m.userId === uid && (m.role === 'admin' || m.role === 'owner'),
    );
  });

  ngOnInit(): void {
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.facade.getMyFamily().subscribe({
      next: (f) => {
        this.family.set(f);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        // 404 simply means "not in a group" — show the create prompt, not an error.
        if (err?.status !== 404) {
          this.error(err);
        }
        this.family.set(null);
        this.loading.set(false);
      },
    });
  }

  protected isSelf(m: FamilyFamilyMember): boolean {
    return m.userId === this.currentUserId();
  }

  protected createFamily(): void {
    if (this.createName.invalid || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.facade.createFamily(this.createName.value.trim()).subscribe({
      next: () => {
        this.busy.set(false);
        this.createName.reset();
        this.toast('family.toast.created');
        this.load();
      },
      error: (err: ApiError) => this.fail(err),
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
    this.facade.renameFamily(name).subscribe({
      next: () => {
        this.busy.set(false);
        this.editingName = false;
        this.family.update((f) => (f ? { ...f, name } : f));
        this.toast('family.toast.renamed');
      },
      error: (err: ApiError) => this.fail(err),
    });
  }

  protected invite(): void {
    if (this.inviteEmail.invalid || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.facade.invite(this.inviteEmail.value.trim()).subscribe({
      next: () => {
        this.busy.set(false);
        this.inviteEmail.reset();
        this.toast('family.toast.invited');
        this.load();
      },
      error: (err: ApiError) => this.fail(err),
    });
  }

  protected cancelInvitation(inv: FamilyFamilyInvitation): void {
    if (!inv.id) {
      return;
    }
    this.facade.cancelInvitation(inv.id).subscribe({
      next: () => this.load(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected promote(m: FamilyFamilyMember): void {
    if (!m.userId) {
      return;
    }
    this.facade.setMemberRole(m.userId, 'admin').subscribe({
      next: () => this.load(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected demote(m: FamilyFamilyMember): void {
    if (!m.userId) {
      return;
    }
    this.facade.setMemberRole(m.userId, 'member').subscribe({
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
        this.facade.removeMember(m.userId!).subscribe({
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
        this.facade.leaveFamily().subscribe({
          next: () => {
            this.toast('family.toast.left');
            this.family.set(null);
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
        this.facade.disbandFamily().subscribe({
          next: () => {
            this.toast('family.toast.disbanded');
            this.family.set(null);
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
