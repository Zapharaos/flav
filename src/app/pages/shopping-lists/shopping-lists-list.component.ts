import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import { Observable } from 'rxjs';

import { DbutilsAuthor, PlanningShoppingList, PlanningShoppingListShare, ShoppingListsService } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { Skeleton } from 'primeng/skeleton';

import { AccessCellComponent } from '@shared/components/access-cell/access-cell.component';
import { AuthorFilterComponent } from '@shared/components/author-filter/author-filter.component';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { FamilyFilterComponent } from '@shared/components/family-filter/family-filter.component';
import { absoluteUrl } from '@shared/utils/url';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { canEdit, isOwner } from '@shared/utils/permission';

@Component({
  selector: 'app-shopping-lists-list',
  imports: [ReactiveFormsModule, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, Skeleton, AccessCellComponent, AuthorFilterComponent, CardMenuComponent, FamilyFilterComponent, FamilySharesSelectComponent, ShareDialogComponent, SourceBadgeComponent, SourceFilterComponent, UserAvatarComponent],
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
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  protected readonly familyIdsFilter = signal<string[]>([]);
  protected readonly authorIdsFilter = signal<string[]>([]);
  protected readonly authorOptions = signal<DbutilsAuthor[]>([]);
  protected readonly hasFamilies = computed(() => this.families.families().length > 1);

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

  /** True when any fetched list comes from family/shared — gates the origin filter UI. */
  protected readonly hasSharedLists = computed(() =>
    this.sourceFilter().length > 0 ||
    this.lists().some((l) => l.source === 'family' || l.source === 'shared'),
  );

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  private readonly families = inject(FamiliesStore);
  /**
   * Explicit family grants, or `null` while the user hasn't touched the selector.
   * `null` omits `familyIds` from the payload: on create the server shares with every
   * group, on update it leaves the grants untouched. Sending `[]` would mean private.
   */
  private readonly familyIdsSel = signal<string[] | null>(null);
  /** What the selector shows: the explicit choice, else the loaded/default set. */
  protected readonly familyIdsValue = computed(
    () => this.familyIdsSel() ?? this.loadedFamilyIds(),
  );
  /** Grants fetched for the entity being edited, or every group when creating. */
  private readonly loadedFamilyIds = signal<string[]>([]);
  /**
   * Family grants are the owner's call: the backend 403s when an edit-permission
   * recipient touches them. Hide the selector and omit the field for non-owners.
   */
  protected readonly editingOwned = signal(true);
  protected readonly canShareFamilies = computed(
    () => this.editingOwned() && this.families.families().length > 0,
  );
  private allFamilyIds(): string[] {
    return this.families
      .families()
      .map((f) => f.id)
      .filter((id): id is string => !!id);
  }
  protected onFormFamilyIdsChange(ids: string[]): void {
    this.familyIdsSel.set(ids);
  }
  /** Id of the list being edited via the dialog; null when creating a new one. */
  protected readonly editingId = signal<string | null>(null);

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.api.listShoppingListAuthors().subscribe((a) => this.authorOptions.set(a));
    this.load();
  }

  protected openCreate(): void {
    this.editingId.set(null);
    this.form.reset({ name: this.defaultName(), description: '' });
    this.editingOwned.set(true);
    this.familyIdsSel.set(null);
    // Default to every group, matching the old `familyPrivate: false`.
    this.loadedFamilyIds.set(this.allFamilyIds());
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
    });
    this.editingOwned.set((l.source ?? 'mine') === 'mine');
    this.familyIdsSel.set(null);
    // `familyIds` is always [] in the list payload (avoiding an N+1) — [] there means
    // "not populated", not "private". Fetch the real grants before showing them.
    this.loadedFamilyIds.set([]);
    if (this.editingOwned()) {
      this.api.listShoppingListFamilyShares(l.id).subscribe({
        next: (ids) => this.loadedFamilyIds.set(ids ?? []),
        error: () => {},
      });
    }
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

  /** Per-row quick actions, gated on the viewer's permission. */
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
    this.shareFamilyIds.set([]);
    this.shareOpen.set(true);
    this.api.listShoppingListShares(l.id).subscribe((s) => this.shares.set(s));
    this.reloadFamilyShares();
  }

  /** Family grants of the share target; [] until the dedicated endpoint answers. */
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);
  /** Absolute URL of the share target, offered for copy / native share. */
  protected readonly shareUrl = computed(() => {
    const id = this.shareTarget()?.id;
    return id ? absoluteUrl('/app/shopping-lists/' + id) : undefined;
  });

  private reloadFamilyShares(): void {
    const id = this.shareTarget()?.id;
    if (!id) {
      return;
    }
    this.api.listShoppingListFamilyShares(id).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(
      this.api.shareShoppingListWithFamily(this.shareTarget()!.id!, familyId),
    );
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(
      this.api.unshareShoppingListFromFamily(this.shareTarget()!.id!, familyId),
    );
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
        this.load();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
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
        // A permission change is not a new share — stay quiet.
        if (!req.update) {
          this.toast('share.shared');
        }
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
    const { name, description } = this.form.getRawValue();
    // Omit familyIds entirely when the user may not set them: sending [] would
    // silently revoke every family grant.
    const body = {
      name,
      description: description || undefined,
      ...(this.canShareFamilies() && this.familyIdsSel() !== null
        ? { familyIds: this.familyIdsSel()! }
        : {}),
    };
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

  protected onSourceChange(v: SourceFilterValue[]): void {
    this.sourceFilter.set(v);
    this.load();
  }

  protected onFamilyIdsChange(ids: string[]): void {
    this.familyIdsFilter.set(ids);
    this.load();
  }

  protected onAuthorIdsChange(ids: string[]): void {
    this.authorIdsFilter.set(ids);
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    const source = this.sourceFilter().length ? this.sourceFilter().join(',') : undefined;
    // NOTE: the regenerated client dropped familyIds/authorIds from listShoppingLists
    // (backend swagger change). Passing them would no longer compile; filtering by
    // family/author is therefore inert here until the backend restores those params.
    this.api.listShoppingLists(this.archived(), source).subscribe({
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
