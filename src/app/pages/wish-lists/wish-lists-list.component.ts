import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { Skeleton } from 'primeng/skeleton';

import { WishlistWishList, WishListsService } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';

import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { canEdit, isOwner } from '@shared/utils/permission';

@Component({
  selector: 'app-wish-lists-list',
  imports: [ReactiveFormsModule, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, ToggleSwitch, Skeleton, CardMenuComponent, SourceBadgeComponent, SourceFilterComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './wish-lists-list.component.html',
})
export class WishListsListComponent implements OnInit {
  private readonly api = inject(WishListsService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly language = inject(LanguageService);
  private readonly auth = inject(AuthService);

  /** Current user id, to render "Me" (with avatar) for owned rows. */
  protected readonly myId = computed(() => this.auth.currentUser()?.id);

  protected readonly lists = signal<WishlistWishList[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  /** Active vs archived tab; archived lists are a disjoint set fetched with ?archived=true. */
  protected readonly archived = signal(false);
  /** Origin filter (client-side): empty = all. Wish lists are only ever mine or family. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);

  /** Lists matching the active origin filter ('mine' covers items with no explicit source). */
  protected readonly visibleLists = computed(() => {
    const f = this.sourceFilter();
    const list = this.lists();
    return f.length === 0 ? list : list.filter((l) => f.includes((l.source || 'mine') as SourceFilterValue));
  });

  /** True when any fetched list comes from family — gates the origin filter UI. */
  protected readonly hasFamilyLists = computed(() => this.lists().some((l) => l.source === 'family'));

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
    familyPrivate: new FormControl(false, { nonNullable: true }),
  });
  /** Id of the list being edited via the dialog; null when creating a new one. */
  protected readonly editingId = signal<string | null>(null);

  ngOnInit(): void {
    this.load();
  }

  /** Locale-aware short date for the "updated" column. */
  protected formatDate(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleDateString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
        })
      : '';
  }

  protected openCreate(): void {
    this.editingId.set(null);
    this.form.reset({ name: this.defaultName(), description: '', familyPrivate: false });
    this.dialogOpen.set(true);
  }

  /** Open the dialog in edit mode, seeded from an existing list. */
  protected openEditList(l: WishlistWishList): void {
    if (!l.id) {
      return;
    }
    this.editingId.set(l.id);
    this.form.reset({
      name: l.name ?? '',
      description: l.description ?? '',
      familyPrivate: !!l.familyPrivate,
    });
    this.dialogOpen.set(true);
  }

  /** Locale-aware default like "Souhaits – 9 juillet 2026". */
  private defaultName(): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    });
    return this.translate.instant('wishLists.defaultName', { date });
  }

  protected open(l: WishlistWishList): void {
    if (l.id) {
      void this.router.navigate(['/app/wish-lists', l.id]);
    }
  }

  /** Owned items ('mine' source, or an explicit 'owner' permission on family listings). */
  private owns(l: WishlistWishList): boolean {
    return (l.source ?? 'mine') === 'mine' || isOwner(l.permission);
  }
  private mayEdit(l: WishlistWishList): boolean {
    return (l.source ?? 'mine') === 'mine' || canEdit(l.permission);
  }

  /** Per-row quick actions, gated on the viewer's permission. */
  protected menuItems(l: WishlistWishList): CardMenuItem[] {
    const items: CardMenuItem[] = [
      { label: this.translate.instant('common.open'), icon: 'pi pi-arrow-up-right', action: () => this.open(l) },
    ];
    if (this.mayEdit(l)) {
      items.push({ label: this.translate.instant('common.edit'), icon: 'pi pi-pencil', action: () => this.openEditList(l) });
    }
    // Archive/restore is owner-only for wish lists.
    if (this.owns(l)) {
      items.push({
        label: this.translate.instant(this.archived() ? 'wishLists.restore' : 'wishLists.archive'),
        icon: this.archived() ? 'pi pi-undo' : 'pi pi-check-circle',
        action: () => this.quickArchive(l),
      });
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmQuickDelete(l),
      });
    }
    return items;
  }

  private quickArchive(l: WishlistWishList): void {
    if (!l.id) {
      return;
    }
    const req = this.archived() ? this.api.unarchiveWishList(l.id) : this.api.archiveWishList(l.id);
    req.subscribe({
      next: () => {
        this.toast(this.archived() ? 'wishLists.restored' : 'wishLists.archived');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private confirmQuickDelete(l: WishlistWishList): void {
    if (!l.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('wishLists.deleteConfirmHeader'),
      message: this.translate.instant('wishLists.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteWishList(l.id!).subscribe({
          next: () => {
            this.toast('wishLists.deleted');
            this.load();
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description, familyPrivate } = this.form.getRawValue();
    const body = { name, description: description || undefined, familyPrivate };
    const editId = this.editingId();
    if (editId) {
      this.api.updateWishList(editId, body).subscribe({
        next: () => {
          this.saving.set(false);
          this.dialogOpen.set(false);
          this.toast('wishLists.updated');
          this.load();
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
      return;
    }
    this.api.createWishList(body).subscribe({
      next: (l) => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        void this.router.navigate(['/app/wish-lists', l.id]);
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected onTabChange(archived: boolean): void {
    this.archived.set(archived);
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.api.listWishLists(this.archived()).subscribe({
      next: (l) => {
        this.lists.set(l);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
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
