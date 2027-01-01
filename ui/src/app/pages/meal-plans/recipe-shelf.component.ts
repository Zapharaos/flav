import { ChangeDetectionStrategy, Component, DestroyRef, inject, input, OnInit, output, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { Observable, Subscription } from 'rxjs';
import { debounceTime, distinctUntilChanged, map } from 'rxjs/operators';

import { RecipesListResult, RecipesRecipeWithRelations } from '@core/api';
import { RecipeFacade } from '@core/recipes';
import { QuickFilter, QuickFiltersComponent } from '@shared/components/quick-filters/quick-filters.component';
import { InfiniteScrollDirective } from '@shared/directives/infinite-scroll.directive';
import { VocabService } from '@shared/vocab/vocab.service';
import { quickRecipeFilters, QuickRecipeQuery, toggleQuickRecipeFilter } from '../recipes/quick-recipe-filters';
import { RecipeCoverComponent } from '../recipes/recipe-cover.component';

const PAGE_SIZE = 24;
const SUGGESTIONS = 'suggestions';

/** The recipes the user can see, under the week, to drag onto a day. */
@Component({
  selector: 'app-recipe-shelf',
  imports: [
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    InputText,
    InfiniteScrollDirective,
    QuickFiltersComponent,
    RecipeCoverComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section aria-labelledby="recipe-shelf-title" class="flex flex-col gap-4 border-t border-surface-200 dark:border-surface-800 pt-6">
      <div class="flex items-baseline gap-3">
        <h2 id="recipe-shelf-title" class="text-base font-semibold m-0">{{ 'mealPlans.shelfTitle' | translate }}</h2>
        <p class="text-sm text-surface-500 m-0">{{ 'mealPlans.shelfHint' | translate }}</p>
      </div>
      <div class="flex items-center gap-3">
        <span class="relative shrink-0 w-56">
          <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
          <input pInputText pSize="small" [formControl]="search" class="w-full !pl-9"
            [placeholder]="'recipes.searchPlaceholder' | translate" [attr.aria-label]="'recipes.searchPlaceholder' | translate" />
        </span>
        <app-quick-filters class="flex-1" [filters]="filters()" (toggle)="toggleFilter($event)" />
      </div>
      <!-- Its own scroll: a long list would push the week out of reach of a drag. -->
      <div class="h-[26rem] overflow-y-auto overscroll-y-contain [scrollbar-width:thin] transition-opacity" [class.opacity-60]="loading()">
        <div class="grid grid-cols-4 xl:grid-cols-5 gap-3">
          @for (r of recipes(); track r.id) {
            <div draggable="true" (dragstart)="grab.emit({ event: $event, recipe: r })" (dragend)="release.emit()"
              [title]="r.title"
              class="min-w-0 flex flex-col rounded-lg border border-surface-200 dark:border-surface-800 bg-surface-0 dark:bg-surface-900/40 overflow-hidden cursor-grab active:cursor-grabbing select-none transition-colors hover:border-primary-300 dark:hover:border-primary-700">
              <span class="block h-28 bg-surface-100 dark:bg-surface-800 pointer-events-none">
                <app-recipe-cover [recipe]="r" alt="" iconClass="text-xl" />
              </span>
              <span class="flex-1 flex items-start gap-1 p-2 pl-3">
                <span class="flex-1 min-w-0 py-1 text-sm font-medium line-clamp-2">{{ r.title }}</span>
                <p-button size="small" [text]="true" severity="secondary" icon="pi pi-plus" [ariaLabel]="'mealPlans.addUnscheduled' | translate: { name: r.title }" [title]="'mealPlans.addUnscheduled' | translate: { name: r.title }" (onClick)="add.emit(r)" />
              </span>
            </div>
          } @empty {
            @if (!loading()) {
              <p class="col-span-full m-0 py-12 text-center text-sm text-surface-500">{{ 'common.noResults' | translate }}</p>
            }
          }
        </div>
        @if (recipes().length < total()) {
          <div appInfiniteScroll [infiniteScrollDisabled]="loading()" (appInfiniteScroll)="load(true)" class="h-px"></div>
        }
      </div>
    </section>
  `,
})
export class RecipeShelfComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly vocab = inject(VocabService);
  private readonly translate = inject(TranslateService);
  private readonly destroyRef = inject(DestroyRef);
  private request?: Subscription;

  /** The suggestions leave out what this menu already has, and vary from it. */
  readonly mealPlanId = input.required<string>();
  readonly grab = output<{ event: DragEvent; recipe: RecipesRecipeWithRelations }>();
  readonly release = output<void>();
  /** Add without a date, for those who do not drag. */
  readonly add = output<RecipesRecipeWithRelations>();

  protected readonly search = new FormControl('', { nonNullable: true });
  private readonly query = signal<QuickRecipeQuery>({ maxTotalTime: null, diet: [], course: [] });
  private readonly suggesting = signal(false);
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly total = signal(0);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    this.load(false);
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged(), takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.load(false));
    this.destroyRef.onDestroy(() => this.request?.unsubscribe());
  }

  protected filters(): QuickFilter[] {
    return [
      { key: SUGGESTIONS, label: this.translate.instant('recipes.picker.sortSuggestions'), active: this.suggesting() },
      ...quickRecipeFilters(this.query(), this.vocab, this.translate),
    ];
  }

  protected toggleFilter(key: string): void {
    if (key === SUGGESTIONS) {
      this.suggesting.update((on) => !on);
    } else {
      this.query.update((q) => toggleQuickRecipeFilter(q, key));
    }
    this.load(false);
  }

  protected load(append: boolean): void {
    this.request?.unsubscribe();
    this.loading.set(true);
    const { maxTotalTime, ...filters } = this.query();
    const query = {
      ...filters,
      maxTotalTime: maxTotalTime ?? undefined,
      q: this.search.value.trim() || undefined,
      limit: PAGE_SIZE,
    };
    const page: Observable<RecipesListResult> = this.suggesting()
      ? this.facade
          .suggestions({ ...query, mealPlanId: this.mealPlanId() })
          .pipe(map((items) => ({ items, total: items.length })))
      : this.facade.accessible({
          ...query,
          sortBy: 'title',
          sortDir: 'asc',
          offset: append ? this.recipes().length : 0,
        });
    this.request = page.subscribe({
      next: ({ items, total }) => {
        this.recipes.update((all) => (append ? [...all, ...(items ?? [])] : (items ?? [])));
        this.total.set(total ?? 0);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }
}
