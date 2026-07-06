import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { MultiSelect } from 'primeng/multiselect';
import { Select } from 'primeng/select';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { ProgressSpinner } from 'primeng/progressspinner';

import { RecipesRecipeWithRelations, RecipesStats } from '@core/api';
import { RecipeFacade, RecipeQuery } from '@core/recipes';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeCardComponent } from './recipe-card.component';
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
    ProgressSpinner,
    RecipeCardComponent,
    NotebookShareButtonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-col gap-1">
          <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'recipes.title' | translate }}</h1>
          <p class="text-sm text-surface-500 dark:text-surface-400 m-0">
            {{ 'recipes.subtitle' | translate }}
          </p>
        </div>
        <div class="flex items-center gap-2">
          <app-notebook-share-button />
          <p-button
            icon="pi pi-plus"
            [label]="'recipes.create' | translate"
            routerLink="/app/recipes/new" />
        </div>
      </header>

      <!-- Stats bar -->
      @if (stats(); as s) {
        <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4">
            <div class="text-2xl font-semibold">{{ s.count ?? 0 }}</div>
            <div class="text-xs text-surface-500">{{ 'recipes.stats.count' | translate }}</div>
          </div>
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4">
            <div class="text-2xl font-semibold">{{ round(s.avgPrepMinutes) }}'</div>
            <div class="text-xs text-surface-500">{{ 'recipes.stats.avgPrep' | translate }}</div>
          </div>
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4">
            <div class="text-2xl font-semibold">{{ round(s.avgTotalMinutes) }}'</div>
            <div class="text-xs text-surface-500">{{ 'recipes.stats.avgTotal' | translate }}</div>
          </div>
          <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-4">
            <div class="text-2xl font-semibold">{{ round(s.avgCaloriesKcal) }}</div>
            <div class="text-xs text-surface-500">{{ 'recipes.stats.avgCalories' | translate }}</div>
          </div>
        </div>
      }

      <!-- Filters -->
      <div class="flex flex-wrap items-center gap-2">
        <span class="relative flex-1 min-w-[12rem]">
          <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
          <input
            pInputText
            pSize="small"
            [formControl]="search"
            [placeholder]="'recipes.searchPlaceholder' | translate"
            class="w-full !pl-9" />
        </span>
        <p-multiselect
          size="small"
          [options]="vocab.statusOptions()"
          optionLabel="label"
          optionValue="value"
          [(ngModel)]="statusFilter"
          (ngModelChange)="applyFilters()"
          [placeholder]="'vocab.field.status' | translate"
          styleClass="w-40" />
        <p-multiselect
          size="small"
          [options]="vocab.courseOptions()"
          optionLabel="label"
          optionValue="value"
          [(ngModel)]="courseFilter"
          (ngModelChange)="applyFilters()"
          [placeholder]="'vocab.field.course' | translate"
          styleClass="w-40" />
        <p-multiselect
          size="small"
          [options]="vocab.difficultyOptions()"
          optionLabel="label"
          optionValue="value"
          [(ngModel)]="difficultyFilter"
          (ngModelChange)="applyFilters()"
          [placeholder]="'vocab.field.difficulty' | translate"
          styleClass="w-40" />
        <p-multiselect
          size="small"
          [options]="vocab.dietOptions()"
          optionLabel="label"
          optionValue="value"
          [(ngModel)]="dietFilter"
          (ngModelChange)="applyFilters()"
          [placeholder]="'vocab.field.diet' | translate"
          styleClass="w-40" />
        <p-select
          size="small"
          [options]="sortOptions()"
          optionLabel="label"
          optionValue="value"
          [(ngModel)]="sort"
          (ngModelChange)="applyFilters()"
          styleClass="w-44" />
      </div>

      <!-- Results -->
      @if (loading()) {
        <div class="flex justify-center py-16">
          <p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" />
        </div>
      } @else if (recipes().length === 0) {
        <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">
          {{ 'recipes.empty' | translate }}
        </div>
      } @else {
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          @for (r of recipes(); track r.id) {
            <app-recipe-card [recipe]="r" (open)="open(r)" />
          }
        </div>
        <p-paginator
          [rows]="pageSize"
          [totalRecords]="total()"
          [first]="offset()"
          (onPageChange)="onPage($event)" />
      }
    </div>
  `,
})
export class RecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  protected readonly vocab = inject(VocabService);

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesRecipeWithRelations[]>([]);
  protected readonly stats = signal<RecipesStats | null>(null);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);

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
