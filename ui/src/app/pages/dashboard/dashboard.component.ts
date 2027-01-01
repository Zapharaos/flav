import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, OnInit } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Skeleton } from 'primeng/skeleton';

import { IngredientsService, PlanningUpcomingEntry, RecipesService, WishesWish } from '@core/api';
import { FamiliesStore } from '@core/family';
import { LanguageService } from '@core/i18n/language.service';

import { RecipeCardComponent } from '@pages/recipes/recipe-card.component';
import { RecipeCardSkeletonComponent } from '@pages/recipes/recipe-card-skeleton.component';
import { IMAGE_SMALL } from '@core/images/image-cache.service';
import { RecipeCoverComponent, RecipeCoverData } from '@pages/recipes/recipe-cover.component';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { ScrollerComponent } from '@shared/components/scroller/scroller.component';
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
 * Home screen: what to cook and buy next, then ideas. Renders the read-only aggregate from
 * {@link DashboardStore}. Sections without content are left out.
 */
@Component({
  selector: 'app-dashboard',
  imports: [
    NgTemplateOutlet,
    AuthImageComponent,
    TranslatePipe,
    RouterLink,
    ButtonModule,
    Skeleton,
    RecipeCardComponent,
    RecipeCardSkeletonComponent,
    RecipeCoverComponent,
    ScrollerComponent,
    UserAvatarComponent,
    FamilyFilterComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './dashboard.component.html',
})
export class DashboardComponent implements OnInit {
  private readonly store = inject(DashboardStore);
  private readonly families = inject(FamiliesStore);
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);
  private readonly recipesApi = inject(RecipesService);
  private readonly ingredientsApi = inject(IngredientsService);

  protected readonly showFamilyFilter = computed(() => this.families.families().length > 1);

  protected readonly data = this.store.data;
  protected readonly failed = this.store.failed;
  protected readonly smallImage = IMAGE_SMALL;
  protected readonly entryCovers = this.store.entryCovers;
  protected readonly familyIds = this.store.familyIds;

  /** Pictures of the latest plan's recipes and of the latest list's ingredients. */
  protected readonly planThumbs = computed(() =>
    (this.data()?.latestMealPlanCovers ?? []).map((c) => ({
      key: `recipe:${c.imageId}:${IMAGE_SMALL}`,
      load: () => this.recipesApi.downloadRecipeImage(c.recipeId!, c.imageId!, IMAGE_SMALL),
    })),
  );
  protected readonly listThumbs = computed(() =>
    (this.data()?.latestShoppingListThumbs ?? []).map((t) => ({
      key: `ingredient:${t.imageId}`,
      load: () => this.ingredientsApi.downloadIngredientImage(t.ingredientId!, t.imageId!, IMAGE_SMALL),
    })),
  );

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
      !d.suggestions?.length &&
      !d.wishes?.length
    );
  });

  ngOnInit(): void {
    this.families.ensureLoaded();
    this.store.refresh();
  }

  protected retry(): void {
    this.store.refresh();
  }

  /** A wish's linked recipe when accessible, otherwise the wishes page. */
  protected wishLink(wish: WishesWish): string[] {
    return wish.recipeAccessible && wish.recipeId
      ? ['/app/recipes', wish.recipeId]
      : ['/app/wishes'];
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
