import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { Observable } from 'rxjs';

import { RecipesRecipeImage, RecipesService } from '@core/api';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';

/** Minimal recipe shape needed to resolve a cover image. */
export interface RecipeCoverData {
  id?: string;
  images?: RecipesRecipeImage[];
}

/**
 * Renders a recipe's cover image (or a fallback icon) inside whatever sized,
 * clipped container the caller provides. Centralizes the cover-resolution logic
 * shared by the recipe grid card and the various recipe pickers/lists.
 */
@Component({
  selector: 'app-recipe-cover',
  imports: [AuthImageComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  // Fill the caller's sized/clipped container so the fallback icon and the image
  // occupy the exact same box (the host is inline by default and would collapse).
  host: { class: 'block w-full h-full' },
  template: `
    @if (loader(); as l) {
      <app-auth-image class="block w-full h-full" [load]="l" [alt]="alt()" [imgClass]="imgClass()" />
    } @else {
      <div
        class="w-full h-full flex items-center justify-center text-surface-300 dark:text-surface-600">
        <i class="pi pi-image" [class]="iconClass()"></i>
      </div>
    }
  `,
})
export class RecipeCoverComponent {
  private readonly recipesApi = inject(RecipesService);

  readonly recipe = input<RecipeCoverData | null>(null);
  readonly alt = input('');
  readonly imgClass = input('w-full h-full object-cover');
  readonly iconClass = input('text-base');
  /**
   * Alternative to `recipe`: pass a known recipeId + imageId directly (e.g. when
   * only snapshot ids are available, without a full RecipeCoverData object).
   */
  readonly recipeId = input<string | undefined>(undefined);
  readonly imageId = input<string | undefined>(undefined);

  protected readonly loader = computed<(() => Observable<Blob>) | null>(() => {
    // Prefer explicit recipeId/imageId when provided.
    const directRecipeId = this.recipeId();
    const directImageId = this.imageId();
    if (directRecipeId && directImageId) {
      return () => this.recipesApi.downloadRecipeImage(directRecipeId, directImageId);
    }
    const r = this.recipe();
    const images = r?.images ?? [];
    if (!r?.id || images.length === 0) {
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
