import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { InputNumber } from 'primeng/inputnumber';
import { Checkbox } from 'primeng/checkbox';
import { Skeleton } from 'primeng/skeleton';
import { Select } from 'primeng/select';
import { Paginator, PaginatorState } from 'primeng/paginator';

import {
  DbutilsAuthor,
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  RecipesRecipeWithRelations,
  RecipesService,
  ShoppingListsService,
  WishesService,
  WishesWish,
  WishesWishInput,
} from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { AccessCellComponent } from '@shared/components/access-cell/access-cell.component';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { AuthorFilterComponent } from '@shared/components/author-filter/author-filter.component';
import { FamilyFilterComponent } from '@shared/components/family-filter/family-filter.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { canEdit } from '@shared/utils/permission';
import { RecipeCoverComponent, RecipeCoverData } from '../recipes/recipe-cover.component';
import { RecipePickerDialogComponent } from '../recipes/recipe-picker-dialog.component';

type WishStatus = 'all' | 'pending' | 'done';
type SourceValue = '' | 'mine' | 'family';
type SortField = 'wish' | 'author' | 'created';
type SortDir = 'asc' | 'desc';

const PAGE_SIZE = 24;

@Component({
  selector: 'app-wishes-list',
  imports: [
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Textarea,
    InputNumber,
    Checkbox,
    Skeleton,
    Select,
    Paginator,
    AccessCellComponent,
    AuthorFilterComponent,
    CardMenuComponent,
    FamilyFilterComponent,
    FamilySharesSelectComponent,
    SourceBadgeComponent,
    UserAvatarComponent,
    RecipeCoverComponent,
    RecipePickerDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './wishes-list.component.html',
})
export class WishesListComponent implements OnInit {
  private readonly api = inject(WishesService);
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly shoppingListsApi = inject(ShoppingListsService);
  private readonly recipesApi = inject(RecipesService);
  private readonly language = inject(LanguageService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  private readonly auth = inject(AuthService);
  private readonly families = inject(FamiliesStore);

  protected readonly myId = computed(() => this.auth.currentUser()?.id);

  /** Every group the user belongs to — the universe the share selectors offer. */
  protected readonly allFamilyIds = computed(() =>
    this.families
      .families()
      .map((f) => f.id)
      .filter((id): id is string => !!id),
  );
  /** Gates the family sharing controls: one group is enough to share with it. */
  protected readonly hasFamilies = computed(() => this.allFamilyIds().length > 0);
  /**
   * Gates the family *filter*: a single group offers no choice, and the filter is
   * meaningless once the origin filter excludes family content.
   */
  protected readonly showFamilyFilter = computed(
    () => this.allFamilyIds().length > 1 && (this.source() === '' || this.source() === 'family'),
  );

  protected readonly wishes = signal<WishesWish[]>([]);
  protected readonly total = signal(0);
  protected readonly loading = signal(false);
  protected readonly offset = signal(0);
  protected readonly pageSize = PAGE_SIZE;
  /** Resolved recipe covers (id + images) keyed by recipeId; backend sends only ids. */
  protected readonly covers = signal<Record<string, RecipeCoverData>>({});

  // ── Client-side sort of the current page ──────────────────────────────────
  protected readonly sortField = signal<SortField | null>(null);
  protected readonly sortDir = signal<SortDir>('asc');
  /** Sort key extractor per column (case-insensitive strings, epoch for dates). */
  private sortKey(w: WishesWish, field: SortField): string | number {
    switch (field) {
      case 'wish':
        return (w.recipeId ? w.recipeTitle || '' : w.label || '').toLowerCase();
      case 'author':
        return w.source === 'family' ? (w.ownerName || w.ownerEmail || '').toLowerCase() : '';
      case 'created':
        return w.createdAt ? new Date(w.createdAt).getTime() : 0;
    }
  }
  protected readonly sortedWishes = computed(() => {
    const field = this.sortField();
    const list = this.wishes();
    if (!field) {
      return list;
    }
    const dir = this.sortDir() === 'asc' ? 1 : -1;
    return [...list].sort((a, b) => {
      const ka = this.sortKey(a, field);
      const kb = this.sortKey(b, field);
      return (ka < kb ? -1 : ka > kb ? 1 : 0) * dir;
    });
  });
  protected onSort(field: SortField): void {
    if (this.sortField() === field) {
      this.sortDir.set(this.sortDir() === 'asc' ? 'desc' : 'asc');
    } else {
      this.sortField.set(field);
      this.sortDir.set('asc');
    }
  }

  /** Status filter (pending "to do" is the default) and origin filter. */
  protected readonly status = signal<WishStatus>('pending');
  protected readonly source = signal<SourceValue>('');
  /** Filter by family group(s). Independent of source. */
  protected readonly familyIds = signal<string[]>([]);
  /** Filter by author(s). */
  protected readonly authorIds = signal<string[]>([]);
  /** Author options loaded once at init. */
  protected readonly authorOptions = signal<DbutilsAuthor[]>([]);

  protected readonly statusOptions = computed(() => {
    this.language.current();
    return [
      { label: this.translate.instant('wishes.statusAll'), value: 'all' as WishStatus },
      { label: this.translate.instant('wishes.statusPending'), value: 'pending' as WishStatus },
      { label: this.translate.instant('wishes.statusDone'), value: 'done' as WishStatus },
    ];
  });
  protected readonly sourceOptions = computed(() => {
    this.language.current();
    return [
      { label: this.translate.instant('source.filter.all'), value: '' as SourceValue },
      { label: this.translate.instant('source.filter.mine'), value: 'mine' as SourceValue },
      { label: this.translate.instant('source.filter.family'), value: 'family' as SourceValue },
    ];
  });

  /**
   * API `fulfilled` param. The endpoint now defaults to ALL when omitted, so the
   * "to do" view must send `false` explicitly: all → undefined, pending → false,
   * done → true.
   */
  private fulfilledParam(): boolean | undefined {
    const s = this.status();
    return s === 'all' ? undefined : s === 'done';
  }

  // ── Add wish (via the shared recipe picker: recipe, suggestions or free text) ─
  /**
   * Family grants for wishes created from the picker. `null` = untouched, so the
   * create call omits `familyIds` and the server defaults to every family the
   * author belongs to (the old `private: false`). A concrete array overrides it;
   * `[]` means private.
   */
  protected readonly newFamilyIds = signal<string[] | null>(null);
  /** What the picker's selector shows: the explicit choice, else every family. */
  protected readonly newFamilyIdsDisplay = computed(
    () => this.newFamilyIds() ?? this.allFamilyIds(),
  );
  protected readonly recipePickerOpen = signal(false);
  /** Recipe ids already in the current page — marked in the picker. */
  protected readonly listRecipeIds = computed(() =>
    this.wishes()
      .map((w) => w.recipeId)
      .filter((rid): rid is string => !!rid),
  );

  // ── Edit wish dialog ──────────────────────────────────────────────────────
  protected readonly editOpen = signal(false);
  protected readonly editTarget = signal<WishesWish | null>(null);
  protected editLabel = '';
  protected editNote = '';
  protected readonly editFamilyIds = signal<string[]>([]);
  protected readonly savingItem = signal(false);

  // ── Gateways ──────────────────────────────────────────────────────────────
  protected readonly gatewayWish = signal<WishesWish | null>(null);
  protected readonly mealPlanPickerOpen = signal(false);
  protected readonly shoppingListPickerOpen = signal(false);
  protected readonly gatewaySearch = signal('');
  protected readonly gatewayFulfill = signal(false);
  protected gatewayServings: number | null = null;
  protected readonly mealPlanTargets = signal<PlanningMealPlan[]>([]);
  protected readonly shoppingListTargets = signal<PlanningShoppingList[]>([]);
  protected readonly targetsLoading = signal(false);
  private filterByName<T extends { name?: string }>(list: T[]): T[] {
    const q = this.gatewaySearch().trim().toLowerCase();
    return q ? list.filter((t) => (t.name ?? '').toLowerCase().includes(q)) : list;
  }
  protected readonly filteredMealPlans = computed(() => this.filterByName(this.mealPlanTargets()));
  protected readonly filteredShoppingLists = computed(() => this.filterByName(this.shoppingListTargets()));

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.load();
    this.api.listWishAuthors().subscribe((a) => this.authorOptions.set(a));
  }

  /**
   * Create payload fragment for `familyIds`. Untouched (`null`) omits the field so
   * the server shares with every family; sending `[]` instead would silently make
   * the wish private.
   */
  private newFamilyIdsPayload(): { familyIds?: string[] } {
    const ids = this.newFamilyIds();
    return ids === null ? {} : { familyIds: ids };
  }

  /** Picker selector wrote a concrete set (possibly empty = private). */
  protected onNewFamilyIdsChange(ids: string[]): void {
    this.newFamilyIds.set(ids);
  }

  protected formatDate(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleDateString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
        })
      : '';
  }

  // ── Loading & filters ─────────────────────────────────────────────────────
  private fetch() {
    const src = this.source() || undefined;
    const fIds = this.familyIds().length ? this.familyIds().join(',') : undefined;
    const aIds = this.authorIds().length ? this.authorIds().join(',') : undefined;
    return this.api.listWishes(this.fulfilledParam(), src, fIds, aIds, this.pageSize, this.offset());
  }

  private load(): void {
    this.loading.set(true);
    this.fetch().subscribe({
      next: (res) => {
        this.wishes.set(res.wishes ?? []);
        this.total.set(res.total ?? 0);
        this.loadCovers(res.wishes ?? []);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  /** Silent refetch of the current page after a mutation. */
  private refresh(): void {
    this.fetch().subscribe({
      next: (res) => {
        this.wishes.set(res.wishes ?? []);
        this.total.set(res.total ?? 0);
        this.loadCovers(res.wishes ?? []);
      },
    });
  }

  /**
   * Fetch cover images for accessible recipe wishes so the table can show
   * thumbnails. Payloads carry only ids, so each recipe is fetched once
   * (deduped, best-effort — a failure just leaves the fallback icon).
   */
  private loadCovers(wishes: WishesWish[]): void {
    for (const w of wishes) {
      const id = w.recipeId;
      if (!id || w.recipeAccessible === false || this.covers()[id]) {
        continue;
      }
      this.recipesApi.getRecipe(id).subscribe({
        next: (r) => this.covers.update((m) => ({ ...m, [id]: { id: r.id, images: r.images } })),
        error: () => {},
      });
    }
  }

  protected onStatusChange(s: WishStatus): void {
    this.status.set(s);
    this.offset.set(0);
    this.load();
  }
  protected onSourceChange(s: SourceValue): void {
    this.source.set(s);
    this.offset.set(0);
    this.load();
  }
  protected onFamilyIdsChange(ids: string[]): void {
    this.familyIds.set(ids);
    this.offset.set(0);
    this.load();
  }
  protected onAuthorIdsChange(ids: string[]): void {
    this.authorIds.set(ids);
    this.offset.set(0);
    this.load();
  }
  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  // ── Add (via the shared recipe picker) ────────────────────────────────────
  protected openRecipePicker(): void {
    this.recipePickerOpen.set(true);
  }

  /** Add a recipe wish from the picker; it stays open so several can be added. */
  protected onPickRecipe(r: RecipesRecipeWithRelations): void {
    if (!r.id) {
      return;
    }
    this.api.createWish({ recipeId: r.id, ...this.newFamilyIdsPayload() }).subscribe({
      next: () => this.refresh(),
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Add a free-text wish typed into the picker's no-match fallback. */
  protected onPickFreeText(label: string): void {
    const text = label.trim();
    if (!text) {
      return;
    }
    this.api.createWish({ label: text, ...this.newFamilyIdsPayload() }).subscribe({
      next: () => this.refresh(),
      error: (err: ApiError) => this.error(err),
    });
  }

  // ── Fulfill / reactivate ──────────────────────────────────────────────────
  /** Wish ids with an in-flight fulfill toggle (checkbox shows the target state, disabled). */
  protected readonly pendingFulfill = signal<ReadonlySet<string>>(new Set());
  protected fulfillPending(w: WishesWish): boolean {
    return !!w.id && this.pendingFulfill().has(w.id);
  }
  /** Optimistic checkbox state: the toggled target while pending, else the real value. */
  protected fulfillChecked(w: WishesWish): boolean {
    return this.fulfillPending(w) ? !w.fulfilledAt : !!w.fulfilledAt;
  }
  private setPending(id: string, on: boolean): void {
    const next = new Set(this.pendingFulfill());
    on ? next.add(id) : next.delete(id);
    this.pendingFulfill.set(next);
  }

  protected toggleFulfill(wish: WishesWish): void {
    const id = wish.id;
    if (!id || this.fulfillPending(wish)) {
      return;
    }
    const wasFulfilled = !!wish.fulfilledAt;
    this.setPending(id, true);
    const req = wasFulfilled ? this.api.unfulfillWish(id) : this.api.fulfillWish(id);
    req.subscribe({
      // The wish leaves the current view, so refetch to sync the page + total.
      next: () => {
        this.setPending(id, false);
        this.refresh();
        this.toast(wasFulfilled ? 'wishes.wishReactivated' : 'wishes.wishFulfilled');
      },
      error: (err: ApiError) => {
        this.setPending(id, false);
        this.error(err);
      },
    });
  }

  // ── Edit / delete ─────────────────────────────────────────────────────────
  protected openEdit(wish: WishesWish): void {
    this.editTarget.set(wish);
    this.editLabel = wish.label ?? '';
    this.editNote = wish.note ?? '';
    this.editFamilyIds.set([]);
    this.editOpen.set(true);
    // familyIds is empty in the list payload — fetch the real grants for this wish.
    this.api.listWishFamilyShares(wish.id!).subscribe({
      next: (ids) => this.editFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  protected saveEdit(): void {
    const wish = this.editTarget();
    if (!wish?.id || this.savingItem()) {
      return;
    }
    // Preserve the wish kind: recipe wishes keep recipeId, free-text keep the label.
    const input: WishesWishInput = wish.recipeId
      ? { recipeId: wish.recipeId, note: this.editNote.trim() || undefined, familyIds: this.editFamilyIds() }
      : { label: this.editLabel.trim(), note: this.editNote.trim() || undefined, familyIds: this.editFamilyIds() };
    if (!wish.recipeId && !input.label) {
      return;
    }
    this.savingItem.set(true);
    this.api.updateWish(wish.id, input).subscribe({
      next: () => {
        this.savingItem.set(false);
        this.editOpen.set(false);
        this.refresh();
        this.toast('wishes.updated');
      },
      error: (err: ApiError) => {
        this.savingItem.set(false);
        this.error(err);
      },
    });
  }

  protected confirmDelete(wish: WishesWish): void {
    if (!wish.id) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('wishes.removeConfirmHeader'),
      message: this.translate.instant('wishes.removeConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteWish(wish.id!).subscribe({
          next: () => {
            this.toast('wishes.removed');
            this.refresh();
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  /** Per-wish menu. Gateways are recipe-only and hidden for private/inaccessible recipes. */
  protected menuItems(wish: WishesWish): CardMenuItem[] {
    const menu: CardMenuItem[] = [
      { label: this.translate.instant('wishes.editWish'), icon: 'pi pi-pencil', action: () => this.openEdit(wish) },
    ];
    const gateways = !!wish.recipeId && wish.recipeAccessible !== false && !wish.fulfilledAt;
    if (gateways) {
      menu.push({ label: this.translate.instant('wishes.addToMealPlan'), icon: 'pi pi-calendar', action: () => this.openMealPlanPicker(wish) });
      menu.push({ label: this.translate.instant('wishes.addToShoppingList'), icon: 'pi pi-shopping-cart', action: () => this.openShoppingListPicker(wish) });
    }
    menu.push({ label: this.translate.instant('common.delete'), icon: 'pi pi-trash', danger: true, separatorBefore: true, action: () => this.confirmDelete(wish) });
    return menu;
  }

  // ── Gateways ──────────────────────────────────────────────────────────────
  private mayEditTarget(t: PlanningMealPlan | PlanningShoppingList): boolean {
    return (t.source ?? 'mine') === 'mine' || canEdit(t.permission);
  }

  protected openMealPlanPicker(wish: WishesWish): void {
    this.gatewayWish.set(wish);
    this.gatewaySearch.set('');
    this.gatewayFulfill.set(false);
    this.mealPlanTargets.set([]);
    this.mealPlanPickerOpen.set(true);
    this.targetsLoading.set(true);
    this.mealPlansApi.listMealPlans(false).subscribe({
      next: (p) => {
        this.mealPlanTargets.set(p.filter((x) => this.mayEditTarget(x)));
        this.targetsLoading.set(false);
      },
      error: () => this.targetsLoading.set(false),
    });
  }

  protected openShoppingListPicker(wish: WishesWish): void {
    this.gatewayWish.set(wish);
    this.gatewaySearch.set('');
    this.gatewayFulfill.set(false);
    this.gatewayServings = null;
    this.shoppingListTargets.set([]);
    this.shoppingListPickerOpen.set(true);
    this.targetsLoading.set(true);
    this.shoppingListsApi.listShoppingLists(false).subscribe({
      next: (l) => {
        this.shoppingListTargets.set(l.filter((x) => this.mayEditTarget(x)));
        this.targetsLoading.set(false);
      },
      error: () => this.targetsLoading.set(false),
    });
  }

  protected sendToMealPlan(plan: PlanningMealPlan): void {
    const wish = this.gatewayWish();
    if (!wish?.id || !plan.id) {
      return;
    }
    this.api.addWishToMealPlan(wish.id, plan.id, this.gatewayFulfill()).subscribe({
      next: () => {
        this.mealPlanPickerOpen.set(false);
        this.toast('wishes.addedToMealPlan');
        this.refresh();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected sendToShoppingList(sl: PlanningShoppingList): void {
    const wish = this.gatewayWish();
    if (!wish?.id || !sl.id) {
      return;
    }
    const servings = this.gatewayServings && this.gatewayServings > 0 ? this.gatewayServings : undefined;
    this.api.addWishToShoppingList(wish.id, sl.id, servings, this.gatewayFulfill()).subscribe({
      next: (res) => {
        this.shoppingListPickerOpen.set(false);
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('wishes.addedToShoppingList', { count: res.addedCount ?? 0 }),
        });
        this.refresh();
      },
      error: (err: ApiError) => this.error(err),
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
