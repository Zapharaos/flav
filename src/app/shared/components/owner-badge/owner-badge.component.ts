import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

/**
 * Compact "owner + your permission" badge shown on resources shared with the
 * current user. Renders the owner identity and a colored permission chip.
 */
@Component({
  selector: 'app-owner-badge',
  imports: [TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      class="inline-flex items-center gap-2 px-2.5 py-1 rounded-full text-xs bg-surface-100 dark:bg-surface-800 text-surface-600 dark:text-surface-300">
      <i class="pi pi-user text-[10px]"></i>
      <span class="truncate max-w-[14rem]">{{ ownerName() || ownerEmail() }}</span>
      @if (permission(); as p) {
        <span
          class="px-1.5 py-0.5 rounded-full text-[10px] font-medium"
          [class]="chipClass()">
          {{ 'share.permission.' + p | translate }}
        </span>
      }
    </span>
  `,
})
export class OwnerBadgeComponent {
  readonly ownerEmail = input<string | undefined>('');
  readonly ownerName = input<string | undefined>('');
  readonly permission = input<string | undefined>('');

  protected readonly chipClass = computed(() => {
    switch (this.permission()) {
      case 'owner':
        return 'bg-primary-100 dark:bg-primary-500/15 text-primary-700 dark:text-primary-400';
      case 'edit':
        return 'bg-green-100 dark:bg-green-500/15 text-green-700 dark:text-green-400';
      default:
        return 'bg-surface-200 dark:bg-surface-700 text-surface-500 dark:text-surface-400';
    }
  });
}
