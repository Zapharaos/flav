import { inject, Injectable, signal, Signal } from '@angular/core';
import { Observable } from 'rxjs';
import { shareReplay, tap } from 'rxjs/operators';

import { IngredientsService, UtensilsService } from '@core/api';

export type LibraryEntryKind = 'ingredient' | 'utensil';

type EntryMap = ReadonlyMap<string, string>;

/**
 * Thin facade over the user-scoped ingredient/utensil list endpoints that keeps a
 * name → library id map so the pickers/thumbnails can resolve an entry's id (and
 * thus its image) by name.
 *
 * Not `providedIn: 'root'`: each host (recipe form, shopping list…) provides its own
 * instance.
 */
@Injectable()
export class LibraryLookupService {
  private readonly ingredients = inject(IngredientsService);
  private readonly utensils = inject(UtensilsService);

  private readonly ingredientMap = signal<EntryMap>(new Map());
  private readonly utensilMap = signal<EntryMap>(new Map());

  /** Read-only signal of the name → id map for a kind (rebuilt on each refresh). */
  map(kind: LibraryEntryKind): Signal<EntryMap> {
    return kind === 'ingredient' ? this.ingredientMap : this.utensilMap;
  }

  /** Resolve a library id from an entry name (case-insensitive), if known. */
  idByName(kind: LibraryEntryKind, name: string | null | undefined): string | undefined {
    return name ? this.map(kind)().get(name.trim().toLowerCase()) : undefined;
  }

  /** Stable resolver closure for a combobox `[idResolver]` input. */
  idResolver(kind: LibraryEntryKind): (name: string) => string | undefined {
    return (name) => this.idByName(kind, name);
  }

  /**
   * (Re)load the full user library for a kind into the map. Returns the loaded
   * entries so callers can also derive e.g. a name list. `shareReplay` keeps callers
   * that also subscribe from firing a second HTTP call.
   */
  refresh(kind: LibraryEntryKind): Observable<Array<{ id?: string; name?: string }>> {
    const source =
      kind === 'ingredient'
        ? this.ingredients.listIngredients(undefined, 200)
        : this.utensils.listUtensils(undefined, 200);
    return (source as Observable<Array<{ id?: string; name?: string }>>).pipe(
      tap((list) => this.setMap(kind, this.buildMap(list))),
      shareReplay({ bufferSize: 1, refCount: true }),
    );
  }

  private buildMap(list: Array<{ id?: string; name?: string }>): EntryMap {
    const next = new Map<string, string>();
    for (const e of list) {
      if (e.id && e.name) {
        next.set(e.name.trim().toLowerCase(), e.id);
      }
    }
    return next;
  }

  private setMap(kind: LibraryEntryKind, map: EntryMap): void {
    (kind === 'ingredient' ? this.ingredientMap : this.utensilMap).set(map);
  }
}
