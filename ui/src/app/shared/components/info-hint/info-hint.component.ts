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
  templateUrl: './info-hint.component.html',
})
export class InfoHintComponent {
  readonly text = input.required<string>();
}
