import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { Drawer } from 'primeng/drawer';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { Skeleton } from 'primeng/skeleton';

import { RecipesRecipeWithRelations, RecipesStats } from '@core/api';
import { RecipeDensityService, RecipeFacade, RecipeQuery } from '@core/recipes';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';
import { RecipeDensityToggleComponent } from './recipe-density-toggle.component';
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
    MultiSelect,
    Select,
    Paginator,
    Skeleton,
    Drawer,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeDensityToggleComponent,
    NotebookShareButtonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipes-list.component.html',
})
export class RecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  protected readonly vocab = inject(VocabService);
  protected readonly density = inject(RecipeDensityService);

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
  protected sort = 'createdAt:desc';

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
      this.dietFilter.length
    );
  }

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

  protected open(r: RecipesRecipeWithRelations): void {
    if (r.id) {
      void this.router.navigate(['/app/recipes', r.id]);
    }
  }

  private query(): RecipeQuery {
    const [sortBy, sortDir] = this.sort.split(':');
    return {
      q: this.search.value.trim() || undefined,
      status: this.statusFilter,
      course: this.courseFilter,
      difficulty: this.difficultyFilter,
      diet: this.dietFilter,
      sortBy,
      sortDir,
      limit: this.pageSize,
      offset: this.offset(),
    };
  }

  private load(): void {
    this.loading.set(true);
    const q = this.query();
    this.facade.list(q).subscribe({
      next: (res) => {
        this.recipes.set(res.items ?? []);
        this.total.set(res.total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
    this.facade.stats(q).subscribe({ next: (s) => this.stats.set(s), error: () => {} });
  }
}
