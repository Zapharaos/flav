import { inject, Injectable, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';

import {
  DashboardService,
  HandlersDashboardResponse,
  RecipesRecipeWithRelations,
  RecipesService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { RecipeFacade } from '@core/recipes';
import { RecipeCoverData } from '@pages/recipes/recipe-cover.component';

/**
 * Root-scoped cache for the home dashboard. The aggregate is fetched once and
 * kept across navigations so returning to the dashboard is instant and the
 * volatile sections (suggestions, random pick) stay stable instead of being
 * reshuffled on every visit. Use {@link refresh} for an explicit reload.
 */
@Injectable({ providedIn: 'root' })
export class DashboardStore {
  private readonly api = inject(DashboardService);
  private readonly recipes = inject(RecipeFacade);
  private readonly recipesApi = inject(RecipesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly data = signal<HandlersDashboardResponse | null>(null);
  /** The "surprise me" pick, kept separate so a reroll doesn't touch the rest. */
  readonly randomRecipe = signal<RecipesRecipeWithRelations | null>(null);
  /** Cover data (id + images) for "cooking soon" entries, keyed by recipeId. */
  readonly entryCovers = signal<Record<string, RecipeCoverData>>({});
  readonly loading = signal(false);
  readonly rerolling = signal(false);

  /** Restricts the family-flavored sections to selected groups; empty = all groups. */
  readonly familyIds = signal<string[]>([]);

  /** True once a successful load has populated the cache. */
  private loaded = false;

  /** Fetch on first use only; later visits reuse the cached snapshot. */
  ensureLoaded(): void {
    if (this.loaded || this.loading()) {
      return;
    }
    this.refresh();
  }

  /** Switch the family scope and reload the aggregate under it. */
  setFamilies(ids: string[]): void {
    this.familyIds.set(ids);
    this.refresh();
  }

  /** Force a full reload of the dashboard aggregate. */
  refresh(): void {
    this.loading.set(true);
    const familyIds = this.familyIds().length ? this.familyIds().join(',') : undefined;
    this.api.getDashboard(familyIds).subscribe({
      next: (d) => {
        this.data.set(d);
        this.randomRecipe.set(d.randomRecipe ?? null);
        this.loadCovers(d);
        this.loaded = true;
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.loading.set(false);
        this.error(err);
      },
    });
  }

  /** Reroll only the random-recipe card via the dedicated endpoint. */
  reroll(): void {
    if (this.rerolling()) {
      return;
    }
    this.rerolling.set(true);
    this.recipes.random({}).subscribe({
      next: (r) => {
        this.randomRecipe.set(r);
        this.rerolling.set(false);
      },
      error: (err: ApiError) => {
        this.rerolling.set(false);
        this.error(err);
      },
    });
  }

  /**
   * Fetch cover images for the accessible recipes referenced by "cooking soon"
   * entries and wishes, so those lists can show recipe thumbnails. The payloads
   * carry only ids, so each accessible recipe is fetched once (deduped,
   * best-effort — a failure just leaves the fallback icon).
   */
  private loadCovers(d: HandlersDashboardResponse): void {
    const ids = new Set<string>();
    for (const e of d.cookingSoon ?? []) {
      if (e.recipeAccessible && e.recipeId) {
        ids.add(e.recipeId);
      }
    }
    for (const w of d.wishes ?? []) {
      if (w.recipeAccessible && w.recipeId) {
        ids.add(w.recipeId);
      }
    }
    for (const id of ids) {
      if (this.entryCovers()[id]) {
        continue;
      }
      this.recipesApi.getRecipe(id).subscribe({
        next: (r) => this.entryCovers.update((m) => ({ ...m, [id]: { id: r.id, images: r.images } })),
        error: () => {},
      });
    }
  }

  private error(err: ApiError): void {
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
