import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { Observable } from 'rxjs';

import { IngredientsService, UtensilsService } from '@core/api';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';

/**
 * Small round thumbnail for a shared-library ingredient or utensil. Looks up the
 * entry's images and renders the first one when available; renders nothing
 * otherwise (so it never leaves an empty placeholder for entries without an image).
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

  private readonly imageId = signal<string | null>(null);

  protected readonly loader = computed<(() => Observable<Blob>) | null>(() => {
    const entryId = this.id();
    const imageId = this.imageId();
    if (!entryId || !imageId) {
      return null;
    }
    return () =>
      this.kind() === 'ingredient'
        ? this.ingredients.downloadIngredientImage(entryId, imageId)
        : this.utensils.downloadUtensilImage(entryId, imageId);
  });

  constructor() {
    // Re-resolve the first image whenever the target entry changes (the picker
    // reuses one thumb across different matched ingredients as you type).
    effect((onCleanup) => {
      const entryId = this.id();
      this.imageId.set(null);
      if (!entryId) {
        return;
      }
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
        },
        error: () => {},
      });
      onCleanup(() => sub.unsubscribe());
    });
  }
}
