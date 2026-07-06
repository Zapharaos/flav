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
  categoryIds?: string[];
  tagIds?: string[];
  utensilIds?: string[];
  cuisineId?: string;
  maxPrepTime?: number;
  maxTotalTime?: number;
  q?: string;
  sortBy?: string;
  sortDir?: string;
  limit?: number;
  offset?: number;
}

const csv = (a?: string[]): string | undefined => (a && a.length ? a.join(',') : undefined);

/** The 14 filter arguments shared by list and stats endpoints. */
function filterArgs(q: RecipeQuery) {
  return [
    csv(q.status),
    csv(q.difficulty),
    csv(q.priceLevel),
    csv(q.course),
    csv(q.diet),
    csv(q.nutriScore),
    csv(q.greenScore),
    csv(q.categoryIds),
    csv(q.tagIds),
    csv(q.utensilIds),
    q.cuisineId,
    q.maxPrepTime,
    q.maxTotalTime,
    q.q,
  ] as const;
}

/** Full argument tuple for the list endpoints (filters + sort + pagination). */
export function listArgs(q: RecipeQuery) {
  return [...filterArgs(q), q.sortBy, q.sortDir, q.limit, q.offset] as const;
}

/** Argument tuple for the stats endpoint (filters only). */
export function statsArgs(q: RecipeQuery) {
  return filterArgs(q);
}
