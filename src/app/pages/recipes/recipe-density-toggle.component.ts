import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslateService } from '@ngx-translate/core';
import { Select } from 'primeng/select';

import { RecipeDensity, RecipeDensityService } from '@core/recipes';

/** Cover-image size picker for recipe grids: a labelled dropdown matching the
 *  page's other filter selects, bound to the global density preference. */
@Component({
  selector: 'app-recipe-density-toggle',
  imports: [FormsModule, Select],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-select
      size="small"
      [options]="options()"
      optionLabel="label"
      optionValue="value"
      [ngModel]="density.density()"
      (ngModelChange)="density.set($event)"
      styleClass="w-40" />
  `,
})
export class RecipeDensityToggleComponent {
  protected readonly density = inject(RecipeDensityService);
  private readonly translate = inject(TranslateService);

  private readonly lang = signal(this.translate.currentLang ?? this.translate.getDefaultLang());

  protected readonly options = computed<{ label: string; value: RecipeDensity }[]>(() => {
    this.lang(); // establish reactive dependency on the active language
    return (['compact', 'comfortable', 'large'] as const).map((value) => ({
      value,
      label: this.translate.instant('recipes.density.' + value),
    }));
  });

  constructor() {
    this.translate.onLangChange.subscribe((e) => this.lang.set(e.lang));
  }
}
