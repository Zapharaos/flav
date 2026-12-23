import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { PrimeTemplate } from 'primeng/api';
import { MultiSelect } from 'primeng/multiselect';

import { FamiliesStore } from '@core/family';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';

/**
 * Multi-select family group filter. Only rendered by the parent when there are
 * at least two groups (a single group offers no meaningful choice).
 * Stateless: the parent owns the selected ids array.
 */
@Component({
  selector: 'app-family-filter',
  imports: [FormsModule, TranslatePipe, PrimeTemplate, MultiSelect, FamilyAvatarComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-multiselect
      [options]="options()"
      [ngModel]="value()"
      (ngModelChange)="valueChange.emit($event)"
      optionLabel="label"
      optionValue="value"
      [showClear]="true"
      [ariaLabel]="'family.filter.label' | translate"
      [placeholder]="'family.filter.all' | translate"
      [styleClass]="'text-sm ' + styleClass()"
      appendTo="body">
      <ng-template pTemplate="item" let-opt>
        <div class="flex items-center gap-2">
          <app-family-avatar [groupId]="opt.value" [name]="opt.label" [hasAvatar]="opt.hasAvatar" sizeClass="w-5 h-5 text-[8px]" />
          <span>{{ opt.label }}</span>
        </div>
      </ng-template>
    </p-multiselect>
  `,
})
export class FamilyFilterComponent implements OnInit {
  private readonly store = inject(FamiliesStore);

  /** Selected group ids. Empty array means no family filter. */
  readonly value = input<string[]>([]);
  readonly valueChange = output<string[]>();
  /** Extra classes for the underlying multiselect (e.g. "w-full" inside a drawer). */
  readonly styleClass = input('');

  ngOnInit(): void {
    this.store.ensureLoaded();
  }

  protected readonly options = computed(() =>
    this.store.families().map((f) => ({
      label: f.name ?? '',
      value: f.id,
      hasAvatar: !!f.avatarKey,
    })),
  );
}
