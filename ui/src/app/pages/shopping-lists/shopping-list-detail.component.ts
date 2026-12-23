import {
  ChangeDetectionStrategy,
  Component,
  computed,
  DestroyRef,
  HostListener,
  inject,
  input,
  OnInit,
  signal,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { filter, forkJoin, interval, Observable, Subscription } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { InputNumber } from 'primeng/inputnumber';
import { Checkbox } from 'primeng/checkbox';
import { Select } from 'primeng/select';
import { Skeleton } from 'primeng/skeleton';
import { SelectButton } from 'primeng/selectbutton';

import {
  MealPlansService,
  PlanningAggregatedIngredient,
  PlanningAggregatedSource,
  PlanningMealPlan,
  PlanningRecipeGroup,
  PlanningShoppingListDetail,
  PlanningShoppingListShare,
  RecipesRecipeWithRelations,
  ShoppingListsService,
} from '@core/api';

import { ApiError } from '@core/auth';
import { LibraryLookupService } from '@core/recipes';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { VocabService } from '@shared/vocab/vocab.service';
import { ComboboxComponent } from '@shared/components/combobox/combobox.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { CardMenuComponent, CardMenuItem } from '@shared/components/card-menu/card-menu.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { ShareSummaryComponent } from '@shared/components/share-summary/share-summary.component';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { SwipeAction, SwipeRowComponent } from '@shared/components/swipe-row/swipe-row.component';
import { absoluteUrl } from '@shared/utils/url';
import { canEdit, isOwner } from '@shared/utils/permission';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';
import { RecipePickerDialogComponent } from '../recipes/recipe-picker-dialog.component';

/** How often the list is read again, to see what the others checked. */
const REFRESH_MS = 10_000;

@Component({
  selector: 'app-shopping-list-detail',
  imports: [
    FamilySharesSelectComponent,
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
    SelectButton,
    NgTemplateOutlet,
    CardMenuComponent,
    ShareDialogComponent,
    ShareSummaryComponent,
    UserAvatarComponent,
    ComboboxComponent,
    LibraryThumbComponent,
    SwipeRowComponent,
    RecipeCoverComponent,
    RecipePickerDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shopping-list-detail.component.html',
  providers: [LibraryLookupService],
})
export class ShoppingListDetailComponent implements OnInit {
  private readonly api = inject(ShoppingListsService);
  private readonly mealPlansApi = inject(MealPlansService);
  private readonly libraryLookup = inject(LibraryLookupService);
  private readonly language = inject(LanguageService);
  private readonly router = inject(Router);

  private readonly destroyRef = inject(DestroyRef);
  private readonly route = inject(ActivatedRoute);
  /** Set from `?share=1` (quick action from the list) to auto-open the share dialog once loaded. */
  private autoShare = false;
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  protected readonly vocab = inject(VocabService);

  readonly id = input.required<string>();

  /** Absolute URL of this page, offered for copy / native share. */
  protected readonly shareUrl = computed(() => absoluteUrl('/app/shopping-lists/' + this.id()));

  /** Current grouping of the checklist: flat by-recipe or aggregated by-ingredient. */
  protected readonly viewMode = signal<'recipe' | 'ingredient'>('recipe');
  protected readonly viewOptions = computed(() => [
    { label: this.translate.instant('shoppingLists.viewByRecipe'), value: 'recipe' },
    { label: this.translate.instant('shoppingLists.viewByIngredient'), value: 'ingredient' },
  ]);
  /** Aggregated ingredient rows whose per-recipe source breakdown is expanded. */
  protected readonly expanded = signal<ReadonlySet<string>>(new Set());

  protected readonly list = signal<PlanningShoppingListDetail | null>(null);
  protected readonly loading = signal(false);
  protected readonly myMealPlans = signal<PlanningMealPlan[]>([]);
  protected readonly recipePickerOpen = signal(false);
  /** Recipe group whose servings are being edited (opens the servings dialog). */
  protected readonly servingsGroup = signal<PlanningRecipeGroup | null>(null);
  protected servingsValue: number | null = null;
  protected readonly savingServings = signal(false);
  protected readonly mealPlanPickerOpen = signal(false);
  /** Meal-plan picker: search text + active/archived filter (active by default). */
  protected readonly mealPlanSearch = signal('');
  protected readonly mealPlanArchived = signal(false);
  protected readonly mealPlanLoading = signal(false);
  protected readonly filteredMealPlans = computed(() => {
    const q = this.mealPlanSearch().trim().toLowerCase();
    const plans = this.myMealPlans();
    return q ? plans.filter((p) => (p.name ?? '').toLowerCase().includes(q)) : plans;
  });
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<PlanningShoppingListShare[]>([]);
  protected readonly newName = signal('');
  protected newQty: number | null = null;
  protected newUnit = '';

  /** Shared-library ingredient names for the add combobox suggestions. */
  protected readonly ingredientNames = signal<string[]>([]);

  /** Bound to the combobox resolver inputs (stable references, backed by the facade). */
  protected readonly ingredientIdResolver = this.libraryLookup.idResolver('ingredient');

  protected readonly owner = computed(() => isOwner(this.list()?.permission));
  protected readonly editable = computed(() => canEdit(this.list()?.permission));

  private readonly families = inject(FamiliesStore);
  /** Groups the list is shared with; empty = private. */
  protected readonly editFamilyIds = signal<string[]>([]);
  /**
   * Family grants are the owner's call — an edit-permission recipient gets a 403.
   * Hide the selector and omit the field for everyone else.
   */
  protected readonly canShareFamilies = computed(
    () => this.owner() && this.families.families().length > 0,
  );

  // ── Family grants on the share dialog (per-group toggles) ─────────────────
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);

  private reloadFamilyShares(): void {
    this.api.listShoppingListFamilyShares(this.id()).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.shareShoppingListWithFamily(this.id(), familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.api.unshareShoppingListFromFamily(this.id(), familyId));
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
  }

  // ── Shopping mode (full-screen, checks-only) ──────────────────────────────
  /** Distraction-free "I'm shopping" overlay: only checks + view switch remain. */
  protected readonly shoppingMode = signal(false);
  /** Add/edit/delete/servings actions are hidden while shopping (checks stay on). */
  protected readonly canManage = computed(() => this.editable() && !this.shoppingMode());

  private wakeLock: WakeLockSentinel | null = null;

  protected enterShoppingMode(): void {
    // In a shop, one line per product: not the same onion once per recipe.
    this.setViewMode('ingredient');
    this.shoppingMode.set(true);
    this.requestWakeLock();
  }

  protected exitShoppingMode(): void {
    this.shoppingMode.set(false);
    void this.wakeLock?.release().catch(() => undefined);
    this.wakeLock = null;
  }

  /** Close the shopping overlay on Escape (no-op otherwise). */
  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    if (this.shoppingMode()) {
      this.exitShoppingMode();
    }
  }

  /** Re-acquire the screen wake lock when returning to the tab (locks drop on hide). */
  @HostListener('document:visibilitychange')
  protected onVisibilityChange(): void {
    if (document.visibilityState === 'visible' && this.list()) {
      this.refresh();
    }
    if (this.shoppingMode() && document.visibilityState === 'visible' && !this.wakeLock) {
      this.requestWakeLock();
    }
  }

  private requestWakeLock(): void {
    if (typeof navigator === 'undefined' || !('wakeLock' in navigator)) {
      return;
    }
    // Best-effort: unsupported browsers or a denied request must not break shopping mode.
    navigator.wakeLock
      .request('screen')
      .then((lock) => {
        this.wakeLock = lock;
        lock.addEventListener('release', () => (this.wakeLock = null));
      })
      .catch(() => {
        this.wakeLock = null;
      });
  }
  protected readonly archived = computed(() => !!this.list()?.archivedAt);
  protected readonly items = computed(() =>
    [...(this.list()?.items ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );
  /**
   * Lines shown at the bottom: those already checked when the list was opened or the view
   * changed. A line checked since then stays in place, so nothing moves under the finger.
   */
  private readonly sunk = signal<ReadonlySet<string>>(new Set());

  private sinkChecked(): void {
    const checked = (this.list()?.byIngredient ?? []).filter((ing) => this.checkedView(ing));
    this.sunk.set(new Set(checked.map((ing) => this.aggKey(ing))));
  }

  protected setViewMode(mode: 'recipe' | 'ingredient'): void {
    this.sinkChecked();
    this.viewMode.set(mode);
  }

  private sinkLast(items: PlanningAggregatedIngredient[]): PlanningAggregatedIngredient[] {
    const isSunk = (ing: PlanningAggregatedIngredient) =>
      Number(this.sunk().has(this.aggKey(this.globalFor(ing))));
    return [...items].sort((a, b) => isSunk(a) - isSunk(b));
  }

  /**
   * Backend-computed "by recipe" view; the manual bucket (no recipeId) sorts last.
   */
  protected readonly byRecipe = computed<PlanningRecipeGroup[]>(() =>
    (this.list()?.byRecipe ?? []).map((g) => ({
      ...g,
      ingredients: this.sinkLast(g.ingredients ?? []),
    })),
  );
  /** Recipe ids already contributing to this list — highlighted in the recipe picker. */
  protected readonly listRecipeIds = computed(() =>
    this.byRecipe()
      .map((g) => g.recipeId)
      .filter((id): id is string => !!id),
  );
  /** Backend "by ingredient" view (alphabetical). */
  protected readonly byIngredient = computed<PlanningAggregatedIngredient[]>(() =>
    this.sinkLast(this.list()?.byIngredient ?? []),
  );

  /**
   * Maps every underlying itemId to its GLOBAL aggregated line (from byIngredient).
   * Lets the by-recipe view resolve, for a per-recipe ingredient, the cross-recipe
   * total / checked state / full source breakdown — matched by shared itemId so it
   * stays correct even when metric normalization changes the display unit.
   */
  private readonly globalByItemId = computed(() => {
    const map = new Map<string, PlanningAggregatedIngredient>();
    for (const ing of this.list()?.byIngredient ?? []) {
      for (const s of ing.sources ?? []) {
        if (s.itemId) {
          map.set(s.itemId, ing);
        }
      }
    }
    return map;
  });

  /** Resolve the global aggregated line for a per-recipe ingredient (via its items). */
  protected globalFor(groupIng: PlanningAggregatedIngredient): PlanningAggregatedIngredient {
    const firstId = (groupIng.sources ?? []).find((s) => s.itemId)?.itemId;
    return (firstId && this.globalByItemId().get(firstId)) || groupIng;
  }
  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.autoShare = this.route.snapshot.queryParamMap.get('share') === '1';
    this.load();
    interval(REFRESH_MS)
      .pipe(
        filter(() => document.visibilityState === 'visible' && !!this.list() && !this.archived()),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe(() => this.refresh());
    this.destroyRef.onDestroy(() => this.refreshing?.unsubscribe());
    this.libraryLookup.refresh('ingredient').subscribe((list) => {
      this.ingredientNames.set(list.map((i) => i.name ?? '').filter(Boolean));
    });
  }

  protected ingredientIdByName(name: string | null | undefined): string | undefined {
    return this.libraryLookup.idByName('ingredient', name);
  }

  /** Stable key for an aggregated row (ingredientId falls back to name + unit). */
  protected aggKey(ing: PlanningAggregatedIngredient): string {
    return ing.ingredientId ?? `${ing.name ?? ''}|${ing.unit ?? ''}`;
  }

  /**
   * Expansion key: the same ingredient can appear once per recipe group in the
   * by-recipe view, so we namespace by a scope (recipe id / "all") to keep each
   * row's disclosure independent.
   */
  protected rowKey(ing: PlanningAggregatedIngredient, scope: string): string {
    return `${scope}|${this.aggKey(ing)}`;
  }

  protected isExpanded(key: string): boolean {
    return this.expanded().has(key);
  }

  protected toggleExpand(key: string): void {
    const next = new Set(this.expanded());
    next.has(key) ? next.delete(key) : next.add(key);
    this.expanded.set(next);
  }

  /** Checks not yet confirmed by the list read back from the server: line key → wanted state. */
  private readonly pendingChecks = signal<ReadonlyMap<string, boolean>>(new Map());
  /** Among them, those the server has saved: the next read of the list contains them. */
  private readonly savedChecks = new Set<string>();
  private readonly sendingChecks = new Set<string>();
  private refreshing?: Subscription;

  protected checkedView(ing: PlanningAggregatedIngredient): boolean {
    return this.pendingChecks().get(this.aggKey(ing)) ?? !!ing.checked;
  }

  private clearPending(keys: string[]): void {
    const next = new Map(this.pendingChecks());
    for (const key of keys) {
      next.delete(key);
      this.savedChecks.delete(key);
    }
    this.pendingChecks.set(next);
  }

  /** Check/uncheck an aggregated ingredient, shown at once and saved in the background. */
  protected toggleAggregated(ing: PlanningAggregatedIngredient): void {
    const itemIds = (ing.sources ?? []).map((s) => s.itemId).filter((id): id is string => !!id);
    if (!this.editable() || !itemIds.length) {
      return;
    }
    const key = this.aggKey(ing);
    this.pendingChecks.set(new Map(this.pendingChecks()).set(key, !this.checkedView(ing)));
    this.savedChecks.delete(key);
    if (!this.sendingChecks.has(key)) {
      this.sendCheck(key, itemIds);
    }
  }

  /**
   * There is no persisted entity for an aggregated line, so every underlying item is
   * patched, then the list is read again for the recalculated views.
   */
  private sendCheck(key: string, itemIds: string[]): void {
    const checked = !!this.pendingChecks().get(key);
    this.sendingChecks.add(key);
    forkJoin(
      itemIds.map((itemId) => this.api.updateShoppingListItem(this.id(), itemId, { checked })),
    ).subscribe({
      next: () => {
        this.sendingChecks.delete(key);
        if (this.pendingChecks().get(key) !== checked) {
          this.sendCheck(key, itemIds); // toggled again meanwhile
          return;
        }
        this.savedChecks.add(key);
        this.refresh();
      },
      error: (err: ApiError) => {
        this.sendingChecks.delete(key);
        this.clearPending([key]);
        this.error(err);
        this.refresh();
      },
    });
  }

  /**
   * Delete a whole aggregated line: there is no persisted group entity, so we
   * delete every underlying source item in parallel, then refetch the views.
   */
  protected removeAggregated(ing: PlanningAggregatedIngredient): void {
    if (!this.editable()) {
      return;
    }
    const itemIds = (ing.sources ?? []).map((s) => s.itemId).filter((id): id is string => !!id);
    if (!itemIds.length) {
      return;
    }
    forkJoin(itemIds.map((itemId) => this.api.removeShoppingListItem(this.id(), itemId))).subscribe({
      next: () => this.refresh(),
      error: (err: ApiError) => {
        this.error(err);
        this.refresh();
      },
    });
  }

  /** Delete a single contribution (one source) of an aggregated line. */
  protected removeSource(source: PlanningAggregatedSource): void {
    if (!source.itemId || !this.editable()) {
      return;
    }
    this.api.removeShoppingListItem(this.id(), source.itemId).subscribe({
      next: () => this.refresh(),
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Silent refetch of the detail (no full-page spinner) to sync the recalculated views. */
  private refresh(): void {
    this.refreshing?.unsubscribe();
    const saved = [...this.savedChecks];
    this.refreshing = this.api.getShoppingList(this.id()).subscribe({
      next: (l) => {
        this.list.set(l);
        // A line toggled again since is no longer in savedChecks: keep what the user sees.
        this.clearPending(saved.filter((key) => this.savedChecks.has(key)));
      },
      error: () => {},
    });
  }

  /** Show the list returned by a change; a read started before it would be outdated. */
  private apply(l: PlanningShoppingListDetail): void {
    this.refreshing?.unsubscribe();
    this.list.set(l);
    if (this.savedChecks.size) {
      this.refresh();
    }
  }

  /** Remove every item sourced from a recipe in one call (only for real recipe groups). */
  protected removeRecipe(group: PlanningRecipeGroup): void {
    const recipeId = group.recipeId;
    if (!recipeId || !this.editable()) {
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.removeRecipeConfirmHeader'),
      message: this.translate.instant('shoppingLists.removeRecipeConfirm', {
        recipe: group.recipeTitle || this.translate.instant('mealPlans.recipe'),
      }),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('shoppingLists.removeRecipe'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.removeShoppingListRecipe(this.id(), recipeId).subscribe({
          next: (result) => {
            if (result.list) {
              this.apply(result.list);
            }
            this.messages.add({
              severity: 'success',
              summary: this.translate.instant('toast.success'),
              detail: this.translate.instant('shoppingLists.removedCount', {
                count: result.removedCount ?? 0,
              }),
            });
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  protected addItem(): void {
    const name = this.newName().trim();
    if (!name) {
      return;
    }
    this.api
      .addShoppingListItem(this.id(), {
        name,
        quantity: this.newQty ?? undefined,
        unit: this.newUnit || undefined,
        position: this.items().length,
      })
      .subscribe({
        next: (d) => {
          this.apply(d);
          this.newName.set('');
          this.newQty = null;
          this.newUnit = '';
        },
        error: (err: ApiError) => this.error(err),
      });
  }

  /**
   * Append a recipe's ingredients to the list, scaled to the recipe's own servings.
   * The picker adds in one click; servings tuning is a separate, explicit action.
   */
  protected generateFromRecipe(r: RecipesRecipeWithRelations): void {
    const recipeId = r.id;
    if (!recipeId) {
      return;
    }
    this.api.addShoppingListItemsFromRecipe(this.id(), recipeId).subscribe({
      next: (d) => {
        if (d.list) {
          this.apply(d.list);
        }
        // The picker closes itself on a grid pick; leaving it open lets the
        // randomizer "add & redraw" loop keep going.
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Open the servings dialog for a recipe group, seeded with its current servings. */
  protected openServingsEdit(group: PlanningRecipeGroup): void {
    this.servingsValue = group.servings ?? null;
    this.servingsGroup.set(group);
  }

  /**
   * Re-scale a recipe already in the list to N persons. This is a full replace
   * (remove + re-add) that resets the checked state of that recipe's items — the
   * dialog warns the user beforehand. An empty value reverts to the recipe's own
   * servings.
   */
  protected applyServings(): void {
    const group = this.servingsGroup();
    const recipeId = group?.recipeId;
    if (!recipeId) {
      return;
    }
    const servings = this.servingsValue && this.servingsValue > 0 ? this.servingsValue : undefined;
    this.savingServings.set(true);
    this.api.replaceShoppingListItemsFromRecipe(this.id(), recipeId, servings).subscribe({
      next: (res) => {
        if (res.list) {
          this.apply(res.list);
        }
        this.savingServings.set(false);
        this.servingsGroup.set(null);
        this.toast('shoppingLists.servingsUpdated');
      },
      error: (err: ApiError) => {
        this.savingServings.set(false);
        this.error(err);
      },
    });
  }

  /** Open the recipe picker to browse accessible-recipe suggestions. */
  protected openRecipeSuggestions(): void {
    this.recipePickerOpen.set(true);
  }

  protected openMealPlanPicker(): void {
    this.mealPlanSearch.set('');
    this.mealPlanArchived.set(false);
    this.mealPlanPickerOpen.set(true);
    this.loadMealPlans();
  }

  /** (Re)load the meal-plan picker list for the active/archived filter. */
  protected loadMealPlans(): void {
    this.mealPlanLoading.set(true);
    this.mealPlansApi.listMealPlans(this.mealPlanArchived()).subscribe({
      next: (p) => {
        this.myMealPlans.set(p);
        this.mealPlanLoading.set(false);
      },
      error: () => this.mealPlanLoading.set(false),
    });
  }

  protected onMealPlanTabChange(archived: boolean): void {
    this.mealPlanArchived.set(archived);
    this.loadMealPlans();
  }

  /** Locale-aware short date (the app doesn't register locale data for the date pipe). */
  protected formatDay(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleDateString(this.language.current(), {
          day: 'numeric',
          month: 'short',
          year: 'numeric',
        })
      : '';
  }

  protected generateFromMealPlan(p: PlanningMealPlan): void {
    if (!p.id) {
      return;
    }
    this.api.addShoppingListItemsFromMealPlan(this.id(), p.id).subscribe({
      next: (d) => {
        if (d.list) {
          this.apply(d.list);
        }
        this.mealPlanPickerOpen.set(false);
        this.toast('shoppingLists.generated');
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /**
   * Secondary header actions. The primary CTA and the archive toggle stay visible;
   * sharing is also reachable from the summary line under the title.
   */
  protected readonly menuItems = computed<CardMenuItem[]>(() => {
    this.language.current(); // re-translate the labels on language change
    const items: CardMenuItem[] = [];
    // Recipients get the dialog too, but link-only: they may pass the page on,
    // not see or change who has access.
    items.push({
      label: this.translate.instant('share.title'),
      icon: 'pi pi-share-alt',
      action: () => this.openShare(),
    });
    if (this.editable()) {
      items.push({
        label: this.translate.instant('common.edit'),
        icon: 'pi pi-pencil',
        action: () => this.openEditList(),
      });
    }
    if (this.owner()) {
      items.push({
        label: this.translate.instant('common.delete'),
        icon: 'pi pi-trash',
        danger: true,
        separatorBefore: true,
        action: () => this.confirmDelete(),
      });
    }
    return items;
  });

  protected readonly importItems = computed<CardMenuItem[]>(() => {
    this.language.current(); // re-translate the labels on language change
    return [
      {
        label: this.translate.instant('shoppingLists.fromRecipe'),
        icon: 'pi pi-book',
        action: () => this.openRecipeSuggestions(),
      },
      {
        label: this.translate.instant('shoppingLists.fromMealPlan'),
        icon: 'pi pi-calendar',
        action: () => this.openMealPlanPicker(),
      },
    ];
  });

  /** Lines left to buy. */
  protected readonly remaining = computed(
    () => (this.list()?.byIngredient ?? []).filter((ing) => !this.checkedView(ing)).length,
  );
  /** Nothing left to buy: finishing the list becomes the main action. */
  protected readonly allChecked = computed(
    () => !!this.list()?.byIngredient?.length && this.remaining() === 0,
  );

  protected swipeActions(ing: PlanningAggregatedIngredient): SwipeAction[] {
    return this.canManage()
      ? [
          {
            label: this.translate.instant('common.delete'),
            icon: 'pi pi-trash',
            danger: true,
            action: () => this.removeAggregated(ing),
          },
        ]
      : [];
  }

  /** Close the list; ask first when something is left to buy. */
  protected finish(): void {
    const count = this.remaining();
    if (!count) {
      this.toggleArchive();
      return;
    }
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.finishConfirmHeader'),
      message: this.translate.instant('shoppingLists.finishConfirm', { count }),
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('shoppingLists.archive'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.toggleArchive(),
    });
  }

  /** "Updated" timestamp: date + time, since a list can change several times a day. */
  protected formatUpdated(iso?: string): string {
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

  /** User + family grants, loaded with the page and refreshed after each mutation. */
  private loadShareState(): void {
    this.reloadFamilyShares();
    this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
  }

  protected openShare(): void {
    this.shareOpen.set(true);
  }

  protected doShare(req: ShareRequest): void {
    this.sharing.set(true);
    this.api.shareShoppingList(this.id(), { email: req.email, permission: req.permission }).subscribe({
      next: () => {
        this.sharing.set(false);
        // A permission change is not a new share — stay quiet.
        if (!req.update) {
          this.toast('share.shared');
        }
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => {
        this.sharing.set(false);
        this.error(err);
      },
    });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareShoppingList(this.id(), userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.api.listShoppingListShares(this.id()).subscribe((s) => this.shares.set(s));
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  // ── Edit list metadata (name / description / familyPrivate) ───────────────
  protected readonly editOpen = signal(false);
  protected readonly savingMeta = signal(false);
  protected editName = '';
  protected editDescription = '';

  protected openEditList(): void {
    const l = this.list();
    if (!l) {
      return;
    }
    this.editName = l.name ?? '';
    this.editDescription = l.description ?? '';
    this.editFamilyIds.set(l.familyIds ?? []);
    this.editOpen.set(true);
  }

  protected saveList(): void {
    const name = this.editName.trim();
    if (!name || this.savingMeta()) {
      return;
    }
    this.savingMeta.set(true);
    this.api
      .updateShoppingList(this.id(), {
        name,
        description: this.editDescription.trim() || undefined,
        // Omitted for non-owners: the backend 403s, and [] would revoke every grant.
        ...(this.canShareFamilies() ? { familyIds: this.editFamilyIds() } : {}),
      })
      .subscribe({
        next: (detail) => {
          this.savingMeta.set(false);
          this.editOpen.set(false);
          this.apply(detail);
          this.toast('shoppingLists.updated');
        },
        error: (err: ApiError) => {
          this.savingMeta.set(false);
          this.error(err);
        },
      });
  }

  /** Archive or restore the list; the endpoint returns the refreshed detail. */
  protected toggleArchive(): void {
    const id = this.id();
    const req = this.archived()
      ? this.api.unarchiveShoppingList(id)
      : this.api.archiveShoppingList(id);
    req.subscribe({
      next: (detail) => {
        this.apply(detail);
        this.exitShoppingMode();
        this.toast(this.archived() ? 'shoppingLists.archived' : 'shoppingLists.restored');
      },
      // A 400 shopping-list-name-conflict on restore is surfaced with its localized message.
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('shoppingLists.deleteConfirmHeader'),
      message: this.translate.instant('shoppingLists.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.deleteShoppingList(this.id()).subscribe({
          next: () => {
            this.toast('shoppingLists.deleted');
            void this.router.navigate(['/app/shopping-lists']);
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  private load(): void {
    this.loading.set(true);
    this.api.getShoppingList(this.id()).subscribe({
      next: (l) => {
        this.list.set(l);
        this.sinkChecked();
        this.loading.set(false);
        // The header summarizes who has access, so the grants are page data now —
        // not something the share dialog fetches on open. Owner-only: recipients
        // must not learn who else the owner shared with.
        if (this.owner()) {
          this.loadShareState();
        }
        if (this.autoShare && this.owner()) {
          this.autoShare = false;
          this.openShare();
        }
      },
      error: () => this.loading.set(false),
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
