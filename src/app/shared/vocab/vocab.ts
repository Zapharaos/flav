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

/**
 * Canonical, locale-neutral measurement unit codes for recipe ingredient lines,
 * mirrored from the backend `recipes.Units` slice (single source of truth). The
 * codes are stored/emitted as-is; labels are translated under `vocab.unit.*`.
 * The `unit` field stays free-form on the API — this list only feeds the picker,
 * so out-of-list values (including an empty unit) are tolerated everywhere.
 */
export const UNITS = [
  'mg', 'g', 'kg', 'oz', 'lb',
  'ml', 'cl', 'dl', 'l', 'tsp', 'tbsp', 'cup', 'fl_oz', 'pint', 'quart', 'gallon',
  'piece', 'dozen',
  'pinch', 'dash', 'drop', 'splash', 'drizzle', 'handful', 'knob', 'to_taste',
  'slice', 'clove', 'sprig', 'bunch', 'stalk', 'stick', 'leaf', 'head', 'fillet',
  'cube', 'wedge', 'zest', 'ball', 'scoop', 'roll', 'sheet', 'strip',
  'can', 'jar', 'bottle', 'glass', 'packet', 'sachet', 'bag', 'box', 'carton',
] as const;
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
