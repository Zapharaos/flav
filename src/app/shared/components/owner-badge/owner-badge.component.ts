import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

/**
 * Compact "owner + your permission" badge shown on resources shared with the
 * current user. Renders the owner's avatar, identity and a colored permission
 * chip.
 */
@Component({
  selector: 'app-owner-badge',
  imports: [TranslatePipe, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './owner-badge.component.html',
})
export class OwnerBadgeComponent {
  readonly ownerId = input<string | undefined>();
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
