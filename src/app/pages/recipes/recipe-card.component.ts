import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { RecipesRecipeImage } from '@core/api';
import { VocabService } from '@shared/vocab/vocab.service';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { RecipeCoverComponent } from './recipe-cover.component';

/** Minimal fields the card renders — satisfied by both owned and shared recipes. */
export interface RecipeCardData {
  id?: string;
  title?: string;
  status?: string;
  course?: string;
  difficulty?: string;
  totalTimeMinutes?: number;
  images?: RecipesRecipeImage[];
  isFavorite?: boolean;
  /** Origin in a unified listing: 'mine' | 'family' | 'shared'. */
  source?: string;
}

/** Grid card for a recipe: cover image, title, course/difficulty and time. */
@Component({
  selector: 'app-recipe-card',
  imports: [TranslatePipe, RecipeCoverComponent, SourceBadgeComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-card.component.html',
})
export class RecipeCardComponent {
  protected readonly vocab = inject(VocabService);

  readonly recipe = input.required<RecipeCardData>();
  /** Show the favorite star overlay (owned recipes only; off for shared cards). */
  readonly showFavorite = input(false);
  readonly open = output<void>();
  /** Emits the desired next favorite state when the star is clicked. */
  readonly favoriteToggle = output<boolean>();
}
