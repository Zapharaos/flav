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

import { DbutilsAuthor, MealPlansService, PlanningMealPlan, PlanningMealPlanShare } from '@core/api';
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
  selector: 'app-meal-plans-list',
  imports: [ReactiveFormsModule, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, Skeleton, AccessCellComponent, AuthorFilterComponent, CardMenuComponent, FamilyFilterComponent, FamilySharesSelectComponent, ShareDialogComponent, SourceBadgeComponent, SourceFilterComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './meal-plans-list.component.html',
})
export class MealPlansListComponent implements OnInit {
  private readonly api = inject(MealPlansService);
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

  protected readonly plans = signal<PlanningMealPlan[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  /** Active vs archived tab; archived plans are a disjoint set fetched with ?archived=true. */
  protected readonly archived = signal(false);
  /** Origin filter (client-side): empty = all; the endpoint returns mine + family + shared unified. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  protected readonly familyIdsFilter = signal<string[]>([]);
  protected readonly authorIdsFilter = signal<string[]>([]);
  protected readonly authorOptions = signal<DbutilsAuthor[]>([]);
  protected readonly hasFamilies = computed(() => this.families.families().length > 1);

  // ── Inline share dialog (opened from a card's quick actions) ──────────────
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shareTarget = signal<PlanningMealPlan | null>(null);
  protected readonly shares = signal<PlanningMealPlanShare[]>([]);
  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  /** True when any fetched plan comes from family/shared — gates the origin filter UI. */
  protected readonly hasSharedPlans = computed(() =>
    this.sourceFilter().length > 0 ||
    this.plans().some((p) => p.source === 'family' || p.source === 'shared'),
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
  /** Id of the plan being edited via the dialog; null when creating a new one. */
  protected readonly editingId = signal<string | null>(null);

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.api.listMealPlanAuthors().subscribe((a) => this.authorOptions.set(a));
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

  /** Open the dialog in edit mode, seeded from an existing plan. */
  protected openEditPlan(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.editingId.set(p.id);
    this.form.reset({
      name: p.name ?? '',
      description: p.description ?? '',
    });
    this.editingOwned.set((p.source ?? 'mine') === 'mine');
    this.familyIdsSel.set(null);
    // `familyIds` is always [] in the list payload (avoiding an N+1) — [] there means
    // "not populated", not "private". Fetch the real grants before showing them.
    this.loadedFamilyIds.set([]);
    if (this.editingOwned()) {
      this.api.listMealPlanFamilyShares(p.id).subscribe({
        next: (ids) => this.loadedFamilyIds.set(ids ?? []),
        error: () => {},
      });
    }
    this.dialogOpen.set(true);
  }

  /** Locale-aware default like "Plan de repas du 7 juillet 2026". */
  private defaultName(): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    });
    return this.translate.instant('mealPlans.defaultName', { date });
  }

  protected open(p: PlanningMealPlan): void {
    if (p.id) {
      void this.router.navigate(['/app/meal-plans', p.id]);
    }
  }

  /** Owned items ('mine' source, or an explicit 'owner' permission on shared listings). */
  private owns(p: PlanningMealPlan): boolean {
    return (p.source ?? 'mine') === 'mine' || isOwner(p.permission);
  }
  private mayEdit(p: PlanningMealPlan): boolean {
    return (p.source ?? 'mine') === 'mine' || canEdit(p.permission);
  }

  /** Per-row quick actions, gated on the viewer's permission. */
  protected menuItems(p: PlanningMealPlan): CardMenuItem[] {
    const items: CardMenuItem[] = [
      { label: this.translate.instant('common.open'), icon: 'pi pi-arrow-up-right', action: () => this.open(p) },
    ];
    if (this.mayEdit(p)) {
      items.push({ label: this.translate.instant('common.edit'), icon: 'pi pi-pencil', action: () => this.openEditPlan(p) });
    }
    if (this.owns(p)) {
      items.push({ label: this.translate.instant('share.title'), icon: 'pi pi-share-alt', action: () => this.openShareDialog(p) });
    }
    if (this.mayEdit(p)) {
      items.push({
        label: this.translate.instant(this.archived() ? 'mealPlans.restore' : 'mealPlans.archive'),
        icon: this.archived() ? 'pi pi-undo' : 'pi pi-check-circle',
        action: () => this.quickArchive(p),
      });
    }
    if (this.owns(p)) {
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmQuickDelete(p),
      });
    }
    return items;
  }

  /** Open the inline share dialog for a plan, loading its user and family grants. */
  protected openShareDialog(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.shareTarget.set(p);
    this.shares.set([]);
    this.shareFamilyIds.set([]);
    this.shareOpen.set(true);
    this.api.listMealPlanShares(p.id).subscribe((s) => this.shares.set(s));
    this.reloadFamilyShares();
  }

  /** Family grants of the share target; [] until the dedicated endpoint answers. */
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);
  /** Absolute URL of the share target, offered for copy / native share. */
  protected readonly shareUrl = computed(() => {
    const id = this.shareTarget()?.id;
    return id ? absoluteUrl('/app/meal-plans/' + id) : undefined;
  });

  private reloadFamilyShares(): void {
    const id = this.shareTarget()?.id;
    if (!id) {
      return;
    }
    this.api.listMealPlanFamilyShares(id).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.shareMealPlanWithFamily(this.shareTarget()!.id!, familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.unshareMealPlanFromFamily(this.shareTarget()!.id!, familyId));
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
    const p = this.shareTarget();
    if (!p?.id) {
      return;
    }
    this.sharing.set(true);
    this.api.shareMealPlan(p.id, { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        // A permission change is not a new share — stay quiet.
        if (!req.update) {
          this.toast('share.shared');
        }
        this.api.listMealPlanShares(p.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    const p = this.shareTarget();
    if (!p?.id) {
      return;
    }
    this.api.unshareMealPlan(p.id, userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listMealPlanShares(p.id!).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Archive ("finish") or restore the plan, then refresh the current tab. */
  private quickArchive(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    const req = this.archived() ? this.api.unarchiveMealPlan(p.id) : this.api.archiveMealPlan(p.id);
    req.subscribe({
      next: () => {
        this.toast(this.archived() ? 'mealPlans.restored' : 'mealPlans.archived');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private confirmQuickDelete(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('mealPlans.deleteConfirmHeader'),
      message: this.translate.instant('mealPlans.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteMealPlan(p.id!).subscribe({
          next: () => {
            this.toast('mealPlans.deleted');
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
      this.api.updateMealPlan(editId, body).subscribe({
        next: () => {
          this.saving.set(false);
          this.dialogOpen.set(false);
          this.toast('mealPlans.updated');
          this.load();
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
      return;
    }
    this.api.createMealPlan(body).subscribe({
      next: (p) => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        void this.router.navigate(['/app/meal-plans', p.id]);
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
    const familyIds = this.familyIdsFilter().length ? this.familyIdsFilter().join(',') : undefined;
    const authorIds = this.authorIdsFilter().length ? this.authorIdsFilter().join(',') : undefined;
    this.api.listMealPlans(this.archived(), source, familyIds, authorIds).subscribe({
      next: (p) => {
        this.plans.set(p);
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
