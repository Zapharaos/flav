import { inject, Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { Observable, of, throwError } from 'rxjs';
import { catchError, map, switchMap } from 'rxjs/operators';

import { BASE_PATH, IngredientsService, UtensilsService } from '@core/api';

export type LibraryImageKind = 'ingredient' | 'utensil';

/**
 * User-facing image upload for shared library entries. Addresses an entry by NAME:
 * resolves its id (creating the entry if new), then uploads the image via the user
 * endpoint (`POST /api/v1/user/{kind}s/{id}/images`).
 *
 * Adding a FIRST image is open to any authenticated user; replacing an existing one
 * is admin-only and the backend answers 403 (`errors.library-image-admin-only`).
 *
 * Uses HttpClient directly for the upload because the endpoint is newer than the
 * generated client — switch to the generated method after regenerating.
 */
@Injectable({ providedIn: 'root' })
export class LibraryImageService {
  private readonly http = inject(HttpClient);
  private readonly basePath = inject(BASE_PATH, { optional: true }) ?? '';
  private readonly ingredients = inject(IngredientsService);
  private readonly utensils = inject(UtensilsService);

  /** Resolve (or create) the entry by name, then upload the image to it. */
  addImageByName(
    kind: LibraryImageKind,
    name: string,
    file: Blob,
    knownId?: string,
  ): Observable<unknown> {
    const id$ = knownId ? of(knownId) : this.ensureId(kind, name);
    return id$.pipe(switchMap((id) => this.upload(kind, id, file)));
  }

  private ensureId(kind: LibraryImageKind, name: string): Observable<string> {
    const create$ =
      kind === 'ingredient'
        ? this.ingredients.createIngredient({ name })
        : this.utensils.createUtensil({ name });
    return (create$ as Observable<{ id?: string }>).pipe(
      // Already exists → resolve its id from the list instead.
      catchError((err) => (err?.status === 409 ? this.resolveId(kind, name) : throwError(() => err))),
      map((entry) => {
        const id = (entry as { id?: string })?.id;
        if (!id) {
          throw new Error('library-entry-unresolved');
        }
        return id;
      }),
    );
  }

  private resolveId(kind: LibraryImageKind, name: string): Observable<{ id?: string }> {
    const list$ =
      kind === 'ingredient'
        ? this.ingredients.listIngredients(name, 20)
        : this.utensils.listUtensils(name, 20);
    const target = name.trim().toLowerCase();
    return (list$ as Observable<Array<{ id?: string; name?: string }>>).pipe(
      map((list) => list.find((e) => (e.name ?? '').trim().toLowerCase() === target) ?? {}),
    );
  }

  private upload(kind: LibraryImageKind, id: string, file: Blob): Observable<unknown> {
    const form = new FormData();
    form.append('file', file);
    const seg = kind === 'ingredient' ? 'ingredients' : 'utensils';
    return this.http.post(`${this.basePath}/api/v1/user/${seg}/${id}/images`, form);
  }
}
