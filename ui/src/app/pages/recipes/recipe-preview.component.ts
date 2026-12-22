import { ChangeDetectionStrategy, Component, inject, input, OnInit, signal } from '@angular/core';
import { Location } from '@angular/common';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';

import { RecipesRecipeWithRelations, RecipesService } from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { RecipeDetailSkeletonComponent } from './recipe-detail-skeleton.component';
import { RecipeViewComponent } from './recipe-view.component';

@Component({
  selector: 'app-recipe-preview',
  imports: [
    RouterLink,
    TranslatePipe,
    ButtonModule,
    RecipeDetailSkeletonComponent,
    RecipeViewComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-preview.component.html',
})
export class RecipePreviewComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly facade = inject(RecipeFacade);
  private readonly location = inject(Location);

  readonly id = input.required<string>();
  readonly servings = input<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly loading = signal(false);

  ngOnInit(): void {
    const servingsNum = this.servings() ? Number(this.servings()) : undefined;
    this.loading.set(true);
    this.recipesApi.getRecipePreview(this.id(), servingsNum).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected goBack(): void {
    this.location.back();
  }

  /** Optimistically flip the favorite flag; revert on failure. */
  protected toggleFavorite(): void {
    const r = this.recipe();
    if (!r?.id) {
      return;
    }
    const next = !r.isFavorite;
    this.recipe.set({ ...r, isFavorite: next });
    this.facade.setFavorite(r.id, next).subscribe({
      error: (_err: ApiError) => this.recipe.set({ ...r, isFavorite: !next }),
    });
  }
}
