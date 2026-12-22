import { ChangeDetectionStrategy, Component, computed, inject, OnInit } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Skeleton } from 'primeng/skeleton';

import {
  PlanningMealPlan,
  PlanningShoppingList,
  PlanningUpcomingEntry,
  WishesWish,
} from '@core/api';
import { FamiliesStore } from '@core/family';
import { LanguageService } from '@core/i18n/language.service';

import { RecipeCardComponent } from '@pages/recipes/recipe-card.component';
import { RecipeCardSkeletonComponent } from '@pages/recipes/recipe-card-skeleton.component';
import { RecipeCoverComponent, RecipeCoverData } from '@pages/recipes/recipe-cover.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

import { FamilyFilterComponent } from '@shared/components/family-filter/family-filter.component';

import { DashboardStore } from './dashboard-store.service';

/** Maps the backend suggestion `reason` to its i18n key. */
const REASON_KEYS: Record<string, string> = {
  never_cooked: 'dashboard.suggestions.reason.neverCooked',
  long_ago: 'dashboard.suggestions.reason.longAgo',
  recent: 'dashboard.suggestions.reason.recent',
};

/**
 * Home screen. Renders the read-only aggregate from {@link DashboardStore},
 * which caches the response across navigations (instant return, stable
 * suggestions/random). Each section handles its own empty state; the global
 * empty state shows only when everything is empty/null.
 */
@Component({
  selector: 'app-dashboard',
  imports: [
    TranslatePipe,
    RouterLink,
    ButtonModule,
    Skeleton,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeCoverComponent,
    UserAvatarComponent,
    FamilyFilterComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './dashboard.component.html',
})
export class DashboardComponent implements OnInit {
  private readonly store = inject(DashboardStore);
  private readonly families = inject(FamiliesStore);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  protected readonly showFamilyFilter = computed(() => this.families.families().length > 1);

  protected readonly data = this.store.data;
  protected readonly randomRecipe = this.store.randomRecipe;
  protected readonly loading = this.store.loading;
  protected readonly rerolling = this.store.rerolling;
  protected readonly entryCovers = this.store.entryCovers;
  protected readonly familyIds = this.store.familyIds;

  protected onFamilyIdsChange(ids: string[]): void {
    this.store.setFamilies(ids);
  }

  /** Cover data for a cooking-soon entry, if its recipe image has been resolved. */
  protected cover(entry: PlanningUpcomingEntry): RecipeCoverData | null {
    return (entry.recipeId && this.entryCovers()[entry.recipeId]) || null;
  }

  /** Cover data for a wish's linked recipe, if its image has been resolved. */
  protected wishCover(wish: WishesWish): RecipeCoverData | null {
    return (wish.recipeId && this.entryCovers()[wish.recipeId]) || null;
  }

  /** Placeholder skeleton counts for the recipe rows while loading. */
  protected readonly skeletons = [1, 2, 3, 4];

  /** True only when every section is empty/null — drives the global empty state. */
  protected readonly isEmpty = computed(() => {
    const d = this.data();
    if (!d) {
      return false;
    }
    return (
      !d.newRecipes?.length &&
      !d.latestMealPlan &&
      !d.latestShoppingList &&
      !d.cookingSoon?.length &&
      !d.randomRecipe &&
      !d.suggestions?.length &&
      !d.wishes?.length
    );
  });

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.store.ensureLoaded();
  }

  /** Manual full reload (e.g. to pull fresh suggestions). */
  protected refresh(): void {
    this.store.refresh();
  }

  /** Reroll only the random-recipe card. */
  protected reroll(): void {
    this.store.reroll();
  }

  // ── Navigation ────────────────────────────────────────────────────────────
  /** Open the recipe list filtered by origin (no source = all recipes). */
  protected openRecipesBySource(source?: 'mine' | 'family' | 'shared'): void {
    void this.router.navigate(['/app/recipes'], source ? { queryParams: { source } } : {});
  }
  protected openRecipe(id?: string): void {
    if (id) {
      void this.router.navigate(['/app/recipes', id]);
    }
  }
  protected openMealPlan(plan: PlanningMealPlan | null | undefined): void {
    if (plan?.id) {
      void this.router.navigate(['/app/meal-plans', plan.id]);
    }
  }
  protected openShoppingList(list: PlanningShoppingList | null | undefined): void {
    if (list?.id) {
      void this.router.navigate(['/app/shopping-lists', list.id]);
    }
  }
  protected openEntry(entry: PlanningUpcomingEntry): void {
    if (entry.mealPlanId) {
      void this.router.navigate(['/app/meal-plans', entry.mealPlanId]);
    }
  }
  /** Open a wish's linked recipe when accessible, otherwise the wishes page. */
  protected openWish(wish: WishesWish): void {
    if (wish.recipeAccessible && wish.recipeId) {
      void this.router.navigate(['/app/recipes', wish.recipeId]);
      return;
    }
    void this.router.navigate(['/app/wishes']);
  }

  // ── Formatting helpers ──────────────────────────────────────────────────────
  /** Translated label for a suggestion's `reason` badge. */
  protected reasonLabel(reason?: string): string {
    const key = reason ? REASON_KEYS[reason] : undefined;
    return key ? this.translate.instant(key) : '';
  }

  /** Locale-aware date + time for a scheduled entry. */
  protected formatDate(iso?: string): string {
    return iso
      ? new Date(iso).toLocaleString(this.language.current(), {
          weekday: 'short',
          day: 'numeric',
          month: 'short',
          hour: '2-digit',
          minute: '2-digit',
        })
      : '';
  }
}
