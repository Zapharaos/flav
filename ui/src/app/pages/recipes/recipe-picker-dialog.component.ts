import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  model,
  output,
  signal,
  untracked,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Skeleton } from 'primeng/skeleton';
import { Paginator, PaginatorState } from 'primeng/paginator';

import { RecipesRecipeWithRelations, RecipesSuggestedRecipe } from '@core/api';
import { RecipeDensityService, RecipeFacade, RecipeQuery } from '@core/recipes';
import { LanguageService } from '@core/i18n/language.service';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';
import { RecipeCoverComponent } from './recipe-cover.component';

const PAGE_SIZE = 12;
/** Batch size for the scored suggestions feed ("see more" re-fetches this many). */
const SUGGEST_LIMIT = 25;
/** Sentinel sort value for the scored suggestion feed. */
const SORT_SUGGESTIONS = 'suggestions';

/**
 * Recipe picker dialog for adding a recipe to a meal plan or shopping list.
 *
 * A single sorted list: search + filters + a sort selector whose first option
 * ("Suggestions") swaps the raw accessible listing for the server-scored feed.
 * "Au hasard" (random draw) and "Texte libre" are lightweight actions, not modes.
 */
@Component({
  selector: 'app-recipe-picker-dialog',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    MultiSelect,
    Select,
    FamilySharesSelectComponent,
    Paginator,
    NgTemplateOutlet,
    Skeleton,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeCoverComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-picker-dialog.component.html',
})
export class RecipePickerDialogComponent {
  private readonly facade = inject(RecipeFacade);
  protected readonly vocab = inject(VocabService);
  protected readonly density = inject(RecipeDensityService);
  private readonly language = inject(LanguageService);
  private readonly translate = inject(TranslateService);

  /** Two-way visibility so callers can open/close with a signal. */
  readonly visible = model(false);
  readonly header = input<string>('');
  /** Show the "Texte libre" action (plans only). */
  readonly allowFreeText = input(false);
  /** Recipe ids already present in the target (plan/list) — marked / excluded. */
  readonly addedIds = input<readonly string[]>([]);
  /**
   * Recipe source: `owned` lists only the user's recipes; `accessible` lists
   * owned + shared recipes and excludes {@link addedIds} from the results.
   */
  readonly source = input<'owned' | 'accessible'>('owned');
  /** Show the "Au hasard" (random draw) action. */
  readonly enableRandom = input(false);
  /** Offer the scored "Suggestions" sort (the default when available). */
  readonly enableSuggestions = input(false);
  /** Plan/list context for the suggestion scoring & diversification. */
  readonly suggestionContext = input<{ mealPlanId?: string; shoppingListId?: string }>({});
  /** When opened, immediately draw a random recipe. */
  readonly autoDraw = input(false);
  /** Show the family-sharing selector in the toolbar (wishes only). */
  readonly showFamilySelect = input(false);
  /** Two-way family grants applied to wishes created from this picker. Empty = private. */
  readonly familyIds = model<string[]>([]);

  protected readonly addedSet = computed(() => new Set(this.addedIds()));

  readonly select = output<RecipesRecipeWithRelations>();
  readonly selectFreeText = output<string>();

  /** Phone: lines instead of cards. */
  protected readonly compact = signal(false);

