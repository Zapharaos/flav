import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';

import {
  HandlersSharedCollectionResponse,
  HandlersSharedRecipeListResponse,
  RecipeCollectionsService,
  RecipesListResult,
  RecipeSharingService,
  RecipesService,
  RecipesStats,
} from '@core/api';

import { listArgs, RecipeQuery, statsArgs } from './recipe-query';

/**
 * Thin facade converting the object-form {@link RecipeQuery} into the positional
 * query arguments of the generated recipe list endpoints (owned recipes,
 * collection recipes and recipes shared with me all share the same filters).
 */
@Injectable({ providedIn: 'root' })
export class RecipeFacade {
  private readonly recipes = inject(RecipesService);
  private readonly collections = inject(RecipeCollectionsService);
  private readonly sharing = inject(RecipeSharingService);

  list(q: RecipeQuery): Observable<RecipesListResult> {
    return this.recipes.listRecipes(...listArgs(q));
  }

  /** Owned recipes flagged as favorite — same filters/sort/pagination as {@link list}. */
  favorites(q: RecipeQuery): Observable<RecipesListResult> {
    return this.recipes.listFavoriteRecipes(...listArgs(q));
  }

  /** Toggle a recipe's personal favorite flag (idempotent 204 on both paths). */
  setFavorite(id: string, on: boolean): Observable<unknown> {
    return on ? this.recipes.addFavorite(id) : this.recipes.removeFavorite(id);
  }

  stats(q: RecipeQuery): Observable<RecipesStats> {
    return this.recipes.getRecipeStats(...statsArgs(q));
  }

  collectionRecipes(id: string, q: RecipeQuery): Observable<RecipesListResult> {
    return this.collections.listCollectionRecipes(id, ...listArgs(q));
  }

  sharedRecipes(q: RecipeQuery): Observable<HandlersSharedRecipeListResponse> {
    return this.sharing.listSharedRecipes(...listArgs(q));
  }

  sharedCollection(id: string, q: RecipeQuery): Observable<HandlersSharedCollectionResponse> {
    return this.collections.getSharedCollection(id, ...listArgs(q));
  }
}
