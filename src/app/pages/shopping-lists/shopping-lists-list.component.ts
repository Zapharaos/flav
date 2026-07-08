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

import { PlanningShoppingList, PlanningShoppingListShare, ShoppingListsService } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';
import { SharePanelComponent, ShareEntry, ShareRequest } from '@shared/components/share-panel/share-panel.component';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { SharingStatusComponent } from '@shared/components/sharing-status/sharing-status.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { canEdit, isOwner } from '@shared/utils/permission';

type ListView = 'cards' | 'table';
const VIEW_KEY = 'shoppingLists.view';

@Component({
  selector: 'app-shopping-lists-list',
  imports: [ReactiveFormsModule, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, ToggleSwitch, CardMenuComponent, CardSkeletonComponent, SharePanelComponent, SourceBadgeComponent, SourceFilterComponent, SharingStatusComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shopping-lists-list.component.html',
})
export class ShoppingListsListComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly language = inject(LanguageService);
  private readonly auth = inject(AuthService);

  /** Current user id, to render "Me" (with avatar) for owned rows. */
  protected readonly myId = computed(() => this.auth.currentUser()?.id);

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

  protected readonly lists = signal<PlanningShoppingList[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  /** Active vs archived tab; archived lists are a disjoint set fetched with ?archived=true. */
  protected readonly archived = signal(false);
  /** Origin filter (client-side): empty = all; the endpoint returns mine + family + shared unified. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  /** Card vs table layout, persisted across sessions. */
  protected readonly view = signal<ListView>(localStorage.getItem(VIEW_KEY) === 'table' ? 'table' : 'cards');

  // ── Inline share dialog (opened from a card's quick actions) ──────────────
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shareTarget = signal<PlanningShoppingList | null>(null);
  protected readonly shares = signal<PlanningShoppingListShare[]>([]);
  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  /** Lists matching the active origin filter ('mine' covers items with no explicit source). */
  protected readonly visibleLists = computed(() => {
    const f = this.sourceFilter();
    const list = this.lists();
    return f.length === 0 ? list : list.filter((l) => f.includes((l.source || 'mine') as SourceFilterValue));
  });

  /** True when any fetched list comes from family/shared — gates the origin filter UI. */
  protected readonly hasSharedLists = computed(() =>
    this.lists().some((l) => l.source === 'family' || l.source === 'shared'),
  );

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

  protected openCreate(): void {
    this.editingId.set(null);
    this.form.reset({ name: this.defaultName(), description: '', familyPrivate: false });
    this.dialogOpen.set(true);
  }

  /** Open the dialog in edit mode, seeded from an existing list. */
  protected openEditList(l: PlanningShoppingList): void {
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

  /** Locale-aware default like "Liste de courses du 7 juillet 2026". */
  private defaultName(): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    });
    return this.translate.instant('shoppingLists.defaultName', { date });
  }

  protected open(l: PlanningShoppingList): void {
    if (l.id) {
      void this.router.navigate(['/app/shopping-lists', l.id]);
    }
  }

  /** Owned items ('mine' source, or an explicit 'owner' permission on shared listings). */
  private owns(l: PlanningShoppingList): boolean {
    return (l.source ?? 'mine') === 'mine' || isOwner(l.permission);
  }
  private mayEdit(l: PlanningShoppingList): boolean {
    return (l.source ?? 'mine') === 'mine' || canEdit(l.permission);
  }

  protected setView(v: ListView): void {
    this.view.set(v);
    localStorage.setItem(VIEW_KEY, v);
  }

  /** Per-card quick actions, gated on the viewer's permission. */
  protected menuItems(l: PlanningShoppingList): CardMenuItem[] {
    const items: CardMenuItem[] = [
      { label: this.translate.instant('common.open'), icon: 'pi pi-arrow-up-right', action: () => this.open(l) },
    ];
    if (this.mayEdit(l)) {
      items.push({ label: this.translate.instant('common.edit'), icon: 'pi pi-pencil', action: () => this.openEditList(l) });
    }
    if (this.owns(l)) {
      items.push({ label: this.translate.instant('share.title'), icon: 'pi pi-share-alt', action: () => this.openShareDialog(l) });
    }
    if (this.mayEdit(l)) {
      items.push({
        label: this.translate.instant(this.archived() ? 'shoppingLists.restore' : 'shoppingLists.archive'),
        icon: this.archived() ? 'pi pi-undo' : 'pi pi-check-circle',
        action: () => this.quickArchive(l),
      });
    }
    if (this.owns(l)) {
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

  /** Open the inline share dialog for a list, loading its current grants. */
  protected openShareDialog(l: PlanningShoppingList): void {
    if (!l.id) {
      return;
    }
    this.shareTarget.set(l);
    this.shares.set([]);
    this.shareOpen.set(true);
    this.api.listShoppingListShares(l.id).subscribe((s) => this.shares.set(s));
  }

  protected doShare(req: ShareRequest): void {
    const l = this.shareTarget();
    if (!l?.id) {
      return;
    }
    this.sharing.set(true);
    this.api.shareShoppingList(l.id, { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        this.toast('share.shared');
        this.api.listShoppingListShares(l.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    const l = this.shareTarget();
    if (!l?.id) {
      return;
    }
    this.api.unshareShoppingList(l.id, userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listShoppingListShares(l.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private quickArchive(l: PlanningShoppingList): void {
    if (!l.id) {
      return;
    }
    const req = this.archived() ? this.api.unarchiveShoppingList(l.id) : this.api.archiveShoppingList(l.id);
    req.subscribe({
      next: () => {
        this.toast(this.archived() ? 'shoppingLists.restored' : 'shoppingLists.archived');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private confirmQuickDelete(l: PlanningShoppingList): void {
    if (!l.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.deleteConfirmHeader'),
      message: this.translate.instant('shoppingLists.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteShoppingList(l.id!).subscribe({
          next: () => {
            this.toast('shoppingLists.deleted');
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
      this.api.updateShoppingList(editId, body).subscribe({
        next: () => {
          this.saving.set(false);
          this.dialogOpen.set(false);
          this.toast('shoppingLists.updated');
          this.load();
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
      return;
    }
    this.api.createShoppingList(body).subscribe({
      next: (l) => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        void this.router.navigate(['/app/shopping-lists', l.id]);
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
    this.api.listShoppingLists(this.archived()).subscribe({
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
