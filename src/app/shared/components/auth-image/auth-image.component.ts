import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';
import { Observable } from 'rxjs';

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
  template: `
    @if (url(); as u) {
      <img [src]="u" [alt]="alt()" [class]="imgClass()" />
    } @else if (failed()) {
      <div [class]="imgClass()" class="flex items-center justify-center bg-surface-100 dark:bg-surface-800 text-surface-400">
        <i class="pi pi-image"></i>
      </div>
    } @else {
      <div [class]="imgClass()" class="animate-pulse bg-surface-100 dark:bg-surface-800"></div>
    }
  `,
})
export class AuthImageComponent {
  /** Factory returning the blob stream; changing it re-fetches. */
  readonly load = input<(() => Observable<Blob>) | null>(null);
  readonly alt = input('');
  readonly imgClass = input('w-full h-full object-cover');

  protected readonly url = signal<string | null>(null);
  protected readonly failed = signal(false);

  private currentObjectUrl: string | null = null;

  constructor() {
    const destroyRef = inject(DestroyRef);
    effect((onCleanup) => {
      const loader = this.load();
      this.revoke();
      this.url.set(null);
      this.failed.set(false);
      if (!loader) {
        return;
      }
      const sub = loader().subscribe({
        next: (blob) => {
          this.revoke();
          this.currentObjectUrl = URL.createObjectURL(blob);
          this.url.set(this.currentObjectUrl);
        },
        error: () => this.failed.set(true),
      });
      onCleanup(() => sub.unsubscribe());
    });
    destroyRef.onDestroy(() => this.revoke());
  }

  private revoke(): void {
    if (this.currentObjectUrl) {
      URL.revokeObjectURL(this.currentObjectUrl);
      this.currentObjectUrl = null;
    }
  }
}
