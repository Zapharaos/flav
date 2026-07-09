import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslateService } from '@ngx-translate/core';
import { MultiSelect } from 'primeng/multiselect';

import { LanguageService } from '@core/i18n/language.service';

export type SourceFilterValue = 'mine' | 'family' | 'shared';

/**
 * Origin filter for unified listings (mine / family / shared). Multi-select so the
 * user can combine origins (e.g. family + shared); an empty selection means "all".
 * Stateless — the parent owns the value and reacts to {@link valueChange}.
 */
@Component({
  selector: 'app-source-filter',
  imports: [FormsModule, MultiSelect],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-multiSelect
      [options]="options()"
      [ngModel]="value()"
      (ngModelChange)="valueChange.emit($event)"
      optionLabel="label"
      optionValue="value"
      [showToggleAll]="false"
      [showHeader]="false"
      [showClear]="value().length > 0"
      [placeholder]="allLabel()"
      [selectedItemsLabel]="selectedLabel()"
      [maxSelectedLabels]="2"
      [styleClass]="'text-sm ' + styleClass()"
      appendTo="body" />
  `,
})
export class SourceFilterComponent {
  private readonly translate = inject(TranslateService);
  private readonly language = inject(LanguageService);

  readonly value = input<SourceFilterValue[]>([]);
  readonly valueChange = output<SourceFilterValue[]>();
  /** Extra classes for the underlying select (e.g. "w-full" inside a drawer). */
  readonly styleClass = input('');

  /** Options rebuilt on language change so labels stay localized. */
  protected readonly options = computed(() => {
    this.language.current();
    return [
      { label: this.translate.instant('source.filter.mine'), value: 'mine' },
      { label: this.translate.instant('source.filter.family'), value: 'family' },
      { label: this.translate.instant('source.filter.shared'), value: 'shared' },
    ];
  });

  protected readonly allLabel = computed(() => {
    this.language.current();
    return this.translate.instant('source.filter.all');
  });

  protected readonly selectedLabel = computed(() => {
    this.language.current();
    return this.translate.instant('source.filter.selected');
  });
}
