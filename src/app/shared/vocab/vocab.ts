/**
 * Controlled vocabularies mirrored from the backend (single source of truth is the
 * Go slices / swagger enums). Used for selects, chips and label translation.
 * i18n keys live under `vocab.*` in the translation files.
 */
export const STATUSES = ['draft', 'published', 'archived'] as const;
export const DIFFICULTIES = ['easy', 'medium', 'hard'] as const;
export const PRICE_LEVELS = ['low', 'medium', 'high'] as const;
export const COURSES = [
  'aperitif',
  'starter',
  'main',
  'dessert',
  'side',
  'drink',
  'breakfast',
  'snack',
] as const;
export const DIETS = [
  'vegan',
  'vegetarian',
  'pescatarian',
  'meat',
  'fish',
  'seafood',
  'gluten_free',
  'dairy_free',
] as const;
export const SCORES = ['A', 'B', 'C', 'D', 'E'] as const;
export const REFERENCE_KINDS = ['cuisine', 'category', 'tag'] as const;
export const IMAGE_ROLES = ['cover', 'gallery', 'step'] as const;
export const PERMISSIONS = ['read', 'edit'] as const;

export type ReferenceKind = (typeof REFERENCE_KINDS)[number];

/** Sort fields accepted by the recipe list endpoint. */
export const RECIPE_SORT_FIELDS = [
  'createdAt',
  'title',
  'prepTimeMinutes',
  'cookTimeMinutes',
  'difficulty',
  'status',
  'course',
] as const;
