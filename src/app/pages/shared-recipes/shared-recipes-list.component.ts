import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { InputText } from 'primeng/inputtext';
import { Paginator, PaginatorState } from 'primeng/paginator';

import { RecipesSharedRecipe } from '@core/api';
import { RecipeDensityService, RecipeFacade } from '@core/recipes';
import { OwnerBadgeComponent } from '@shared/components/owner-badge/owner-badge.component';
import { RecipeCardComponent } from '../recipes/recipe-card.component';
import { RecipeCardSkeletonComponent } from '../recipes/recipe-card-skeleton.component';
import { RecipeDensityToggleComponent } from '../recipes/recipe-density-toggle.component';

const PAGE_SIZE = 24;

@Component({
  selector: 'app-shared-recipes-list',
  imports: [
    ReactiveFormsModule,
    TranslatePipe,
    InputText,
    Paginator,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeDensityToggleComponent,
    OwnerBadgeComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shared-recipes-list.component.html',
})
export class SharedRecipesListComponent implements OnInit {
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  protected readonly density = inject(RecipeDensityService);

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
