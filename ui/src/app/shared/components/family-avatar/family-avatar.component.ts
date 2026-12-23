import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';

import { FamilyFacade } from '@core/family';
import { IMAGE_SMALL, ImageCache } from '@core/images/image-cache.service';

/**
 * Round avatar for a family group, fetched by id from the authenticated
 * `GET /user/families/{groupId}/avatar` endpoint (raw bytes behind a Bearer token,
 * so a plain `<img src>` can't carry the header), shared through {@link ImageCache}. Falls back to the group's initials, then a generic users icon.
 *
 * Pass `hasAvatar` from the group's `avatarKey` to skip a request that would 404.
 * Bump `version` to force a re-fetch after an upload or removal.
 */
@Component({
  selector: 'app-family-avatar',
  // The host must not be an inline box: its inline-flex child would sit on the
  // baseline and add descender space, whose size depends on the content (an
  // image vs. initials), knocking stacked avatars out of vertical alignment.
  host: { class: 'inline-flex' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      [class]="sizeClass()"
      class="inline-flex items-center justify-center shrink-0 rounded-full overflow-hidden bg-primary-50 dark:bg-surface-700 text-primary-500 font-medium uppercase leading-none">
      @if (url(); as u) {
        <img [src]="u" [alt]="name()" class="w-full h-full object-cover" />
      } @else if (initials(); as ini) {
        {{ ini }}
      } @else {
        <i class="pi pi-users"></i>
      }
    </span>
  `,
})
export class FamilyAvatarComponent {
  private readonly facade = inject(FamilyFacade);

  readonly groupId = input<string | undefined>();
  readonly name = input<string>('');
  /** When explicitly `false`, skip the fetch and go straight to the fallback. */
  readonly hasAvatar = input<boolean | undefined>();
  /** Tailwind sizing (dimensions + font size) for the circle. */
  readonly sizeClass = input('w-11 h-11 text-sm');
  /** Bump to force a re-fetch after an upload/removal. */
  readonly version = input(0);

  protected readonly url = signal<string | null>(null);

  /** Up to two uppercase initials derived from the group name, or '' if none. */
  protected readonly initials = computed(() =>
    this.name()
      .split(/\s+/)
      .filter((p) => p.length > 0)
      .slice(0, 2)
      .map((p) => p[0])
      .join('')
      .toUpperCase(),
  );

  constructor() {
    const cache = inject(ImageCache);
    effect((onCleanup) => {
      const id = this.groupId();
      const version = this.version();
      this.url.set(null);
      if (!id || this.hasAvatar() === false) {
        return;
      }
      const sub = cache
        .get(`family:${id}:${version}`, () => this.facade.downloadAvatar(id, IMAGE_SMALL))
        .subscribe({ next: (url) => this.url.set(url), error: () => this.url.set(null) });
      onCleanup(() => sub.unsubscribe());
    });
  }
}
