import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { ScrollerComponent } from '../scroller/scroller.component';

export interface QuickFilter {
  key: string;
  label: string;
  active: boolean;
}

/** One line of chips for the most common filters. Stateless: the parent owns the filters. */
@Component({
  selector: 'app-quick-filters',
  imports: [TranslatePipe, ScrollerComponent],
  host: { class: 'block min-w-0' },
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <app-scroller role="group" [attr.aria-label]="'recipes.quick.label' | translate">
      @for (f of filters(); track f.key) {
        <button type="button" (click)="toggle.emit(f.key)" [attr.aria-pressed]="f.active"
          class="shrink-0 mr-2 last:mr-0 h-8 [@media(pointer:coarse)]:h-11 px-3 rounded-full border text-sm whitespace-nowrap transition-colors cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-primary-400"
          [class]="f.active
            ? 'border-primary-500 bg-primary-500/10 font-medium text-surface-900 dark:text-surface-0'
            : 'border-surface-300 dark:border-surface-700 text-surface-600 dark:text-surface-300 hover:bg-surface-100 dark:hover:bg-surface-800'">
          {{ f.label }}
        </button>
      }
    </app-scroller>
  `,
})
export class QuickFiltersComponent {
  readonly filters = input.required<QuickFilter[]>();
  readonly toggle = output<string>();
}
