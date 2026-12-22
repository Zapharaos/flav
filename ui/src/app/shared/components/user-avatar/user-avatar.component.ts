import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  inject,
  input,
  signal,
} from '@angular/core';

import { UsersService } from '@core/api';
import { AuthService } from '@core/auth';
import { IMAGE_SMALL, ImageCache } from '@core/images/image-cache.service';

/**
 * Round avatar for any user, fetched by id from the authenticated
 * `GET /user/users/{id}/avatar` endpoint (raw bytes behind a Bearer token, so
 * a plain `<img src>` can't carry the header), shared through {@link ImageCache}. Falls back to the user's initials, then a generic user icon.
 */
@Component({
  selector: 'app-user-avatar',
  // The host must not be an inline box: its inline-flex child would sit on the
  // baseline and add descender space, whose size depends on the content (an
  // image vs. initials), knocking stacked avatars out of vertical alignment.
  host: { class: 'inline-flex' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      [class]="sizeClass()"
      class="inline-flex items-center justify-center shrink-0 rounded-full overflow-hidden bg-surface-200 dark:bg-surface-700 text-surface-600 dark:text-surface-300 font-medium uppercase leading-none">
      @if (url(); as u) {
        <img [src]="u" [alt]="name()" class="w-full h-full object-cover" />
      } @else if (initials(); as ini) {
        {{ ini }}
      } @else {
        <i class="pi pi-user"></i>
      }
    </span>
  `,
})
export class UserAvatarComponent {
  private readonly usersApi = inject(UsersService);
  private readonly auth = inject(AuthService);

  readonly userId = input<string | undefined>();
  readonly name = input<string>('');
  /** When explicitly `false`, skip the fetch and go straight to the fallback. */
  readonly hasAvatar = input<boolean | undefined>();
  /** Tailwind sizing (dimensions + font size) for the circle. */
  readonly sizeClass = input('w-7 h-7 text-xs');
  /** Changes when the current user replaces their own picture. */
  private readonly version = computed(() =>
    this.userId() === this.auth.currentUser()?.id ? this.auth.avatarVersion() : 0,
  );

  protected readonly url = signal<string | null>(null);

  /** Up to two uppercase initials derived from the display name, or '' if none. */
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
      const id = this.userId();
      const version = this.version();
      this.url.set(null);
      if (!id || this.hasAvatar() === false) {
        return;
      }
      const sub = cache
        .get(`user:${id}:${version}`, () => this.usersApi.downloadUserAvatar(id, IMAGE_SMALL))
        .subscribe({ next: (url) => this.url.set(url), error: () => this.url.set(null) });
      onCleanup(() => sub.unsubscribe());
    });
  }
}
