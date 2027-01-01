import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { RecipesRecipeImage } from '@core/api';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { RecipeCoverComponent } from './recipe-cover.component';

/** Number of days a recipe is flagged as "new" after its creation. */
const NEW_THRESHOLD_DAYS = 7;

/** Minimal fields the card renders — satisfied by both owned and shared recipes. */
export interface RecipeCardData {
  id?: string;
  title?: string;
  images?: RecipesRecipeImage[];
  isFavorite?: boolean;
  createdAt?: string;
  /** A draft is flagged: nobody else sees it, whoever it is shared with. */
  status?: string;
  /** Recipe owner id, used to fetch the author avatar. */
  userId?: string;
  /** Display name of the owner (populated by the backend on list paths). */
  ownerName?: string;
  /** Origin in a unified listing: 'mine' | 'family' | 'shared'. */
  source?: string;
}

/**
 * Grid card for a recipe: cover image with a "new" flag, favorite star and a
 * source badge, the title (clamped to two lines) and the author underneath.
 *
 * When {@link link} is provided the card is a real anchor, so middle-click and
 * ctrl/cmd-click open the recipe in a new tab. Otherwise it is a button that
 * emits {@link open} (used by pickers that select rather than navigate).
 */
@Component({
  selector: 'app-recipe-card',
  imports: [NgTemplateOutlet, RouterLink, TranslatePipe, RecipeCoverComponent, SourceBadgeComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-card.component.html',
})
export class RecipeCardComponent {
  readonly recipe = input.required<RecipeCardData>();
  /** RouterLink target; when set the card renders as a navigable anchor. */
  readonly link = input<string | unknown[]>();
  /** Show the favorite star overlay; works for any accessible recipe. */
  readonly showFavorite = input(false);
  readonly open = output<void>();
  /** Emits the desired next favorite state when the star is clicked. */
  readonly favoriteToggle = output<boolean>();

  /** True when the recipe was created within the last {@link NEW_THRESHOLD_DAYS} days. */
  protected readonly isNew = computed(() => {
    const created = this.recipe().createdAt;
    if (!created) {
      return false;
    }
    const ageMs = Date.now() - new Date(created).getTime();
    return ageMs >= 0 && ageMs < NEW_THRESHOLD_DAYS * 24 * 60 * 60 * 1000;
  });

  /** Non-owned recipes (family/shared) show the origin badge. */
  protected readonly isForeign = computed(() => {
    const s = this.recipe().source;
    return s === 'family' || s === 'shared';
  });
}
