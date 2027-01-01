const PREFIX = 'flav_recipe_form:';

/** Where a recipe being written is kept in this browser until it is saved. */
export function keptFormKey(userId: string, recipeId: string | undefined): string {
  return `${PREFIX}${userId}:${recipeId ?? 'new'}`;
}

/** Signing out leaves nothing to read on a shared computer. An expired session keeps the text. */
export function clearKeptForms(): void {
  for (const key of Object.keys(localStorage)) {
    if (key.startsWith(PREFIX)) {
      localStorage.removeItem(key);
    }
  }
}
