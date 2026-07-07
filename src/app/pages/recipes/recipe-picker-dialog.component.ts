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
} from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Paginator, PaginatorState } from 'primeng/paginator';

import { RecipesRecipeWithRelations } from '@core/api';
import { RecipeDensityService, RecipeFacade, RecipeQuery } from '@core/recipes';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeCardComponent } from './recipe-card.component';
import { RecipeCardSkeletonComponent } from './recipe-card-skeleton.component';
import { RecipeDensityToggleComponent } from './recipe-density-toggle.component';

const PAGE_SIZE = 12;

/**
 * Full-featured recipe search dialog (search + filters + sort + pagination),
 * mirroring the recipes list page. Reused by the shopping-list "from a recipe"
 * flow and the meal-plan "add a recipe" flow. When {@link allowFreeText} is set
 * and a search yields no results, it offers to add the query as a free-text entry.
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
    Paginator,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeDensityToggleComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-picker-dialog.component.html',
})
export class RecipePickerDialogComponent {
  private readonly facade = inject(RecipeFacade);
  protected readonly vocab = inject(VocabService);
  protected readonly density = inject(RecipeDensityService);

  /** Two-way visibility so callers can open/close with a signal. */
  readonly visible = model(false);
  readonly header = input<string>('');
  /** Show a "add as free text" affordance when a search returns nothing. */
  readonly allowFreeText = input(false);
  /** Recipe ids already present in the target (plan/list) — marked in the grid. */
  readonly addedIds = input<readonly string[]>([]);

  protected readonly addedSet = computed(() => new Set(this.addedIds()));

  readonly select = output<RecipesRecipeWithRelations>();
  readonly selectFreeText = output<string>();

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);

  protected readonly search = new FormControl('', { nonNullable: true });
  protected statusFilter: string[] = [];
  protected courseFilter: string[] = [];
  protected difficultyFilter: string[] = [];
  protected dietFilter: string[] = [];
  protected sort = 'title:asc';

  protected readonly sortOptions = computed(() =>
    (
      [
        ['title:asc', 'recipes.sort.titleAsc'],
        ['createdAt:desc', 'recipes.sort.newest'],
        ['createdAt:asc', 'recipes.sort.oldest'],
        ['prepTimeMinutes:asc', 'recipes.sort.prepAsc'],
      ] as const
    ).map(([value, key]) => ({ value, label: this.vocab.label('', key) || key })),
  );

  /** A trimmed query with no results — eligible for the free-text fallback. */
  protected readonly canAddFreeText = computed(
    () => this.allowFreeText() && !this.loading() && this.recipes().length === 0 && !!this.query().q,
  );

  constructor() {
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.applyFilters());
    // Load (or reload) whenever the dialog is opened.
    effect(() => {
      if (this.visible()) {
        this.reset();
        this.load();
      }
    });
  }

  protected applyFilters(): void {
    this.offset.set(0);
    this.load();
  }

  protected activeFilterCount(): number {
    return (
      this.statusFilter.length +
      this.courseFilter.length +
      this.difficultyFilter.length +
      this.dietFilter.length
    );
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  protected pick(r: RecipesRecipeWithRelations): void {
    this.select.emit(r);
    this.visible.set(false);
  }

  protected addFreeText(): void {
    const q = this.query().q;
    if (q) {
      this.selectFreeText.emit(q);
      this.visible.set(false);
    }
  }

  private reset(): void {
    this.offset.set(0);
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
    this.facade.list(this.query()).subscribe({
      next: (res) => {
        this.recipes.set(res.items ?? []);
        this.total.set(res.total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }
}
