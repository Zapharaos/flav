import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { Observable } from 'rxjs';

import { RecipesRecipeImage, RecipesService } from '@core/api';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { VocabService } from '@shared/vocab/vocab.service';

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
  imports: [TranslatePipe, AuthImageComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-card.component.html',
})
export class RecipeCardComponent {
  private readonly recipesApi = inject(RecipesService);
  protected readonly vocab = inject(VocabService);

  readonly recipe = input.required<RecipeCardData>();
  readonly open = output<void>();

  protected readonly coverLoader = computed<(() => Observable<Blob>) | null>(() => {
    const r = this.recipe();
    const images = r.images ?? [];
    if (!r.id || images.length === 0) {
      return null;
    }
    const cover: RecipesRecipeImage = images.find((i) => i.role === 'cover') ?? images[0];
    if (!cover.id) {
      return null;
    }
    const recipeId = r.id;
    const imageId = cover.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
  });
}
