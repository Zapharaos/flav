import { inject, Injectable, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { Subscription } from 'rxjs';

import { DashboardService, HandlersDashboardResponse, RecipesService } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { RecipeCoverData } from '@pages/recipes/recipe-cover.component';

/**
 * Root-scoped cache for the home dashboard: coming back shows the last answer at once,
 * then {@link refresh} updates it in place.
 */
@Injectable({ providedIn: 'root' })
export class DashboardStore {
  private readonly api = inject(DashboardService);
  private readonly recipesApi = inject(RecipesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly data = signal<HandlersDashboardResponse | null>(null);
  /** Cover data (id + images) for the planned meals and wishes, keyed by recipeId. */
  readonly entryCovers = signal<Record<string, RecipeCoverData>>({});
  /** The first load failed: there is nothing to show. */
  readonly failed = signal(false);

  /** Restricts the family-flavored sections to selected groups; empty = all groups. */
  readonly familyIds = signal<string[]>([]);

  private request?: Subscription;

  constructor() {
    inject(AuthService).sessionEnded$.subscribe(() => {
      this.request?.unsubscribe();
      this.data.set(null);
      this.entryCovers.set({});
      this.failed.set(false);
      this.familyIds.set([]);
    });
  }

  /** Switch the family scope and reload the aggregate under it. */
  setFamilies(ids: string[]): void {
    this.familyIds.set(ids);
    this.load(false);
  }

  /** Read the dashboard again, keeping the current one on screen meanwhile. */
  refresh(): void {
    this.load(true);
  }

  private load(keepSuggestions: boolean): void {
    this.request?.unsubscribe();
    this.failed.set(false);
    const familyIds = this.familyIds().length ? this.familyIds().join(',') : undefined;
    this.request = this.api.getDashboard(familyIds).subscribe({
      next: (d) => {
        const old = this.data();
        // The server draws new suggestions each time: keep the ones on screen, unless
        // recipes were added or removed.
        if (keepSuggestions && old && old.recipeCounts?.total === d.recipeCounts?.total) {
          d = { ...d, suggestions: old.suggestions };
        }
        this.data.set(d);
        this.loadCovers(d);
      },
      error: (err: ApiError) => {
        this.failed.set(!this.data());
        this.error(err);
      },
    });
  }

  /**
   * Fetch cover images for the accessible recipes referenced by the planned meals and
   * wishes. The payloads carry only ids, so each accessible recipe is fetched once
   * (deduped, best-effort: a failure just leaves the fallback icon).
   */
  private loadCovers(d: HandlersDashboardResponse): void {
    const ids = new Set(
      [...(d.cookingSoon ?? []), ...(d.wishes ?? [])]
        .filter((x) => x.recipeAccessible && x.recipeId)
        .map((x) => x.recipeId!),
    );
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
