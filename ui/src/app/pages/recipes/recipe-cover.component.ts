import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { Observable } from 'rxjs';

import { RecipesRecipeImage, RecipesService } from '@core/api';
import { IMAGE_MEDIUM } from '@core/images/image-cache.service';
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
      <app-auth-image class="block w-full h-full" [load]="l" [cacheKey]="cacheKey()" [alt]="alt()" [imgClass]="imgClass()" [fitCutout]="true" />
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

  /** Longest side to ask for: IMAGE_SMALL for list rows. */
  readonly size = input(IMAGE_MEDIUM);

  private readonly target = computed(() => {
    // Prefer explicit recipeId/imageId when provided.
    const recipeId = this.recipeId() ?? this.recipe()?.id;
    const images = this.recipe()?.images ?? [];
    const imageId = this.recipeId()
      ? this.imageId()
      : (images.find((i) => i.role === 'cover') ?? images.find((i) => i.role !== 'video'))?.id;
    return recipeId && imageId ? { recipeId, imageId } : null;
  }, { equal: (a, b) => a?.recipeId === b?.recipeId && a?.imageId === b?.imageId });

  protected readonly cacheKey = computed(() => `recipe:${this.target()?.imageId}:${this.size()}`);

  protected readonly loader = computed<(() => Observable<Blob>) | null>(() => {
    const t = this.target();
    const size = this.size();
    return t && (() => this.recipesApi.downloadRecipeImage(t.recipeId, t.imageId, size));
  });
}
