import { computed, Injectable, signal } from '@angular/core';

/** Cover-image display size shared across every recipe grid. */
export type RecipeDensity = 'compact' | 'comfortable' | 'large';

const STORAGE_KEY = 'flav_recipes_density';

/** Full responsive grid class per density — literal strings so Tailwind keeps them. */
const GRID_CLASSES: Record<RecipeDensity, string> = {
  compact: 'grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-5 gap-4',
  comfortable: 'grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4',
  large: 'grid grid-cols-1 sm:grid-cols-2 gap-4',
};

/**
 * Single source of truth for the recipe-card size preference. Every recipe grid
 * (owned, shared, and collection views) reads {@link gridClass} and renders the
 * toggle bound to {@link density}; the choice persists per browser so changing
 * it on one list applies everywhere.
 */
@Injectable({ providedIn: 'root' })
export class RecipeDensityService {
  private readonly _density = signal<RecipeDensity>(this.read());

  readonly density = this._density.asReadonly();
  readonly gridClass = computed(() => GRID_CLASSES[this._density()]);

  set(value: RecipeDensity): void {
    if (!value) {
      return;
    }
    this._density.set(value);
    if (typeof localStorage !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, value);
    }
  }

  private read(): RecipeDensity {
    if (typeof localStorage === 'undefined') {
      return 'comfortable';
    }
    const value = localStorage.getItem(STORAGE_KEY);
    return value === 'compact' || value === 'comfortable' || value === 'large'
      ? value
      : 'comfortable';
  }
}
