import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { InputText } from 'primeng/inputtext';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { ProgressSpinner } from 'primeng/progressspinner';

import { RecipesSharedRecipe } from '@core/api';
import { RecipeFacade } from '@core/recipes';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import { RecipeCardComponent } from '../recipes/recipe-card.component';

const PAGE_SIZE = 24;

@Component({
  selector: 'app-shared-recipes-list',
  imports: [
    ReactiveFormsModule,
    TranslatePipe,
    InputText,
    Paginator,
    ProgressSpinner,
    RecipeCardComponent,
    OwnerBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <header class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'shared.recipes.title' | translate }}</h1>
        <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'shared.recipes.subtitle' | translate }}</p>
      </header>

      <span class="relative w-full sm:w-96">
        <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
        <input pInputText pSize="small" [formControl]="search" [placeholder]="'recipes.searchPlaceholder' | translate" class="w-full !pl-9" />
      </span>

      @if (loading()) {
        <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
      } @else if (recipes().length === 0) {
        <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'shared.recipes.empty' | translate }}</div>
      } @else {
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          @for (r of recipes(); track r.id) {
            <div class="flex flex-col gap-2">
              <app-recipe-card [recipe]="r" (open)="open(r)" />
              <app-owner-badge [ownerEmail]="r.ownerEmail" [ownerName]="r.ownerName" [permission]="r.permission" />
            </div>
          }
        </div>
        <p-paginator [rows]="pageSize" [totalRecords]="total()" [first]="offset()" (onPageChange)="onPage($event)" />
      }
    </div>
  `,
})
export class SharedRecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);

  protected readonly pageSize = PAGE_SIZE;
  protected readonly recipes = signal<RecipesSharedRecipe[]>([]);
  protected readonly total = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected readonly search = new FormControl('', { nonNullable: true });

  ngOnInit(): void {
    this.load();
    this.search.valueChanges.pipe(debounceTime(300), distinctUntilChanged()).subscribe(() => {
      this.offset.set(0);
      this.load();
    });
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  protected open(r: RecipesSharedRecipe): void {
    if (r.id) {
      void this.router.navigate(['/app/shared/recipes', r.id]);
    }
  }

  private load(): void {
    this.loading.set(true);
    this.facade
      .sharedRecipes({
        q: this.search.value.trim() || undefined,
        limit: this.pageSize,
        offset: this.offset(),
      })
      .subscribe({
        next: (res) => {
          this.recipes.set(res.items ?? []);
          this.total.set(res.total ?? 0);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }
}