  /** Collapsible filters panel + inline free-text entry visibility. */
  protected readonly filtersOpen = signal(false);
  protected readonly freeTextOpen = signal(false);
  protected freeText = '';

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);

  /** Randomizer state: the currently drawn recipe, in-flight flag and empty-set (404) flag. */
  protected readonly drawn = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly drawing = signal(false);
  protected readonly drawEmpty = signal(false);

  /** Scored feed state (accumulated across "see more" batches). */
  protected readonly suggestions = signal<RecipesSuggestedRecipe[]>([]);
  protected readonly suggestLoading = signal(false);
  /** True once a batch returns fewer than the limit — no more to fetch. */
  protected readonly suggestExhausted = signal(false);

  protected readonly search = new FormControl('', { nonNullable: true });
  protected statusFilter: string[] = [];
  protected courseFilter: string[] = [];
  protected difficultyFilter: string[] = [];
  protected dietFilter: string[] = [];
  /** Active sort; `suggestions` swaps the raw listing for the scored feed. */
  protected readonly sort = signal<string>('title:asc');
  protected readonly usingSuggestions = computed(() => this.sort() === SORT_SUGGESTIONS);
  /** The results area shows the random draw (single card) instead of the list. */
  protected readonly randomView = computed(
    () => this.drawing() || !!this.drawn() || this.drawEmpty(),
  );

  /** Sort options; "Suggestions" first when enabled, then the standard sorts. */
  protected readonly sortOptions = computed(() => {
    const opts: { value: string; label: string }[] = (
      [
        ['title:asc', 'recipes.sort.titleAsc'],
        ['createdAt:desc', 'recipes.sort.newest'],
        ['createdAt:asc', 'recipes.sort.oldest'],
        ['prepTimeMinutes:asc', 'recipes.sort.prepAsc'],
      ] as const
    ).map(([value, key]) => ({ value, label: this.vocab.label('', key) || key }));
    if (this.enableSuggestions()) {
      opts.unshift({
        value: SORT_SUGGESTIONS,
        label: this.vocab.label('', 'recipes.picker.sortSuggestions') || 'Suggestions',
      });
    }
    return opts;
  });

  /** A trimmed query with no results — eligible for the free-text fallback (list sorts only). */
  protected readonly canAddFreeText = computed(
    () =>
      this.allowFreeText() &&
      !this.usingSuggestions() &&
      !this.loading() &&
      this.recipes().length === 0 &&
      !!this.search.value.trim(),
  );

  constructor() {
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.applyFilters());
    // (Re)load whenever the dialog opens. Track only `visible`; the body reads other
    // signals, so run it untracked to avoid re-firing on every filter/sort change.
    effect(() => {
      if (this.visible()) {
        untracked(() => {
          this.reset();
          this.reload();
          if (this.autoDraw()) {
            this.draw();
          }
        });
      }
    });
  }

  /** Change the active sort and reload from the top. */
  protected onSort(value: string): void {
    this.sort.set(value);
    this.offset.set(0);
    this.reload();
  }

  protected applyFilters(): void {
    this.offset.set(0);
    this.reload();
  }

  /** Load the active list from scratch (scored feed or raw accessible listing). */
  private reload(): void {
    if (this.usingSuggestions()) {
      this.suggestions.set([]);
      this.suggestExhausted.set(false);
      this.loadSuggestions(false);
    } else {
      this.load();
    }
  }

  protected activeFilterCount(): number {
    return (
      this.statusFilter.length +
      this.courseFilter.length +
      this.difficultyFilter.length +
      this.dietFilter.length
    );
  }

  /** Clear every active filter and reload. */
  protected clearFilters(): void {
    this.statusFilter = [];
    this.courseFilter = [];
    this.difficultyFilter = [];
    this.dietFilter = [];
    this.applyFilters();
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  /**
   * Add a recipe from the grid. The dialog stays open so several can be added in a
   * row; the parent's `addedIds` marks it, in place so nothing moves under the finger.
   */
  protected pick(r: RecipesRecipeWithRelations): void {
    this.select.emit(r);
  }

  /** Fetch the next scored batch, excluding already-shown ids to keep results varied. */
  protected loadSuggestions(append: boolean): void {
    this.suggestLoading.set(true);
    const shown = append ? this.suggestions().map((s) => s.id).filter((id): id is string => !!id) : [];
    const exclude = [...new Set([...this.addedIds(), ...shown])];
    this.facade.suggestions(this.suggestionQuery(exclude)).subscribe({
      next: (items) => {
        const batch = items ?? [];
        this.suggestions.update((cur) => (append ? [...cur, ...batch] : batch));
        this.suggestExhausted.set(batch.length < SUGGEST_LIMIT);
        this.suggestLoading.set(false);
      },
      error: () => {
        this.suggestExhausted.set(true);
        this.suggestLoading.set(false);
      },
    });
  }

  /** Localized reason badge for a suggested recipe (combines with lastCookedAt). */
  protected reasonLabel(s: Pick<RecipesSuggestedRecipe, 'reason' | 'lastCookedAt'>): string {
    switch (s.reason) {
      case 'never_cooked':
        return this.translate.instant('recipes.picker.reason.never_cooked');
      case 'long_ago':
        return s.lastCookedAt
          ? this.translate.instant('recipes.picker.reason.long_ago_date', {
              date: this.formatDate(s.lastCookedAt),
            })
          : this.translate.instant('recipes.picker.reason.long_ago');
      case 'recent':
        return this.translate.instant('recipes.picker.reason.recent');
      default:
        return '';
    }
  }

  private formatDate(iso: string): string {
    return new Date(iso).toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'short',
      year: 'numeric',
    });
  }

  /**
   * Draw a random accessible recipe honoring the active filters, excluding the
   * already-added recipes and the currently shown draw. A 404 (empty filtered set)
   * flips {@link drawEmpty} instead of erroring.
   */
  protected draw(): void {
    this.drawing.set(true);
    this.drawEmpty.set(false);
    const drawnId = this.drawn()?.id;
    const exclude = [...new Set([...this.addedIds(), ...(drawnId ? [drawnId] : [])])];
    this.facade.random({ ...this.filters(), exclude }).subscribe({
      next: (r) => {
        this.drawn.set(r);
        this.drawing.set(false);
      },
      error: () => {
        this.drawn.set(null);
        this.drawEmpty.set(true);
        this.drawing.set(false);
      },
    });
  }

  /** Add the drawn recipe, then draw a fresh one so the "surprise me" loop continues. */
  protected pickDrawn(): void {
    const r = this.drawn();
    if (r) {
      this.select.emit(r);
      this.draw();
    }
  }

  /** Leave the random draw and go back to the list. */
  protected clearDrawn(): void {
    this.drawn.set(null);
    this.drawEmpty.set(false);
  }

  /** Re-fetch the scored suggestions from scratch (the slight randomness varies them). */
  protected refreshSuggestions(): void {
    this.suggestions.set([]);
    this.suggestExhausted.set(false);
    this.loadSuggestions(false);
  }

  /** Reveal the inline free-text entry, seeding it with the current search text. */
  protected openFreeText(): void {
    this.freeText = this.search.value.trim();
    this.freeTextOpen.set(true);
  }

  /** Emit the typed free-text entry (plans only) and close the dialog. */
  protected addFreeText(): void {
    const text = this.freeText.trim();
    if (text) {
      this.selectFreeText.emit(text);
      this.visible.set(false);
    }
  }

  private reset(): void {
    this.compact.set(matchMedia('(max-width: 639.98px)').matches);
    this.offset.set(0);
    this.drawn.set(null);
    this.drawEmpty.set(false);
    this.suggestions.set([]);
    this.suggestExhausted.set(false);
    this.filtersOpen.set(false);
    this.freeTextOpen.set(false);
    this.freeText = '';
    this.sort.set(this.enableSuggestions() ? SORT_SUGGESTIONS : 'title:asc');
  }

  /** The active filters (search + selects), shared by every query. */
  private filters(): Pick<RecipeQuery, 'q' | 'status' | 'course' | 'difficulty' | 'diet'> {
    return {
      q: this.search.value.trim() || undefined,
      status: this.statusFilter,
      course: this.courseFilter,
      difficulty: this.difficultyFilter,
      diet: this.dietFilter,
    };
  }

  private query(): RecipeQuery {
    const [sortBy, sortDir] = this.sort().split(':');
    return {
      ...this.filters(),
      // In `accessible` mode, keep already-added recipes out of the results.
      exclude: this.source() === 'accessible' ? [...this.addedIds()] : undefined,
      sortBy,
      sortDir,
      limit: this.pageSize,
      offset: this.offset(),
    };
  }

  /** Query for the scored suggestions feed: filters + context + accumulated exclude. */
  private suggestionQuery(exclude: string[]): RecipeQuery {
    return {
      ...this.filters(),
      exclude,
      mealPlanId: this.suggestionContext().mealPlanId,
      shoppingListId: this.suggestionContext().shoppingListId,
      limit: SUGGEST_LIMIT,
    };
  }

  private load(): void {
    this.loading.set(true);
    const q = this.query();
    const source$ = this.source() === 'accessible' ? this.facade.accessible(q) : this.facade.list(q);
    source$.subscribe({
      next: (res) => {
        this.recipes.set(res.items ?? []);
        this.total.set(res.total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }
}
