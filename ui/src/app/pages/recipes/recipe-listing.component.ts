import { NgTemplateOutlet } from '@angular/common';
import {
  afterNextRender,
  ChangeDetectionStrategy,
  Component,
  computed,
  contentChild,
  DestroyRef,
  inject,
  Injector,
  input,
  OnInit,
  signal,
  TemplateRef,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Drawer } from 'primeng/drawer';
import { InputNumber } from 'primeng/inputnumber';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Observable, Subscription } from 'rxjs';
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
import { QuickFilter, QuickFiltersComponent } from '@shared/components/quick-filters/quick-filters.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { InfiniteScrollDirective } from '@shared/directives/infinite-scroll.directive';

import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';
import { ListingMemory } from './listing-memory.service';

const PAGE_SIZE = 24;
/** Most recipes the API returns at once. */
const MAX_PAGE_SIZE = 200;

/** Total time under which a recipe is quick, in minutes. */
const QUICK_MINUTES = 30;

/** Filters kept in plain fields, saved and restored by name. */
const FILTER_FIELDS = [
  'statusFilter',
  'courseFilter',
  'difficultyFilter',
  'dietFilter',
  'priceLevelFilter',
  'nutriScoreFilter',
  'greenScoreFilter',
  'tagFilter',
  'cuisineFilter',
  'minTotalTime',
  'maxTotalTime',
  'minCalories',
  'maxCalories',
  'sort',
] as const;

