import { inject, Injectable } from '@angular/core';
import { forkJoin, Observable, of } from 'rxjs';
import { catchError, map } from 'rxjs/operators';

import {
  MealPlansService,
  PlanningMealPlan,
  PlanningShoppingList,
  RecipeCollectionsService,
  RecipeSharingService,
  RecipesListResult,
  RecipesService,
  ShoppingListsService,
  HandlersSharedRecipeListResponse,
  RecipesCollection,
  RecipesSharedCollection,
} from '@core/api';

import { scoreText } from './command-match';

/** The kind of data entity a remote result points at (also its section header). */
export type RemoteKind =
  | 'recipe'
  | 'shared-recipe'
  | 'meal-plan'
  | 'shopping-list'
  | 'collection'
  | 'shared-collection';

/** A single data-entity match, shaped for the palette (label + where to go). */
export interface RemoteResult {
  /** Unique across sources, e.g. `recipe:<uuid>` (used as track/dedupe key). */
  id: string;
  kind: RemoteKind;
  icon: string;
  label: string;
  /** Secondary line, e.g. the owner of a shared entity. */
  subtitle?: string;
  route: string;
  /** Author's user id, used to render their avatar (recipes). */
  authorId?: string;
}

/** Display order of the remote sections, under the static command groups. */
export const REMOTE_KIND_ORDER: readonly RemoteKind[] = [
  'recipe',
  'shared-recipe',
  'meal-plan',
  'shopping-list',
  'collection',
  'shared-collection',
];

/** i18n header key for each remote section. */
export const REMOTE_KIND_LABEL: Record<RemoteKind, string> = {
  recipe: 'cmd.remote.recipe',
  'shared-recipe': 'cmd.remote.shared-recipe',
  'meal-plan': 'cmd.remote.meal-plan',
  'shopping-list': 'cmd.remote.shopping-list',
  collection: 'cmd.remote.collection',
  'shared-collection': 'cmd.remote.shared-collection',
};

/** Per-source cap so the palette stays scannable. */
const LIMIT = 6;
/** Below this length a query is too broad to hit the backend. */
const MIN_QUERY = 2;

/**
 * Fetches data-entity matches for the command palette by reusing the existing
 * list endpoints. Recipes (owned + shared) support server-side `q`; collections
 * have no `q`, so they're listed once and name-filtered client-side (they're few).
 *
 * Reusing these endpoints means the palette inherits their scoping for free:
 * owned lists are owner-scoped, and shared reads already blank private notes.
 * Each source degrades independently — one failing call never sinks the others.
 */
@Injectable({ providedIn: 'root' })
export class CommandSearchService {
  private readonly recipes = inject(RecipesService);
  private readonly sharing = inject(RecipeSharingService);
  private readonly collections = inject(RecipeCollectionsService);
  private readonly mealPlans = inject(MealPlansService);
  private readonly shoppingLists = inject(ShoppingListsService);

  search(query: string): Observable<RemoteResult[]> {
    const q = query.trim();
    if (q.length < MIN_QUERY) {
      return of([]);
    }
    // listRecipes / listSharedRecipes take 13 filter args before `q`; only `q`
    // and `limit` matter here.
    const u = undefined;
    return forkJoin({
      recipes: this.recipes
        .listRecipes(u, u, u, u, u, u, u, u, u, u, u, u, u, q, u, u, LIMIT)
        .pipe(catchError(() => of<RecipesListResult>({}))),
      shared: this.sharing
        .listSharedRecipes(u, u, u, u, u, u, u, u, u, u, u, u, u, q, u, u, LIMIT)
        .pipe(catchError(() => of<HandlersSharedRecipeListResponse>({}))),
      collections: this.collections
        .listCollections()
        .pipe(catchError(() => of<RecipesCollection[]>([]))),
      sharedCollections: this.collections
        .listSharedCollections()
        .pipe(catchError(() => of<RecipesSharedCollection[]>([]))),
      mealPlans: this.mealPlans
        .listMealPlans()
        .pipe(catchError(() => of<PlanningMealPlan[]>([]))),
      shoppingLists: this.shoppingLists
        .listShoppingLists()
        .pipe(catchError(() => of<PlanningShoppingList[]>([]))),
    }).pipe(
      map(({ recipes, shared, collections, sharedCollections, mealPlans, shoppingLists }) => [
        ...(recipes.items ?? []).map(
          (r): RemoteResult => ({
            id: `recipe:${r.id}`,
            kind: 'recipe',
            icon: 'pi pi-book',
            label: r.title ?? '',
            route: `/app/recipes/${r.id}`,
            authorId: r.userId,
          }),
        ),
        ...(shared.items ?? []).map(
          (r): RemoteResult => ({
            id: `shared-recipe:${r.id}`,
            kind: 'shared-recipe',
            icon: 'pi pi-users',
            label: r.title ?? '',
            subtitle: r.ownerName || r.ownerEmail,
            route: `/app/shared/recipes/${r.id}`,
            authorId: r.userId,
          }),
        ),
        ...topByName(collections, q).map(
          (c): RemoteResult => ({
            id: `collection:${c.id}`,
            kind: 'collection',
            icon: 'pi pi-folder',
            label: c.name ?? '',
            route: `/app/collections/${c.id}`,
          }),
        ),
        ...topByName(sharedCollections, q).map(
          (c): RemoteResult => ({
            id: `shared-collection:${c.id}`,
            kind: 'shared-collection',
            icon: 'pi pi-folder',
            label: c.name ?? '',
            subtitle: c.ownerName || c.ownerEmail,
            route: `/app/shared/collections/${c.id}`,
          }),
        ),
        ...topByName(mealPlans, q).map(
          (p): RemoteResult => ({
            id: `meal-plan:${p.id}`,
            kind: 'meal-plan',
            icon: 'pi pi-calendar',
            label: p.name ?? '',
            subtitle: p.source === 'family' || p.source === 'shared' ? p.ownerName || p.ownerEmail : undefined,
            route: `/app/meal-plans/${p.id}`,
          }),
        ),
        ...topByName(shoppingLists, q).map(
          (l): RemoteResult => ({
            id: `shopping-list:${l.id}`,
            kind: 'shopping-list',
            icon: 'pi pi-shopping-cart',
            label: l.name ?? '',
            subtitle: l.source === 'family' || l.source === 'shared' ? l.ownerName || l.ownerEmail : undefined,
            route: `/app/shopping-lists/${l.id}`,
          }),
        ),
      ]),
    );
  }
}

/** Rank name-bearing items against the query and keep the best few. */
function topByName<T extends { name?: string }>(items: T[], query: string, limit = LIMIT): T[] {
  return items
    .map((item) => ({ item, score: scoreText(query, item.name ?? '') }))
    .filter((x) => x.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, limit)
    .map((x) => x.item);
}
