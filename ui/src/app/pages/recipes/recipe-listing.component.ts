import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  contentChild,
  inject,
  input,
  OnInit,
  signal,
  TemplateRef,
} from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Drawer } from 'primeng/drawer';
import { InputNumber } from 'primeng/inputnumber';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Observable } from 'rxjs';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';

import {
  DbutilsAuthor,
  RecipesListResult,
  RecipesRecipeWithRelations,
  RecipesReference,
  RecipesService,
  ReferencesService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { FamiliesStore } from '@core/family';
import { RecipeDensityService, RecipeFacade, RecipeQuery } from '@core/recipes';
import { VocabService } from '@shared/vocab/vocab.service';
import { AuthorFilterComponent } from '@shared/components/author-filter/author-filter.component';
import { FamilyFilterComponent } from '@shared/components/family-filter/family-filter.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { InfiniteScrollDirective } from '@shared/directives/infinite-scroll.directive';

import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';

const PAGE_SIZE = 24;

/**
 * Shared recipe listing: the search bar + result count, sort, the filters drawer
 * (origin, status, course, diet, times, scores…) and the responsive card grid
 * with infinite scroll. Used by the recipes list, the favorites view and the
 * collection detail so the layout and filters stay identical everywhere.
 *
 * The parent supplies a {@link fetch} function (accessible feed, favorites, or
 * collection recipes) and, optionally, a `#cardFooter` template projected under
 * each card. Call {@link reload} from the parent after mutations (add/remove).
 */
@Component({
  selector: 'app-recipe-listing',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    NgTemplateOutlet,
    TranslatePipe,
    ButtonModule,
    InputText,
    InputNumber,
    MultiSelect,
    Select,
    Drawer,
    AuthorFilterComponent,
    SourceFilterComponent,
    FamilyFilterComponent,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    InfiniteScrollDirective,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-listing.component.html',
})
export class RecipeListingComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly recipesApi = inject(RecipesService);
  private readonly referencesApi = inject(ReferencesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  protected readonly vocab = inject(VocabService);
  protected readonly density = inject(RecipeDensityService);
  private readonly families = inject(FamiliesStore);

  /** Parent-supplied page fetcher (accessible feed, favorites, collection recipes…). */
  readonly fetch = input.required<(q: RecipeQuery) => Observable<RecipesListResult>>();
  /**
   * 'server' = the origin filter is sent to the fetcher (unified accessible feed);
   * 'client' = it's applied locally on the loaded items (collection recipes, which
   * have no server-side source param).
   */
  readonly sourceMode = input<'server' | 'client'>('server');
  readonly showFavorite = input(true);
  /** Drop a recipe from the list when it is un-favorited (favorites view). */
  readonly dropOnUnfavorite = input(false);
  /** Show the author multiselect filter, fed by /recipes/authors. Only meaningful for the accessible feed. */
  readonly showAuthorFilter = input(false);
  /** i18n key for the empty-state message. */
  readonly emptyKey = input('recipes.empty');
  readonly searchPlaceholderKey = input('recipes.searchPlaceholder');
  /** Seed the origin filter (e.g. from a ?source= query param). */
  readonly initialSource = input<SourceFilterValue[]>([]);

  /** Optional per-card footer, rendered under each card with the recipe as context. */
  readonly cardFooter = contentChild<TemplateRef<{ $implicit: RecipesRecipeWithRelations }>>('cardFooter');

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected readonly loadingMore = signal(false);
  protected readonly hasMore = computed(() => this.recipes().length < this.total());

  protected readonly search = new FormControl('', { nonNullable: true });
  protected readonly showFilters = signal(false);
  /** Origin filter; server-side or client-side depending on {@link sourceMode}. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  /** Filter by family group(s); independent of source — server excludes own entities when set. */
  protected readonly familyIdsFilter = signal<string[]>([]);
  /** Filter by author(s). */
  protected readonly authorIdsFilter = signal<string[]>([]);
  /** Author options loaded from /recipes/authors. */
  protected readonly authorOptions = signal<DbutilsAuthor[]>([]);
  /** Show family filter when server-side, user has families, and source filter isn't excluding family content. */
  protected readonly showFamilyFilter = computed(() => {
    if (this.sourceMode() !== 'server' || this.families.families().length < 2) return false;
    const sf = this.sourceFilter();
    return sf.length === 0 || sf.includes('family');
  });
  protected statusFilter: string[] = [];
  protected courseFilter: string[] = [];
  protected difficultyFilter: string[] = [];
  protected dietFilter: string[] = [];
  protected priceLevelFilter: string[] = [];
  protected nutriScoreFilter: string[] = [];
  protected greenScoreFilter: string[] = [];
  protected tagFilter: string[] = [];
  protected cuisineFilter: string | null = null;
  protected minTotalTime: number | null = null;
  protected maxTotalTime: number | null = null;
  protected minCalories: number | null = null;
  protected maxCalories: number | null = null;
  protected sort = 'createdAt:desc';

  protected readonly tagOptions = signal<RecipesReference[]>([]);
  protected readonly cuisineOptions = signal<RecipesReference[]>([]);

  /** In client mode, filter the loaded page by origin; otherwise show all. */
  protected readonly displayedRecipes = computed(() => {
    if (this.sourceMode() !== 'client') {
      return this.recipes();
    }
    const f = this.sourceFilter();
    const list = this.recipes();
    return f.length === 0
      ? list
      : list.filter((r) => f.includes((r.source || 'mine') as SourceFilterValue));
  });

  protected readonly sortOptions = computed(() =>
    (
      [
        ['createdAt:desc', 'recipes.sort.newest'],
        ['createdAt:asc', 'recipes.sort.oldest'],
        ['title:asc', 'recipes.sort.titleAsc'],
        ['prepTimeMinutes:asc', 'recipes.sort.prepAsc'],
      ] as const
    ).map(([value, key]) => ({ value, label: this.vocab.label('', key) || key })),
  );

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.sourceFilter.set(this.initialSource());
    this.load(false);
    this.referencesApi.listReferences('tag').subscribe((refs) => this.tagOptions.set(refs));
    this.referencesApi.listReferences('cuisine').subscribe((refs) => this.cuisineOptions.set(refs));
    if (this.showAuthorFilter()) {
      this.recipesApi.listRecipeAuthors().subscribe((a) => this.authorOptions.set(a));
    }
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.applyFilters());
  }

  /** Origin filter change: reload from the server, or just re-filter locally. */
  protected onSourceChange(v: SourceFilterValue[]): void {
    this.sourceFilter.set(v);
    if (this.sourceMode() === 'server') {
      this.applyFilters();
    }
  }

  protected onFamilyIdsChange(ids: string[]): void {
    this.familyIdsFilter.set(ids);
    this.applyFilters();
  }

  protected onAuthorIdsChange(ids: string[]): void {
    this.authorIdsFilter.set(ids);
    this.applyFilters();
  }

  /** Reset to the first page and reload — also callable by the parent after a mutation. */
  reload(): void {
    this.applyFilters();
  }

  protected applyFilters(): void {
    this.offset.set(0);
    this.load(false);
  }

  /** Load and append the next page when scrolling near the bottom. */
  protected loadMore(): void {
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }
    this.offset.update((o) => o + this.pageSize);
    this.load(true);
  }

  private query(): RecipeQuery {
    const [sortBy, sortDir] = this.sort.split(':');
    return {
      q: this.search.value.trim() || undefined,
      status: this.statusFilter,
      course: this.courseFilter,
      difficulty: this.difficultyFilter,
      diet: this.dietFilter,
      priceLevel: this.priceLevelFilter,
      nutriScore: this.nutriScoreFilter,
      greenScore: this.greenScoreFilter,
      tagIds: this.tagFilter,
      cuisineId: this.cuisineFilter ?? undefined,
      minTotalTime: this.minTotalTime ?? undefined,
      maxTotalTime: this.maxTotalTime ?? undefined,
      minCalories: this.minCalories ?? undefined,
      maxCalories: this.maxCalories ?? undefined,
      source:
        this.sourceMode() === 'server' && this.sourceFilter().length
          ? this.sourceFilter().join(',')
          : undefined,
      familyIds: this.familyIdsFilter().length ? this.familyIdsFilter() : undefined,
      authorIds: this.authorIdsFilter().length ? this.authorIdsFilter() : undefined,
      sortBy,
      sortDir,
      limit: this.pageSize,
      offset: this.offset(),
    };
  }

  private load(append: boolean): void {
    if (append) {
      this.loadingMore.set(true);
    } else {
      this.loading.set(true);
    }
    this.fetch()(this.query()).subscribe({
      next: (res) => {
        const items = res.items ?? [];
        this.recipes.update((prev) => (append ? [...prev, ...items] : items));
        this.total.set(res.total ?? 0);
        this.loading.set(false);
        this.loadingMore.set(false);
      },
      error: () => {
        this.loading.set(false);
        this.loadingMore.set(false);
      },
    });
  }

  /** Number of active filters, shown as a badge on the Filters button. */
  protected activeFilterCount(): number {
    return (
      this.sourceFilter().length +
      this.familyIdsFilter().length +
      this.authorIdsFilter().length +
      this.statusFilter.length +
      this.courseFilter.length +
      this.difficultyFilter.length +
      this.dietFilter.length +
      this.priceLevelFilter.length +
      this.nutriScoreFilter.length +
      this.greenScoreFilter.length +
      this.tagFilter.length +
      (this.cuisineFilter ? 1 : 0) +
      (this.minTotalTime != null ? 1 : 0) +
      (this.maxTotalTime != null ? 1 : 0) +
      (this.minCalories != null ? 1 : 0) +
      (this.maxCalories != null ? 1 : 0)
    );
  }

  protected clearFilters(): void {
    this.sourceFilter.set([]);
    this.familyIdsFilter.set([]);
    this.authorIdsFilter.set([]);
    this.statusFilter = [];
    this.courseFilter = [];
    this.difficultyFilter = [];
    this.dietFilter = [];
    this.priceLevelFilter = [];
    this.nutriScoreFilter = [];
    this.greenScoreFilter = [];
    this.tagFilter = [];
    this.cuisineFilter = null;
    this.minTotalTime = null;
    this.maxTotalTime = null;
    this.minCalories = null;
    this.maxCalories = null;
    this.applyFilters();
  }

  /** Optimistically flip a recipe's favorite flag; revert + toast on failure. */
  protected toggleFavorite(r: RecipesRecipeWithRelations, next: boolean): void {
    if (!r.id) {
      return;
    }
    const before = this.recipes();
    if (this.dropOnUnfavorite() && !next) {
      this.recipes.set(before.filter((x) => x.id !== r.id));
    } else {
      this.recipes.set(before.map((x) => (x.id === r.id ? { ...x, isFavorite: next } : x)));
    }
    this.facade.setFavorite(r.id, next).subscribe({
      error: (err: ApiError) => {
        this.recipes.set(before);
        this.messages.add({
          severity: 'error',
          summary: this.translate.instant('toast.error'),
          detail: this.translate.instant('errors.generic'),
        });
        void err;
      },
    });
  }
}
