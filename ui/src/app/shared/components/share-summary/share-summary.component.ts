import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';

import { FamiliesStore } from '@core/family';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';
import { ShareEntry } from '@shared/components/share-dialog/share-types';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import { LanguageService } from '@core/i18n/language.service';

/** Max avatars drawn before collapsing the rest into a "+N" chip. */
const MAX_AVATARS = 4;

/**
 * Owner-facing summary of who can see a resource: a stack of family and user
 * avatars followed by a plain sentence ("Shared with Freitag and 2 people").
 * Clicking it opens the share dialog — including when nothing is shared yet, so
 * the empty state is the entry point to inviting someone.
 *
 * Only the owner sees this: recipients cannot manage grants, and must not learn
 * who else the owner shared with.
 */
@Component({
  selector: 'app-share-summary',
  imports: [FamilyAvatarComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      type="button"
      (click)="open.emit()"
      [attr.aria-label]="manageLabel()"
      [title]="manageLabel()"
      class="touch-target -my-2.5 md:my-0 group inline-flex items-center gap-2 max-w-full min-w-0 -ml-1 px-1 py-0.5 rounded-md text-xs text-surface-500 hover:text-surface-700 dark:hover:text-surface-300 hover:bg-surface-100 dark:hover:bg-surface-800 transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400">
      @if (avatars().length) {
        <!-- The ring rides on the avatar's own round element, not on a wrapper: a
             wrapper's box does not hug the circle, so the outline read as a square. -->
        <span class="flex items-center shrink-0">
          @for (a of avatars(); track a.key) {
            <span class="first:ml-0 -ml-1 inline-flex">
              @if (a.kind === 'family') {
                <app-family-avatar
                  [groupId]="a.id"
                  [name]="a.name"
                  [hasAvatar]="a.hasAvatar"
                  [sizeClass]="avatarClass" />
              } @else {
                <app-user-avatar [userId]="a.id" [name]="a.name" [sizeClass]="avatarClass" />
              }
            </span>
          }
          @if (overflow() > 0) {
            <span
              [class]="avatarClass"
              class="first:ml-0 -ml-1 inline-flex items-center justify-center rounded-full bg-surface-200 dark:bg-surface-700 font-medium text-surface-600 dark:text-surface-300">
              +{{ overflow() }}
            </span>
          }
        </span>
      }
      <span class="truncate">{{ sentence() }}</span>
      <i class="pi pi-angle-right !text-[10px] shrink-0 opacity-0 group-hover:opacity-100 transition-opacity"></i>
    </button>
  `,
})
export class ShareSummaryComponent {
  private readonly store = inject(FamiliesStore);
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  /**
   * Size + the separating ring, applied to each avatar's own round element so the
   * outline follows the circle. Stacked avatars overlap, and the ring is painted in
   * the page background colour, so it reads as a cut-out rather than a border.
   */
  protected readonly avatarClass =
    'w-6 h-6 text-[9px] ring-2 ring-surface-0 dark:ring-surface-950';

  /** Family groups this resource is shared with. */
  readonly familyIds = input<string[]>([]);
  /** Explicit per-user grants. */
  readonly shares = input<ShareEntry[]>([]);

  readonly open = output<void>();

  /** The granted groups, resolved against the user's own groups for name + avatar. */
  private readonly grantedFamilies = computed(() => {
    const ids = this.familyIds();
    return this.store.families().filter((f) => !!f.id && ids.includes(f.id));
  });

  /** Families first, then people — the order the share dialog lists them in. */
  private readonly recipients = computed(() => [
    ...this.grantedFamilies().map((f) => ({
      kind: 'family' as const,
      key: 'f:' + f.id,
      id: f.id,
      name: f.name ?? '',
      hasAvatar: !!f.avatarKey,
    })),
    ...this.shares().map((s) => ({
      kind: 'user' as const,
      key: 'u:' + s.userId,
      id: s.userId,
      name: s.name || s.email || '',
      hasAvatar: undefined,
    })),
  ]);

  protected readonly avatars = computed(() => this.recipients().slice(0, MAX_AVATARS));
  protected readonly overflow = computed(() => Math.max(0, this.recipients().length - MAX_AVATARS));

  protected readonly manageLabel = computed(() => {
    this.language.current();
    return this.translate.instant('share.summary.manage');
  });

  /**
   * "Shared with Freitag and 2 people" — families named (2 max, then "+N"), people
   * counted. Falls back to the private sentence when nothing is granted.
   */
  protected readonly sentence = computed(() => {
    this.language.current();
    const families = this.grantedFamilies();
    const people = this.shares().length;
    if (!families.length && !people) {
      return this.translate.instant('share.summary.empty');
    }

    const parts: string[] = [];
    if (families.length) {
      const names = families.slice(0, 2).map((f) => f.name ?? '');
      const rest = families.length - names.length;
      parts.push(rest > 0 ? `${names.join(', ')} +${rest}` : names.join(', '));
    }
    if (people) {
      // ngx-translate has no plural rules; pick the key rather than print "1 personne(s)".
      const key = people === 1 ? 'share.summary.person' : 'share.summary.people';
      parts.push(this.translate.instant(key, { count: people }));
    }
    const what = parts.join(this.translate.instant('share.summary.and'));
    return this.translate.instant('share.summary.with', { what });
  });
}
