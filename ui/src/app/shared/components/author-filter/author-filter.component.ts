import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { PrimeTemplate } from 'primeng/api';
import { MultiSelect } from 'primeng/multiselect';

import { DbutilsAuthor } from '@core/api';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

/**
 * Dumb multiselect for filtering by author. Parents own the options (loaded
 * from the domain-specific /authors endpoint) and the selected ids. Stateless.
 */
@Component({
  selector: 'app-author-filter',
  imports: [FormsModule, PrimeTemplate, MultiSelect, UserAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-multiselect
      [options]="options()"
      [ngModel]="value()"
      (ngModelChange)="valueChange.emit($event)"
      optionLabel="label"
      optionValue="value"
      [showClear]="true"
      [showToggleAll]="false"
      [filter]="authors().length > 6"
      [placeholder]="placeholder()"
      [styleClass]="'text-sm ' + styleClass()"
      appendTo="body">
      <ng-template pTemplate="item" let-opt>
        <div class="flex items-center gap-2">
          <app-user-avatar [userId]="opt.userId" [name]="opt.label" sizeClass="w-5 h-5 text-[8px]" />
          <span>{{ opt.label }}</span>
        </div>
      </ng-template>
    </p-multiselect>
  `,
})
export class AuthorFilterComponent {
  readonly authors = input<DbutilsAuthor[]>([]);
  readonly value = input<string[]>([]);
  readonly valueChange = output<string[]>();
  readonly placeholder = input('—');
  readonly styleClass = input('');

  protected readonly options = computed(() =>
    this.authors().map((a) => ({
      label: `${a.name || a.email} (${a.count ?? 0})`,
      value: a.userId,
      userId: a.userId,
    })),
  );
}
