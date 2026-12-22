import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { map, Observable } from 'rxjs';

import { ImageCache } from '@core/images/image-cache.service';

/**
 * Renders an image served by an authenticated endpoint (raw bytes behind a
 * Bearer token). Because a plain `<img src>` cannot carry the auth header, the
 * bytes are fetched via the provided loader, wrapped in an object URL and
 * released on change/destroy.
 *
 * Usage: `<app-auth-image [load]="() => api.downloadRecipeImage(rid, iid)" />`
 */
@Component({
  selector: 'app-auth-image',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './auth-image.component.html',
})
export class AuthImageComponent {
  /** Factory returning the blob stream; changing it re-fetches. */
  readonly load = input<(() => Observable<Blob>) | null>(null);
  /** Share the image under this key (see {@link ImageCache}); without it, nothing is kept. */
  readonly cacheKey = input<string>();
  readonly alt = input('');
  readonly imgClass = input('w-full h-full object-cover');

  /** Show an image with transparent corners (a plate cut out as a PNG) whole, not cropped. */
  readonly fitCutout = input(false);

  protected readonly isCutout = signal(false);
  protected readonly url = signal<string | null>(null);
  protected readonly failed = signal(false);

  private currentObjectUrl: string | null = null;

  constructor() {
    const destroyRef = inject(DestroyRef);
    const cache = inject(ImageCache);
    effect((onCleanup) => {
      const loader = this.load();
      const key = this.cacheKey();
      this.revoke();
      this.url.set(null);
      this.failed.set(false);
      if (!loader) {
        return;
      }
      const url$: Observable<string | null> = key
        ? cache.get(key, loader)
        : loader().pipe(map((blob) => (this.currentObjectUrl = URL.createObjectURL(blob))));
      const sub = url$.subscribe({
        next: (url) => {
          this.url.set(url);
          this.failed.set(!url);
        },
        error: () => this.failed.set(true),
      });
      onCleanup(() => sub.unsubscribe());
    });
    destroyRef.onDestroy(() => this.revoke());
  }

  protected inspect(e: Event): void {
    this.isCutout.set(this.fitCutout() && hasTransparentCorners(e.target as HTMLImageElement));
  }

  private revoke(): void {
    if (this.currentObjectUrl) {
      URL.revokeObjectURL(this.currentObjectUrl);
      this.currentObjectUrl = null;
    }
  }
}

function hasTransparentCorners(img: HTMLImageElement): boolean {
  const last = 15;
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = last + 1;
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    return false;
  }
  ctx.drawImage(img, 0, 0, last + 1, last + 1);
  const corners = [[0, 0], [last, 0], [0, last], [last, last]];
  return corners.every(([x, y]) => ctx.getImageData(x, y, 1, 1).data[3] < 128);
}
