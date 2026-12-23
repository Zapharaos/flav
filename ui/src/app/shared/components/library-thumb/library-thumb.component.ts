import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { Observable } from 'rxjs';

import { IngredientsService, UtensilsService } from '@core/api';
import { IMAGE_SMALL } from '@core/images/image-cache.service';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';

/**
 * Small round thumbnail for a shared-library ingredient or utensil. Renders the
 * entry's image when one exists (images are manual — uploaded on create or from the
 * admin detail page), otherwise nothing.
 */
@Component({
  selector: 'app-library-thumb',
  imports: [AuthImageComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './library-thumb.component.html',
})
export class LibraryThumbComponent {
  private readonly ingredients = inject(IngredientsService);
  private readonly utensils = inject(UtensilsService);

  readonly kind = input.required<'ingredient' | 'utensil'>();
  readonly id = input<string>();
  readonly size = input('1.5rem');

  protected readonly imageId = signal<string | null>(null);
  /** True while the entry's image list is in flight, so we can show a placeholder. */
  protected readonly resolving = signal(false);

  protected readonly loader = computed<(() => Observable<Blob>) | null>(() => {
    const entryId = this.id();
    const imageId = this.imageId();
    if (!entryId || !imageId) {
      return null;
    }
    return () =>
      this.kind() === 'ingredient'
        ? this.ingredients.downloadIngredientImage(entryId, imageId, IMAGE_SMALL)
        : this.utensils.downloadUtensilImage(entryId, imageId, IMAGE_SMALL);
  });

  constructor() {
    // Re-resolve the image whenever the target entry changes (the picker reuses one
    // thumb across different matched ingredients as you type).
    effect((onCleanup) => {
      const entryId = this.id();
      this.imageId.set(null);
      if (!entryId) {
        this.resolving.set(false);
        return;
      }
      this.resolving.set(true);
      const images$: Observable<Array<{ id?: string }>> =
        this.kind() === 'ingredient'
          ? this.ingredients.listIngredientImages(entryId)
          : this.utensils.listUtensilImages(entryId);
      const sub = images$.subscribe({
        next: (imgs) => {
          const first = imgs?.[0]?.id;
          if (first) {
            this.imageId.set(first);
          }
          this.resolving.set(false);
        },
        error: () => this.resolving.set(false),
      });
      onCleanup(() => sub.unsubscribe());
    });
  }
}
