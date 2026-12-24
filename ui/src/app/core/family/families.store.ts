import { computed, inject, Injectable, signal } from '@angular/core';
import { Subscription } from 'rxjs';

import { FamilyFamilyGroupDetail } from '@core/api';

import { AuthService } from '@core/auth';

import { FamilyFacade } from './family.service';

/**
 * Root-scoped cache of the groups the user belongs to. Several pages (dashboard,
 * recipe and wish listings) show a family selector, so the list is fetched once
 * and shared. Call {@link invalidate} after creating, leaving or disbanding a group,
 * or changing what is shared with it by default.
 */
@Injectable({ providedIn: 'root' })
export class FamiliesStore {
  private readonly facade = inject(FamilyFacade);

  readonly families = signal<FamilyFamilyGroupDetail[]>([]);
  readonly loading = signal(false);

  /** Groups that new recipes and collections are shared with by default, as the server does. */
  readonly recipeDefaults = computed(() => this.idsWhere((f) => f.shareRecipes));
  /** Same for menus, shopping lists and wishes. */
  readonly planningDefaults = computed(() => this.idsWhere((f) => f.sharePlanning));

  private loaded = false;
  private request?: Subscription;

  constructor() {
    inject(AuthService).sessionEnded$.subscribe(() => {
      this.request?.unsubscribe();
      this.families.set([]);
      this.loading.set(false);
      this.loaded = false;
    });
  }

  private idsWhere(test: (f: FamilyFamilyGroupDetail) => boolean | undefined): string[] {
    return this.families()
      .filter((f) => f.id && test(f))
      .map((f) => f.id!);
  }

  /** Fetch on first use only; later callers reuse the cached list. */
  ensureLoaded(): void {
    if (this.loaded || this.loading()) {
      return;
    }
    this.loading.set(true);
    this.request = this.facade.listMyFamilies().subscribe({
      next: (list) => {
        this.families.set(list ?? []);
        this.loaded = true;
        this.loading.set(false);
      },
      // Best-effort: a failure just leaves the selector empty.
      error: () => this.loading.set(false),
    });
  }

  invalidate(): void {
    this.loaded = false;
    this.ensureLoaded();
  }
}
