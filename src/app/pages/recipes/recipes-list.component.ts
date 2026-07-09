import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { Drawer } from 'primeng/drawer';
import { InputText } from 'primeng/inputtext';
import { InputNumber } from 'primeng/inputnumber';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { Skeleton } from 'primeng/skeleton';

import { RecipesRecipeWithRelations, RecipesReference, RecipesStats, ReferencesService } from '@core/api';
import { RecipeDensityService, RecipeFacade, RecipeQuery } from '@core/recipes';
import { VocabService } from '@shared/vocab/vocab.service';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';
import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';
import { NotebookShareButtonComponent } from './notebook-share-button.component';

const PAGE_SIZE = 24;

@Component({
  selector: 'app-recipes-list',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    InputText,
    InputNumber,
    MultiSelect,
    Select,
    Paginator,
    Skeleton,
    Drawer,
    SourceFilterComponent,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    NotebookShareButtonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipes-list.component.html',
})
export class RecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly referencesApi = inject(ReferencesService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  protected readonly vocab = inject(VocabService);
  protected readonly density = inject(RecipeDensityService);

  /** When true, the page shows the "My favorites" listing (bound from route data). */
  readonly favorites = input(false);

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly stats = signal<RecipesStats | null>(null);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected readonly showFilters = signal(false);

  protected readonly search = new FormControl('', { nonNullable: true });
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
  /** Tri-state family-private filter: null = both, true = only private, false = only non-private. */
  protected familyPrivateFilter: boolean | null = null;
  /** Origin filter (server-side) for the unified accessible feed; empty = all. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  protected sort = 'createdAt:desc';

  /** Change the origin filter and reload from the first page. */
  protected onSourceChange(v: SourceFilterValue[]): void {
    this.sourceFilter.set(v);
    this.applyFilters();
  }

  /** Options for the tri-state family-private select. */
  protected readonly familyPrivateOptions = computed(() => [
    { value: true, label: this.vocab.label('', 'recipes.filters.familyPrivate.onlyPrivate') || 'recipes.filters.familyPrivate.onlyPrivate' },
    { value: false, label: this.vocab.label('', 'recipes.filters.familyPrivate.onlyShared') || 'recipes.filters.familyPrivate.onlyShared' },
  ]);

  /** Reference options for the tag/cuisine filters. This is the personal library
   * (own recipes only), so options are loaded with the default `own` scope. */
  protected readonly tagOptions = signal<RecipesReference[]>([]);
  protected readonly cuisineOptions = signal<RecipesReference[]>([]);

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
    this.load();
    this.referencesApi.listReferences('tag').subscribe((refs) => this.tagOptions.set(refs));
    this.referencesApi.listReferences('cuisine').subscribe((refs) => this.cuisineOptions.set(refs));
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.applyFilters());
  }

  protected round(v?: number): number {
    return Math.round(v ?? 0);
  }

  protected applyFilters(): void {
    this.offset.set(0);
    this.load();
  }

  /** Number of active filters, shown as a badge on the Filters button. */
  protected activeFilterCount(): number {
    return (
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
      (this.maxCalories != null ? 1 : 0) +
      (this.familyPrivateFilter != null ? 1 : 0)
    );
  }

  protected clearFilters(): void {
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
    this.familyPrivateFilter = null;
    this.applyFilters();
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  protected open(r: RecipesRecipeWithRelations): void {
    if (r.id) {
      void this.router.navigate(['/app/recipes', r.id]);
    }
  }

  /**
   * Optimistically flip a recipe's favorite flag. In the favorites view an
   * un-favorite also drops the row; any failure reverts the local change.
   */
  protected toggleFavorite(r: RecipesRecipeWithRelations, next: boolean): void {
    if (!r.id) {
      return;
    }
    const before = this.recipes();
    if (this.favorites() && !next) {
      this.recipes.set(before.filter((x) => x.id !== r.id));
    } else {
      this.recipes.set(before.map((x) => (x.id === r.id ? { ...x, isFavorite: next } : x)));
    }
    this.facade.setFavorite(r.id, next).subscribe({
      error: () => {
        this.recipes.set(before);
        this.messages.add({
          severity: 'error',
          summary: this.translate.instant('toast.error'),
          detail: this.translate.instant('errors.generic'),
        });
      },
    });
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
      familyPrivate: this.familyPrivateFilter ?? undefined,
      source: this.sourceFilter().length ? this.sourceFilter().join(',') : undefined,
      sortBy,
      sortDir,
      limit: this.pageSize,
      offset: this.offset(),
    };
  }

  private load(): void {
    this.loading.set(true);
    const q = this.query();
    // Non-favorites view uses the unified accessible feed (owned + family + shared),
    // so recipes shared with the viewer appear inline with a source badge — this
    // replaces the former dedicated "shared with me" page.
    const source = this.favorites() ? this.facade.favorites(q) : this.facade.accessible(q);
    source.subscribe({
      next: (res) => {
        this.recipes.set(res.items ?? []);
        this.total.set(res.total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
    // Stats bar is only shown for the full library, not the favorites view.
    if (!this.favorites()) {
      this.facade.stats(q).subscribe({ next: (s) => this.stats.set(s), error: () => {} });
    }
  }
}
