import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { Skeleton } from 'primeng/skeleton';
import { TagModule } from 'primeng/tag';
import { TooltipModule } from 'primeng/tooltip';
import { forkJoin, Observable } from 'rxjs';

import {
  CollectionsService,
  RecipeCollectionsService,
  RecipeSharingService,
  RecipesFamilySharingDetail,
  RecipesSharingFamily,
  RecipesSharingItem,
  RecipesSharingOverview,
  RecipesSharingRecipient,
  RecipesUserSharingDetail,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';

type DetailKind = 'user' | 'family';

/**
 * Sharing supervision — recipient-axis audit of everything the user shares.
 * Lives under Profile (owner-side management, next to Family). Lists every
 * person and family group that can reach at least one recipe or collection,
 * with drill-down to the exact entities and one-click (confirmed) revocation,
 * including bulk revocation of a selection.
 */
@Component({
  selector: 'app-sharing-overview',
  imports: [
    TranslatePipe,
    ButtonModule,
    Dialog,
    Skeleton,
    TagModule,
    TooltipModule,
    UserAvatarComponent,
    FamilyAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './sharing-overview.component.html',
})
export class SharingOverviewComponent implements OnInit {
  private readonly sharingApi = inject(RecipeSharingService);
  private readonly collectionsApi = inject(RecipeCollectionsService);
  private readonly collectionsFamilyApi = inject(CollectionsService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  protected readonly loading = signal(true);
  protected readonly overview = signal<RecipesSharingOverview | null>(null);
  protected readonly recipients = computed(() => this.overview()?.recipients ?? []);
  protected readonly families = computed(() => this.overview()?.families ?? []);
  protected readonly isEmpty = computed(
    () => !this.loading() && this.recipients().length === 0 && this.families().length === 0,
  );

  // ── Drill-down dialog ──────────────────────────────────────────────────
  protected readonly detailOpen = signal(false);
  protected readonly detailKind = signal<DetailKind>('user');
  protected readonly detailLoading = signal(false);
  protected readonly detailRecipient = signal<RecipesSharingRecipient | null>(null);
  protected readonly detailFamily = signal<RecipesSharingFamily | null>(null);
  protected readonly userDetail = signal<RecipesUserSharingDetail | null>(null);
  protected readonly familyDetail = signal<RecipesFamilySharingDetail | null>(null);

  /** Selection for bulk revocation, keyed by entity id. */
  protected readonly selectedRecipeIds = signal<Set<string>>(new Set());
  protected readonly selectedCollectionIds = signal<Set<string>>(new Set());
  protected readonly busy = signal(false);

  protected readonly detailRecipes = computed<RecipesSharingItem[]>(() =>
    this.detailKind() === 'user'
      ? (this.userDetail()?.recipes ?? [])
      : (this.familyDetail()?.recipes ?? []),
  );
  protected readonly detailCollections = computed<RecipesSharingItem[]>(() =>
    this.detailKind() === 'user'
      ? (this.userDetail()?.collections ?? [])
      : (this.familyDetail()?.collections ?? []),
  );
  protected readonly notebookShared = computed(
    () => this.detailKind() === 'user' && !!this.userDetail()?.notebookShared,
  );
  protected readonly selectionCount = computed(
    () => this.selectedRecipeIds().size + this.selectedCollectionIds().size,
  );

  ngOnInit(): void {
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.sharingApi.getSharingOverview().subscribe({
      next: (o) => {
        this.overview.set(o);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.error(err);
        this.overview.set({ recipients: [], families: [] });
        this.loading.set(false);
      },
    });
  }

  // ── Open drill-down ─────────────────────────────────────────────────────
  protected openUser(r: RecipesSharingRecipient): void {
    if (!r.userId) return;
    this.resetSelection();
    this.detailKind.set('user');
    this.detailRecipient.set(r);
    this.detailFamily.set(null);
    this.userDetail.set(null);
    this.detailOpen.set(true);
    this.detailLoading.set(true);
    this.sharingApi.getSharingWithUser(r.userId).subscribe({
      next: (d) => {
        this.userDetail.set(d);
        this.detailLoading.set(false);
      },
      error: (err: ApiError) => {
        this.error(err);
        this.detailLoading.set(false);
      },
    });
  }

  protected openFamily(f: RecipesSharingFamily): void {
    if (!f.familyId) return;
    this.resetSelection();
    this.detailKind.set('family');
    this.detailFamily.set(f);
    this.detailRecipient.set(null);
    this.familyDetail.set(null);
    this.detailOpen.set(true);
    this.detailLoading.set(true);
    this.sharingApi.getSharingWithFamily(f.familyId).subscribe({
      next: (d) => {
        this.familyDetail.set(d);
        this.detailLoading.set(false);
      },
      error: (err: ApiError) => {
        this.error(err);
        this.detailLoading.set(false);
      },
    });
  }

  private resetSelection(): void {
    this.selectedRecipeIds.set(new Set());
    this.selectedCollectionIds.set(new Set());
  }

  protected toggleRecipe(id: string | undefined, checked: boolean): void {
    if (!id) return;
    const next = new Set(this.selectedRecipeIds());
    checked ? next.add(id) : next.delete(id);
    this.selectedRecipeIds.set(next);
  }

  protected toggleCollection(id: string | undefined, checked: boolean): void {
    if (!id) return;
    const next = new Set(this.selectedCollectionIds());
    checked ? next.add(id) : next.delete(id);
    this.selectedCollectionIds.set(next);
  }

  protected isRecipeSelected(id?: string): boolean {
    return !!id && this.selectedRecipeIds().has(id);
  }

  protected isCollectionSelected(id?: string): boolean {
    return !!id && this.selectedCollectionIds().has(id);
  }

  // ── Single revocation (confirmed) ───────────────────────────────────────
  protected confirmUnshareRecipe(item: RecipesSharingItem): void {
    if (!item.id) return;
    this.confirmRevoke(
      this.translate.instant('sharing.confirm.recipe', { title: item.title ?? '' }),
      () => this.revokeRecipe(item.id!),
    );
  }

  protected confirmUnshareCollection(item: RecipesSharingItem): void {
    if (!item.id) return;
    this.confirmRevoke(
      this.translate.instant('sharing.confirm.collection', { title: item.title ?? '' }),
      () => this.revokeCollection(item.id!),
    );
  }

  protected confirmStopNotebook(): void {
    const uid = this.detailRecipient()?.userId;
    if (!uid) return;
    this.confirmRevoke(this.translate.instant('sharing.confirm.notebook'), () => {
      this.busy.set(true);
      this.sharingApi.unshareNotebook(uid).subscribe({
        next: () => {
          this.busy.set(false);
          this.toast('sharing.toast.notebookStopped');
          // Reflect locally, then refresh the overview tallies.
          this.userDetail.update((d) => (d ? { ...d, notebookShared: false } : d));
          this.load();
        },
        error: (err: ApiError) => {
          this.busy.set(false);
          this.error(err);
        },
      });
    });
  }

  private revokeRecipe(id: string): void {
    const req =
      this.detailKind() === 'user'
        ? this.sharingApi.unshareRecipe(id, this.detailRecipient()!.userId!)
        : this.sharingApi.unshareRecipeFromFamily(id, this.detailFamily()!.familyId!);
    this.runRevoke(req, () => this.dropRecipe(id));
  }

  private revokeCollection(id: string): void {
    const req =
      this.detailKind() === 'user'
        ? this.collectionsApi.unshareCollection(id, this.detailRecipient()!.userId!)
        : this.collectionsFamilyApi.unshareCollectionFromFamily(id, this.detailFamily()!.familyId!);
    this.runRevoke(req, () => this.dropCollection(id));
  }

  // ── Bulk revocation of the current selection (confirmed) ────────────────
  protected confirmBulkUnshare(): void {
    const count = this.selectionCount();
    if (count === 0) return;
    this.confirmRevoke(this.translate.instant('sharing.confirm.bulk', { count }), () =>
      this.bulkUnshare(),
    );
  }

  private bulkUnshare(): void {
    const recipeIds = [...this.selectedRecipeIds()];
    const collectionIds = [...this.selectedCollectionIds()];
    const audience =
      this.detailKind() === 'user'
        ? { userIds: [this.detailRecipient()!.userId!] }
        : { familyIds: [this.detailFamily()!.familyId!] };

    const calls: Observable<{ applied?: number; skipped?: number }>[] = [];
    if (recipeIds.length) {
      calls.push(this.sharingApi.bulkUnshareRecipes({ recipeIds, ...audience }));
    }
    if (collectionIds.length) {
      calls.push(this.collectionsApi.bulkUnshareCollections({ collectionIds, ...audience }));
    }
    if (!calls.length) return;

    this.busy.set(true);
    forkJoin(calls).subscribe({
      next: (results) => {
        const applied = results.reduce((s, r) => s + (r.applied ?? 0), 0);
        const skipped = results.reduce((s, r) => s + (r.skipped ?? 0), 0);
        this.busy.set(false);
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('sharing.toast.bulkResult', { applied, skipped }),
        });
        recipeIds.forEach((id) => this.dropRecipe(id));
        collectionIds.forEach((id) => this.dropCollection(id));
        this.resetSelection();
        this.load();
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        this.error(err);
      },
    });
  }

  private runRevoke(req: Observable<unknown>, onDone: () => void): void {
    this.busy.set(true);
    req.subscribe({
      next: () => {
        this.busy.set(false);
        this.toast('sharing.toast.revoked');
        onDone();
        this.load();
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        this.error(err);
      },
    });
  }

  private dropRecipe(id: string): void {
    const drop = (items?: RecipesSharingItem[]) => (items ?? []).filter((i) => i.id !== id);
    this.userDetail.update((d) => (d ? { ...d, recipes: drop(d.recipes) } : d));
    this.familyDetail.update((d) => (d ? { ...d, recipes: drop(d.recipes) } : d));
    this.toggleRecipe(id, false);
  }

  private dropCollection(id: string): void {
    const drop = (items?: RecipesSharingItem[]) => (items ?? []).filter((i) => i.id !== id);
    this.userDetail.update((d) => (d ? { ...d, collections: drop(d.collections) } : d));
    this.familyDetail.update((d) => (d ? { ...d, collections: drop(d.collections) } : d));
    this.toggleCollection(id, false);
  }

  private confirmRevoke(message: string, accept: () => void): void {
    this.confirmation.confirm({
      header: this.translate.instant('sharing.confirm.header'),
      message,
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('sharing.action.revoke'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept,
    });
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
