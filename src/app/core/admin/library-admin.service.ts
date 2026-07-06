import { inject, Injectable } from '@angular/core';
import { Observable } from 'rxjs';
import { map } from 'rxjs/operators';

import {
  HandlersMergeInput,
  HandlersNameInput,
  IngredientsService,
  RecipesLibraryStat,
  RecipesLibraryStatList,
  UtensilsService,
} from '@core/api';

export type LibraryKind = 'ingredients' | 'utensils';

export interface LibraryQuery {
  q?: string;
  unusedOnly?: boolean;
  sortBy?: string;
  sortDir?: string;
  limit?: number;
  offset?: number;
}

/** Image shape shared by ingredient/utensil images (only ingredients have any today). */
export interface LibraryImage {
  id?: string;
  fileName?: string;
  mimeType?: string;
  sizeBytes?: number;
}

/**
 * Facade over the two symmetric library admin APIs (ingredients & utensils) so a
 * single moderation UI can serve both. Utensils have no images; those methods
 * simply route to the utensils service where the endpoints exist.
 */
@Injectable({ providedIn: 'root' })
export class LibraryAdminService {
  private readonly ingredients = inject(IngredientsService);
  private readonly utensils = inject(UtensilsService);

  list(kind: LibraryKind, q: LibraryQuery): Observable<RecipesLibraryStatList> {
    return kind === 'ingredients'
      ? this.ingredients.listIngredientsAdmin(q.q, q.unusedOnly, q.sortBy, q.sortDir, q.limit, q.offset)
      : this.utensils.listUtensilsAdmin(q.q, q.unusedOnly, q.sortBy, q.sortDir, q.limit, q.offset);
  }

  create(kind: LibraryKind, name: string): Observable<unknown> {
    const body: HandlersNameInput = { name };
    return kind === 'ingredients'
      ? this.ingredients.createIngredient(body)
      : this.utensils.createUtensil(body);
  }

  count(kind: LibraryKind): Observable<number> {
    const src =
      kind === 'ingredients' ? this.ingredients.getIngredientsCount() : this.utensils.getUtensilsCount();
    return src.pipe(map((r) => r.count ?? 0));
  }

  get(kind: LibraryKind, id: string): Observable<RecipesLibraryStat> {
    return kind === 'ingredients' ? this.ingredients.getIngredientAdmin(id) : this.utensils.getUtensilAdmin(id);
  }

  rename(kind: LibraryKind, id: string, name: string): Observable<unknown> {
    const body: HandlersNameInput = { name };
    return kind === 'ingredients'
      ? this.ingredients.updateIngredient(id, body)
      : this.utensils.updateUtensil(id, body);
  }

  remove(kind: LibraryKind, id: string): Observable<unknown> {
    return kind === 'ingredients' ? this.ingredients.deleteIngredient(id) : this.utensils.deleteUtensil(id);
  }

  merge(kind: LibraryKind, id: string, targetId: string): Observable<unknown> {
    const body: HandlersMergeInput = { targetId };
    return kind === 'ingredients'
      ? this.ingredients.mergeIngredient(id, body)
      : this.utensils.mergeUtensil(id, body);
  }

  refetchImage(kind: LibraryKind, id: string): Observable<unknown> {
    return kind === 'ingredients'
      ? this.ingredients.refetchIngredientImage(id)
      : this.utensils.refetchUtensilImage(id);
  }

  listImages(kind: LibraryKind, id: string): Observable<LibraryImage[]> {
    return kind === 'ingredients' ? this.ingredients.listIngredientImages(id) : this.utensils.listUtensilImages(id);
  }

  uploadImage(kind: LibraryKind, id: string, file: Blob): Observable<unknown> {
    return kind === 'ingredients'
      ? this.ingredients.uploadIngredientImage(id, file)
      : this.utensils.uploadUtensilImage(id, file);
  }

  deleteImage(kind: LibraryKind, id: string, imageId: string): Observable<unknown> {
    return kind === 'ingredients'
      ? this.ingredients.deleteIngredientImage(id, imageId)
      : this.utensils.deleteUtensilImage(id, imageId);
  }

  downloadImage(kind: LibraryKind, id: string, imageId: string): Observable<Blob> {
    return kind === 'ingredients'
      ? this.ingredients.downloadIngredientImage(id, imageId)
      : this.utensils.downloadUtensilImage(id, imageId);
  }
}
