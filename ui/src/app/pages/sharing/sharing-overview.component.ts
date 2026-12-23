import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { Skeleton } from 'primeng/skeleton';
import { TagModule } from 'primeng/tag';
import { TooltipModule } from 'primeng/tooltip';
import { forkJoin, map, Observable, switchMap } from 'rxjs';

import {
  CollectionsService,
  MealPlansService,
  RecipeCollectionsService,
  RecipeSharingService,
  RecipesFamilySharingDetail,
  RecipesSharingFamily,
  RecipesSharingItem,
  RecipesSharingOverview,
  RecipesSharingRecipient,
  RecipesUserSharingDetail,
  ShoppingListsService,
  WishesService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';

type DetailKind = 'user' | 'family';

/** What can be shared, in display order. Wishes are only ever shared with families. */
const ITEM_KINDS = ['recipes', 'collections', 'mealPlans', 'shoppingLists', 'wishes'] as const;
type ItemKind = (typeof ITEM_KINDS)[number];
type Detail = RecipesUserSharingDetail & RecipesFamilySharingDetail;

/**
 * Sharing supervision — recipient-axis audit of everything the user shares.
 * Lists every person and family group the user shares something with, with
 * drill-down to the exact entities and one-click (confirmed) revocation, including
 * bulk revocation of a selection.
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
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly wishesApi = inject(WishesService);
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
  protected readonly detail = signal<Detail | null>(null);

  /** Selection for bulk revocation, as `kind:id`. */
  protected readonly selected = signal<ReadonlySet<string>>(new Set());
  protected readonly busy = signal(false);

  /** The kinds that hold something, each with its items. */
  protected readonly sections = computed(() =>
    ITEM_KINDS.map((kind) => ({ kind, items: this.detail()?.[kind] ?? [] })).filter(
      (s) => s.items.length > 0,
    ),
  );
  protected readonly notebookShared = computed(() => !!this.detail()?.notebookShared);

  ngOnInit(): void {
    this.load();
  }

  private load(): void {
    this.loading.set(!this.overview());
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

  /** "3 recipes · 1 menu": only what is shared. */
  protected summary(r: RecipesSharingRecipient & RecipesSharingFamily): string {
    const counts: Record<ItemKind, number | undefined> = {
      recipes: r.recipeCount,
      collections: r.collectionCount,
      mealPlans: r.mealPlanCount,
      shoppingLists: r.shoppingListCount,
      wishes: r.wishCount,
    };
    return ITEM_KINDS.filter((kind) => counts[kind])
      .map((kind) => this.translate.instant('sharing.count.' + kind, { count: counts[kind] }))
      .join(' · ');
  }

  // ── Open drill-down ─────────────────────────────────────────────────────
  protected openUser(r: RecipesSharingRecipient): void {
    this.detailKind.set('user');
    this.detailRecipient.set(r);
    this.detailFamily.set(null);
    this.openDetail();
  }

  protected openFamily(f: RecipesSharingFamily): void {
    this.detailKind.set('family');
    this.detailFamily.set(f);
    this.detailRecipient.set(null);
    this.openDetail();
  }

  private openDetail(): void {
    this.selected.set(new Set());
    this.detail.set(null);
    this.detailOpen.set(true);
    this.detailLoading.set(true);
    this.loadDetail();
  }

  private loadDetail(): void {
    const userId = this.detailRecipient()?.userId;
    const request: Observable<Detail> = userId
      ? this.sharingApi.getSharingWithUser(userId)
      : this.sharingApi.getSharingWithFamily(this.detailFamily()!.familyId!);
    request.subscribe({
      next: (d) => {
        this.detail.set(d);
        this.detailLoading.set(false);
      },
      error: (err: ApiError) => {
        this.error(err);
        this.detailLoading.set(false);
      },
    });
  }

  protected isSelected(kind: ItemKind, id?: string): boolean {
    return this.selected().has(`${kind}:${id}`);
  }

  protected toggle(kind: ItemKind, id: string | undefined, checked: boolean): void {
    const next = new Set(this.selected());
    if (checked) {
      next.add(`${kind}:${id}`);
    } else {
      next.delete(`${kind}:${id}`);
    }
    this.selected.set(next);
  }

  // ── Revocation (always confirmed) ───────────────────────────────────────
  protected confirmUnshare(kind: ItemKind, item: RecipesSharingItem): void {
    this.confirmRevoke(
      this.translate.instant('sharing.confirm.item', { title: item.title ?? '' }),
      () => this.runRevoke(this.revoke(kind, item.id!), () => this.toast('sharing.toast.revoked')),
    );
  }

  private revoke(kind: ItemKind, id: string): Observable<unknown> {
    const userId = this.detailRecipient()?.userId;
    const familyId = this.detailFamily()?.familyId ?? '';
    switch (kind) {
      case 'recipes':
        return userId
          ? this.sharingApi.unshareRecipe(id, userId)
          : this.sharingApi.unshareRecipeFromFamily(id, familyId);
      case 'collections':
        return userId
          ? this.collectionsApi.unshareCollection(id, userId)
          : this.collectionsFamilyApi.unshareCollectionFromFamily(id, familyId);
      case 'mealPlans':
        return userId
          ? this.mealPlansApi.unshareMealPlan(id, userId)
          : this.mealPlansApi.unshareMealPlanFromFamily(id, familyId);
      case 'shoppingLists':
        return userId
          ? this.shoppingListsApi.unshareShoppingList(id, userId)
          : this.shoppingListsApi.unshareShoppingListFromFamily(id, familyId);
      case 'wishes':
        return this.wishesApi.listWishFamilyShares(id).pipe(
          switchMap((ids) =>
            this.wishesApi.setWishFamilyShares(id, {
              familyIds: (ids ?? []).filter((other) => other !== familyId),
            }),
          ),
        );
    }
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
          this.loadDetail();
          this.load();
        },
        error: (err: ApiError) => {
          this.busy.set(false);
          this.error(err);
        },
      });
    });
  }

  protected confirmBulkUnshare(): void {
    const count = this.selected().size;
    this.confirmRevoke(this.translate.instant('sharing.confirm.bulk', { count }), () =>
      this.bulkUnshare(),
    );
  }

  private bulkUnshare(): void {
    const ids = (kind: ItemKind) =>
      (this.detail()?.[kind] ?? []).map((i) => i.id!).filter((id) => this.isSelected(kind, id));
    const userId = this.detailRecipient()?.userId;
    const audience = userId
      ? { userIds: [userId] }
      : { familyIds: [this.detailFamily()!.familyId!] };

    const calls: Observable<{ applied?: number; skipped?: number }>[] = [];
    if (ids('recipes').length) {
      calls.push(this.sharingApi.bulkUnshareRecipes({ recipeIds: ids('recipes'), ...audience }));
    }
    if (ids('collections').length) {
      calls.push(
        this.collectionsApi.bulkUnshareCollections({ collectionIds: ids('collections'), ...audience }),
      );
    }
    // The others have no bulk endpoint.
    for (const kind of ['mealPlans', 'shoppingLists', 'wishes'] as const) {
      calls.push(...ids(kind).map((id) => this.revoke(kind, id).pipe(map(() => ({ applied: 1 })))));
    }
    let applied = 0;
    let skipped = 0;
    this.runRevoke(
      forkJoin(calls).pipe(
        map((results) => {
          applied = results.reduce((sum, r) => sum + (r.applied ?? 0), 0);
          skipped = results.reduce((sum, r) => sum + (r.skipped ?? 0), 0);
        }),
      ),
      () => {
        this.toast('sharing.toast.bulkRevoked', { count: applied });
        if (skipped) {
          this.toast('sharing.toast.bulkSkipped', { count: skipped }, 'warn');
        }
      },
    );
  }

  /** Run a revocation, then show what is really left: also on failure, a bulk one may be half done. */
  private runRevoke(req: Observable<unknown>, onDone: () => void): void {
    this.busy.set(true);
    const reload = () => {
      this.busy.set(false);
      this.selected.set(new Set());
      this.loadDetail();
      this.load();
    };
    req.subscribe({
      next: () => {
        onDone();
        reload();
      },
      error: (err: ApiError) => {
        this.error(err);
        reload();
      },
    });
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

  private toast(key: string, params?: object, severity: 'success' | 'warn' = 'success'): void {
    this.messages.add({
      severity,
      summary: this.translate.instant(severity === 'warn' ? 'toast.info' : 'toast.success'),
      detail: this.translate.instant(key, params),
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
