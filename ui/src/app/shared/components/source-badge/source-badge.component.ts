import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

/**
 * Discreet origin chip for unified listings: shows "Family" for `source === 'family'`
 * and "Shared" for `source === 'shared'`. Renders nothing for `mine` or empty, so it
 * can be dropped unconditionally into any card/row.
 */
@Component({
  selector: 'app-source-badge',
  imports: [TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (label(); as key) {
      <span
        class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-medium"
        [class]="chipClass()">
        <i class="pi text-[9px]" [class]="icon()"></i>
        {{ key | translate }}
      </span>
    }
  `,
})
export class SourceBadgeComponent {
  readonly source = input<string | undefined>();

  protected readonly label = computed(() => {
    switch (this.source()) {
      case 'family':
        return 'source.family';
      case 'shared':
        return 'source.shared';
      default:
        return null;
    }
  });

  protected readonly icon = computed(() =>
    this.source() === 'family' ? 'pi-users' : 'pi-share-alt',
  );

  protected readonly chipClass = computed(() =>
    this.source() === 'family'
      ? 'bg-primary-50 dark:bg-primary-500/10 text-primary-600 dark:text-primary-400'
      : 'bg-surface-100 dark:bg-surface-800 text-surface-500 dark:text-surface-400',
  );
}
