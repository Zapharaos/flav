import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { RecipesRecipeImage } from '@core/api';
import { VocabService } from '@shared/vocab/vocab.service';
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
}

/** Grid card for a recipe: cover image, title, course/difficulty and time. */
@Component({
  selector: 'app-recipe-card',
  imports: [TranslatePipe, RecipeCoverComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-card.component.html',
})
export class RecipeCardComponent {
  protected readonly vocab = inject(VocabService);

  readonly recipe = input.required<RecipeCardData>();
  readonly open = output<void>();
}
