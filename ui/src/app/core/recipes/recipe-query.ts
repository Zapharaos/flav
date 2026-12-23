/**
 * Object form of the shared recipe-listing filters. Facades translate this into
 * the (many) positional query arguments of the generated client.
 */
export interface RecipeQuery {
  status?: string[];
  difficulty?: string[];
  priceLevel?: string[];
  course?: string[];
  diet?: string[];
  nutriScore?: string[];
  greenScore?: string[];
  tagIds?: string[];
  utensilIds?: string[];
  cuisineId?: string;
  maxPrepTime?: number;
  maxTotalTime?: number;
  minTotalTime?: number;
  minCalories?: number;
  maxCalories?: number;
  /** true = only family-private recipes, false = only non-private, undefined = both. */
  familyPrivate?: boolean;
  /**
   * Sharing supervision filter (owned feed only): 'private' = reachable by nobody,
   * 'shared' = reachable by at least one person or family. undefined = both.
   */
  sharing?: 'private' | 'shared';
  /** Origin filter for the unified accessible/random feeds: CSV of mine,family,shared. */
  source?: string;
  /** Restricts results to entities shared with one or more family groups. Independent of source. */
  familyIds?: string[];
  /** Restricts results to entities authored by one or more users. */
  authorIds?: string[];
  q?: string;
  /** Recipe ids to leave out of the result (already added to the plan/list). */
  exclude?: string[];
  /** Suggestion context: recipes of this plan are excluded and diversified against. */
  mealPlanId?: string;
  /** Suggestion context: recipes of this list are excluded and diversified against. */
  shoppingListId?: string;
  sortBy?: string;
  sortDir?: string;
  limit?: number;
  offset?: number;
}

const csv = (a?: string[]): string | undefined => (a && a.length ? a.join(',') : undefined);

/**
 * The 16 filter arguments (status … familyPrivate) shared by every recipe list
 * endpoint. The free-text `q` is appended separately because the unified feeds
 * (`accessible`/`random`) slot a `source` argument between the filters and `q`.
 */
function baseFilters(q: RecipeQuery) {
  return [
    csv(q.status),
    csv(q.difficulty),
    csv(q.priceLevel),
    csv(q.course),
    csv(q.diet),
    csv(q.nutriScore),
    csv(q.greenScore),
    csv(q.tagIds),
    csv(q.utensilIds),
    q.cuisineId,
    q.maxPrepTime,
    q.maxTotalTime,
    q.minTotalTime,
    q.minCalories,
    q.maxCalories,
    q.familyPrivate,
  ] as const;
}

/** Full argument tuple for the list endpoints (filters + q + sort + pagination). */
export function listArgs(q: RecipeQuery) {
  return [...baseFilters(q), q.q, q.sortBy, q.sortDir, q.limit, q.offset] as const;
}

/**
 * Argument tuple for the owned-recipes feed (`listRecipes`): identical to
 * {@link listArgs} but with the sharing-supervision filter slotted before `q`.
 * The collection-recipe feed does not expose this param.
 */
export function ownedListArgs(q: RecipeQuery) {
  return [...baseFilters(q), q.sharing, q.q, q.sortBy, q.sortDir, q.limit, q.offset] as const;
}

/** Argument tuple for `listFavoriteRecipes`: the shared filters plus the origin ones. */
export function favoriteArgs(q: RecipeQuery) {
  return [
    ...baseFilters(q),
    q.source,
    csv(q.familyIds),
    csv(q.authorIds),
    q.q,
    q.sortBy,
    q.sortDir,
    q.limit,
    q.offset,
  ] as const;
}

/**
 * Argument tuple for `listAccessibleRecipes` (owned + family + shared): the shared
 * filters, the `source` origin filter and its `familyId` narrowing, `q`, the CSV
 * `exclude`, then sort + pagination. `sortBy` accepts the special value "random"
 * server-side.
 */
export function accessibleArgs(q: RecipeQuery) {
  return [
    ...baseFilters(q),
    q.source,
    csv(q.familyIds),
    csv(q.authorIds),
    q.q,
    csv(q.exclude),
    q.sortBy,
    q.sortDir,
    q.limit,
    q.offset,
  ] as const;
}

/** Argument tuple for `randomRecipe`: the shared filters, `source`, `familyIds`, `authorIds`, `q`, `exclude`. */
export function randomArgs(q: RecipeQuery) {
  return [...baseFilters(q), q.source, csv(q.familyIds), csv(q.authorIds), q.q, csv(q.exclude)] as const;
}

/**
 * Argument tuple for `suggestRecipes` (scored ranking): the shared filters, `q`,
 * CSV `exclude`, the `source`/`familyIds`/`authorIds` origin filter, the plan/list context ids,
 * and the batch `limit`.
 */
export function suggestArgs(q: RecipeQuery) {
  return [
    ...baseFilters(q),
    q.q,
    csv(q.exclude),
    q.source,
    csv(q.familyIds),
    csv(q.authorIds),
    q.mealPlanId,
    q.shoppingListId,
    q.limit,
  ] as const;
}
