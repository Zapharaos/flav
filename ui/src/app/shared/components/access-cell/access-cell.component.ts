import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';

import { DbutilsShareRecipient, FamilyGroupRef } from '@core/api';
import { LanguageService } from '@core/i18n/language.service';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

/** Named family chips shown before collapsing the rest into "+N". */
const MAX_FAMILIES = 2;
/** Recipient avatars shown before collapsing the rest into "+N". */
const MAX_AVATARS = 3;

/**
 * The "Access" cell of a listing: who can see this row, told from the viewer's
 * side of the relationship.
 *
 * An owner sees who they let in — named family chips, then the avatars of the
 * people they shared with. `shareCount` is the true total, so the overflow chip
 * counts the recipients the payload did not inline.
 *
 * A recipient sees how they got in. The two paths are not exclusive: a row can
 * reach someone through a family pool *and* a direct share, so the family chips
 * and the "shared" tag can appear together.
 *
 * Owned and ungranted reads as "Private". Wishes carry `familyShares` but no
 * user shares, and the cell degrades to family chips on its own.
 */
@Component({
  selector: 'app-access-cell',
  imports: [TranslatePipe, SourceBadgeComponent, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (isEmpty()) {
      @if (owner()) {
        <span class="text-xs text-surface-400">{{ 'source.private' | translate }}</span>
      } @else {
        <span class="text-surface-400">—</span>
      }
    } @else {
      <span class="inline-flex items-center gap-1.5 flex-wrap">
        @for (f of shownFamilies(); track f.id) {
          <span
            [title]="f.name ?? ''"
            class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium bg-primary-50 dark:bg-primary-500/10 text-primary-600 dark:text-primary-300 max-w-[8rem]">
            <i class="pi pi-users !text-[9px] shrink-0"></i>
            <span class="truncate">{{ f.name }}</span>
          </span>
        }
        @if (extraFamilies() > 0) {
          <span class="text-[10px] text-surface-400">+{{ extraFamilies() }}</span>
        }

        <!-- Owner: the people. Recipient: only the fact that a direct share exists. -->
        @if (owner()) {
          @if (shownRecipients().length || extraRecipients() > 0) {
            <span class="inline-flex items-center">
              @for (r of shownRecipients(); track r.userId) {
                <span
                  [title]="r.name || r.email || ''"
                  class="first:ml-0 -ml-1 inline-flex">
                  <app-user-avatar
                    [userId]="r.userId"
                    [name]="r.name || r.email || ''"
                    sizeClass="w-5 h-5 text-[8px] ring-2 ring-surface-0 dark:ring-surface-950" />
                </span>
              }
              @if (extraRecipients() > 0) {
                <span
                  [title]="peopleLabel()"
                  class="first:ml-0 -ml-1 inline-flex items-center justify-center w-5 h-5 rounded-full ring-2 ring-surface-0 dark:ring-surface-950 bg-surface-200 dark:bg-surface-700 text-[8px] font-medium text-surface-600 dark:text-surface-300">
                  +{{ extraRecipients() }}
                </span>
              }
            </span>
          }
        } @else if (source() === 'shared') {
          <app-source-badge source="shared" />
        }
        <!-- Reached through a family pool the payload did not name. -->
        @if (!owner() && source() === 'family' && !families().length) {
          <app-source-badge source="family" />
        }
      </span>
    }
  `,
})
export class AccessCellComponent {
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  /** Origin of the row for the viewer: `mine`, `family` or `shared`. */
  readonly source = input<string | undefined>('mine');
  /** Family groups this row is shared with, named. */
  readonly familyShares = input<FamilyGroupRef[] | undefined>([]);
  /** Inlined recipients of direct shares. Owner reads only. */
  readonly sharedWith = input<DbutilsShareRecipient[] | undefined>([]);
  /** True total of direct shares — may exceed the inlined `sharedWith`. */
  readonly shareCount = input<number | undefined>(0);

  protected readonly owner = computed(() => {
    const s = this.source();
    return !s || s === 'mine';
  });

  protected readonly families = computed(() => this.familyShares() ?? []);
  private readonly recipients = computed(() => this.sharedWith() ?? []);

  protected readonly shownFamilies = computed(() => this.families().slice(0, MAX_FAMILIES));
  protected readonly extraFamilies = computed(() =>
    Math.max(0, this.families().length - MAX_FAMILIES),
  );

  protected readonly shownRecipients = computed(() => this.recipients().slice(0, MAX_AVATARS));

  /**
   * Recipients not drawn: those beyond the avatar cap, plus any the payload
   * omitted (`shareCount` is authoritative, `sharedWith` may be truncated).
   */
  protected readonly extraRecipients = computed(() => {
    const total = Math.max(this.shareCount() ?? 0, this.recipients().length);
    return Math.max(0, total - this.shownRecipients().length);
  });

  /** Nothing to show: no families, no people, and no origin worth a tag. */
  protected readonly isEmpty = computed(
    () =>
      this.families().length === 0 &&
      (this.owner()
        ? this.recipients().length === 0 && (this.shareCount() ?? 0) === 0
        : this.source() !== 'shared' && this.source() !== 'family'),
  );

  protected readonly peopleLabel = computed(() => {
    this.language.current();
    const n = Math.max(this.shareCount() ?? 0, this.recipients().length);
    const key = n === 1 ? 'share.summary.person' : 'share.summary.people';
    return this.translate.instant('share.summary.with', {
      what: this.translate.instant(key, { count: n }),
    });
  });
}
