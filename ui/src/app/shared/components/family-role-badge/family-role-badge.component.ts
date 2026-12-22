import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

/**
 * Membership-role chip (owner / admin / member) for a family group. Shared by the
 * group list and the member rows of the group detail so both read identically.
 */
@Component({
  selector: 'app-family-role-badge',
  imports: [TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span
      class="shrink-0 inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-medium"
      [class.bg-primary-100]="role() === 'owner'"
      [class.text-primary-700]="role() === 'owner'"
      [class.dark:bg-primary-500/20]="role() === 'owner'"
      [class.dark:text-primary-300]="role() === 'owner'"
      [class.bg-primary-50]="role() === 'admin'"
      [class.text-primary-600]="role() === 'admin'"
      [class.dark:bg-primary-500/10]="role() === 'admin'"
      [class.bg-surface-100]="role() === 'member'"
      [class.dark:bg-surface-800]="role() === 'member'"
      [class.text-surface-500]="role() === 'member'">
      @if (role() === 'owner') {
        <i class="pi pi-crown text-[9px]"></i>
      }
      {{ 'family.role.' + role() | translate }}
    </span>
  `,
})
export class FamilyRoleBadgeComponent {
  readonly role = input.required<string>();
}
