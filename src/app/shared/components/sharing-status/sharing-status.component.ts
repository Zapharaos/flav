import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

/**
 * Compact owner-facing indicator of how a resource is shared: a family icon when
 * it's visible to the owner's family group (`sharedWithFamily`), and a share icon
 * with a count of explicit recipient shares (`shareCount`). Renders nothing when
 * neither applies, so it can be dropped in unconditionally on owned items.
 */
@Component({
  selector: 'app-sharing-status',
  imports: [TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (sharedWithFamily() || (shareCount() ?? 0) > 0) {
      <span class="inline-flex items-center gap-2 text-xs text-surface-500">
        @if (sharedWithFamily()) {
          <span class="inline-flex items-center gap-1" [title]="'source.sharedWithFamily' | translate">
            <i class="pi pi-users text-[10px]"></i>
            @if (labels()) { {{ 'source.family' | translate }} }
          </span>
        }
        @if ((shareCount() ?? 0) > 0) {
          <span class="inline-flex items-center gap-1" [title]="'source.sharedWithCount' | translate: { count: shareCount() }">
            <i class="pi pi-share-alt text-[10px]"></i>{{ shareCount() }}
          </span>
        }
      </span>
    }
  `,
})
export class SharingStatusComponent {
  readonly sharedWithFamily = input<boolean | undefined>(false);
  readonly shareCount = input<number | undefined>(0);
  /** Show text labels next to icons (detail header) vs icon-only (compact cards). */
  readonly labels = input(false);
}