interface ListingState {
  recipes: RecipesRecipeWithRelations[];
  total: number;
  search: string;
  source: SourceFilterValue[];
  familyIds: string[];
  authorIds: string[];
  fields: object;
  scrollY: number;
}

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
    QuickFiltersComponent,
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
  private readonly memory = inject(ListingMemory);
  private readonly destroyRef = inject(DestroyRef);
  private readonly injector = inject(Injector);
  /** This listing's address, the key of its saved state. */
  private readonly url = inject(Router).url;
  private request?: Subscription;

  /** Parent-supplied page fetcher (accessible feed, favorites, collection recipes…). */
  readonly fetch = input.required<(q: RecipeQuery) => Observable<RecipesListResult>>();
  /**
   * 'server' = the origin filter is sent to the fetcher (accessible feed, favorites);
   * 'client' = it's applied locally on the loaded items (collection recipes, which
   * have no server-side source param).
   */
  readonly sourceMode = input<'server' | 'client'>('server');
  readonly showFavorite = input(true);
  /** Drop a recipe from the list when it is un-favorited (favorites view). */
  readonly dropOnUnfavorite = input(false);
  /** Show the author multiselect filter, fed by /recipes/authors. Needs the 'server' source mode. */
  readonly showAuthorFilter = input(false);
  /** i18n key for the empty-state message. */
  readonly emptyKey = input('recipes.empty');
  readonly searchPlaceholderKey = input('recipes.searchPlaceholder');
  /** Seed the origin filter (e.g. from a ?source= query param). */
  readonly initialSource = input<SourceFilterValue[]>([]);

  /** Optional per-card footer, rendered under each card with the recipe as context. */
  readonly cardFooter = contentChild<TemplateRef<{ $implicit: RecipesRecipeWithRelations }>>('cardFooter');

  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly total = signal(0);
  protected readonly loading = signal(false);
  /** False until the first answer: later reloads keep the current recipes on screen. */
  protected readonly loaded = signal(false);
  protected readonly loadingMore = signal(false);
  protected readonly hasMore = computed(() => this.recipes().length < this.total());

  protected readonly search = new FormControl('', { nonNullable: true });
  protected readonly showFilters = signal(false);
  /** Shows the less common filters of the drawer. */
  protected readonly showMore = signal(false);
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
    const saved = this.memory.restore<ListingState>(this.url);
    if (saved) {
      this.restore(saved);
    } else {
      this.sourceFilter.set(this.initialSource());
      this.load(false);
    }
    this.destroyRef.onDestroy(() => {
      this.request?.unsubscribe();
      this.save();
    });
    this.referencesApi.listReferences('tag').subscribe((refs) => this.tagOptions.set(refs));
    this.referencesApi.listReferences('cuisine').subscribe((refs) => this.cuisineOptions.set(refs));
    if (this.showAuthorFilter()) {
      this.recipesApi.listRecipeAuthors().subscribe((a) => this.authorOptions.set(a));
    }
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.applyFilters());
  }

  private save(): void {
    if (!this.loaded()) {
      return;
    }
    const state: ListingState = {
      recipes: this.recipes(),
      total: this.total(),
      search: this.search.value,
      source: this.sourceFilter(),
      familyIds: this.familyIdsFilter(),
      authorIds: this.authorIdsFilter(),
      fields: Object.fromEntries(FILTER_FIELDS.map((f) => [f, this[f]])),
      scrollY: window.scrollY,
    };
    this.memory.save(this.url, state);
  }

  /** Show the listing as it was left, then refresh it in place. */
  private restore(s: ListingState): void {
    this.search.setValue(s.search, { emitEvent: false });
    this.sourceFilter.set(s.source);
    this.familyIdsFilter.set(s.familyIds);
    this.authorIdsFilter.set(s.authorIds);
    Object.assign(this, s.fields);
    this.recipes.set(s.recipes);
    this.total.set(s.total);
    this.loaded.set(true);
    // The router also restores the scroll, but too early when the page loads its content first.
    afterNextRender(() => window.scrollTo(0, s.scrollY), { injector: this.injector });
    this.load(false, Math.min(Math.max(s.recipes.length, PAGE_SIZE), MAX_PAGE_SIZE));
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
    this.load(false);
  }

  /** Load and append the next page when scrolling near the bottom. */
  protected loadMore(): void {
    if (this.loading() || this.loadingMore() || !this.hasMore()) {
      return;
    }
    this.load(true);
  }

  private query(offset: number, limit: number): RecipeQuery {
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
      limit,
      offset,
    };
  }

  private load(append: boolean, limit = PAGE_SIZE): void {
    // Only the answer to the last question counts: an older one could arrive after it.
    this.request?.unsubscribe();
    this.loading.set(!append);
    this.loadingMore.set(append);
    const offset = append ? this.recipes().length : 0;
    this.request = this.fetch()(this.query(offset, limit)).subscribe({
      next: (res) => {
        const items = res.items ?? [];
        this.recipes.update((prev) => (append ? [...prev, ...items] : items));
        this.total.set(res.total ?? 0);
        this.loaded.set(true);
        this.loading.set(false);
        this.loadingMore.set(false);
      },
      error: () => {
        this.loaded.set(true);
        this.loading.set(false);
        this.loadingMore.set(false);
      },
    });
  }

  /** The common filters as chips. They set the same fields as the drawer, so both always agree. */
  protected quickFilters(): QuickFilter[] {
    return [
      {
        key: 'quick',
        label: this.translate.instant('recipes.quick.fast', { minutes: QUICK_MINUTES }),
        active: this.maxTotalTime === QUICK_MINUTES,
      },
      ...this.vocab.courseOptions().map((o) => ({
        key: 'course:' + o.value,
        label: o.label,
        active: this.courseFilter.includes(o.value),
      })),
      {
        key: 'diet:vegetarian',
        label: this.vocab.label('vocab.diet.', 'vegetarian'),
        active: this.dietFilter.includes('vegetarian'),
      },
      {
        key: 'status:draft',
        label: this.translate.instant('recipes.quick.drafts'),
        active: this.statusFilter.includes('draft'),
      },
    ];
  }

  protected toggleQuick(key: string): void {
    const [kind, value] = key.split(':');
    const toggled = (values: string[]) =>
      values.includes(value) ? values.filter((v) => v !== value) : [...values, value];
    switch (kind) {
      case 'quick':
        this.maxTotalTime = this.maxTotalTime === QUICK_MINUTES ? null : QUICK_MINUTES;
        break;
      case 'course':
        this.courseFilter = toggled(this.courseFilter);
        break;
      case 'diet':
        this.dietFilter = toggled(this.dietFilter);
        break;
      case 'status':
        this.statusFilter = toggled(this.statusFilter);
        break;
    }
    this.applyFilters();
  }

  /** Number of active filters, shown as a badge on the Filters button. */
  protected activeFilterCount(): number {
    return (
      this.sourceFilter().length +
      this.familyIdsFilter().length +
      this.courseFilter.length +
      this.dietFilter.length +
      this.tagFilter.length +
      (this.minTotalTime != null ? 1 : 0) +
      (this.maxTotalTime != null ? 1 : 0) +
      this.moreFilterCount()
    );
  }

  /** Active filters among those hidden under "More filters". */
  protected moreFilterCount(): number {
    return (
      this.authorIdsFilter().length +
      this.statusFilter.length +
      this.difficultyFilter.length +
      this.priceLevelFilter.length +
      this.nutriScoreFilter.length +
      this.greenScoreFilter.length +
      (this.cuisineFilter ? 1 : 0) +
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
    const total = this.total();
    if (this.dropOnUnfavorite() && !next) {
      this.total.set(total - 1);
      this.recipes.set(before.filter((x) => x.id !== r.id));
    } else {
      this.recipes.set(before.map((x) => (x.id === r.id ? { ...x, isFavorite: next } : x)));
    }
    this.facade.setFavorite(r.id, next).subscribe({
      error: (err: ApiError) => {
        this.recipes.set(before);
        this.total.set(total);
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
