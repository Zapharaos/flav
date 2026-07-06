import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Tooltip } from 'primeng/tooltip';

/**
 * Small "ⓘ" icon revealing a tooltip that explains a less-obvious field.
 * Usage: `<app-info-hint [text]="'recipes.hint.nutriScore' | translate" />`
 */
@Component({
  selector: 'app-info-hint',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <i
      class="pi pi-info-circle text-surface-400 hover:text-surface-500 cursor-help align-middle !text-[10px]"
      [pTooltip]="text()"
      tooltipPosition="top"></i>
  `,
})
export class InfoHintComponent {
  readonly text = input.required<string>();
}
