import { ChangeDetectionStrategy, Component, effect, inject, input, signal } from '@angular/core';

import { RecipesService } from '@core/api';
import { environment } from '@environments/environment';

/**
 * Plays a recipe video. A `<video>` cannot send the session token, so it streams from a link
 * that only opens this video.
 */
@Component({
  selector: 'app-recipe-video',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { class: 'contents' },
  template: `
    @if (url(); as src) {
      <video [src]="src" [class]="videoClass()" controls playsinline preload="metadata"></video>
    }
  `,
})
export class RecipeVideoComponent {
  readonly recipeId = input.required<string>();
  readonly videoId = input.required<string>();
  readonly videoClass = input('w-full h-full');

  protected readonly url = signal<string | null>(null);

  constructor() {
    const api = inject(RecipesService);
    effect((onCleanup) => {
      this.url.set(null);
      const sub = api.createVideoTicket(this.recipeId(), this.videoId()).subscribe({
        next: ({ ticket }) => this.url.set(`${environment.apiUrl}/api/v1/videos?ticket=${ticket}`),
        error: () => this.url.set(null),
      });
      onCleanup(() => sub.unsubscribe());
    });
  }
}
