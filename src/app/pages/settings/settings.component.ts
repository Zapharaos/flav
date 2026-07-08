import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';

import { RecipeDensity, RecipeDensityService } from '@core/recipes';
import { ThemePreference, ThemeService } from '@core/theme/theme.service';
import { LanguageSelectorComponent } from '@shared/components/language-selector/language-selector.component';

interface ThemeOption {
  value: ThemePreference;
  icon: string;
  labelKey: string;
}

interface DensityOption {
  value: RecipeDensity;
  icon: string;
  labelKey: string;
}

const THEME_OPTIONS: readonly ThemeOption[] = [
  { value: 'light', icon: 'pi pi-sun', labelKey: 'settings.themeLight' },
  { value: 'dark', icon: 'pi pi-moon', labelKey: 'settings.themeDark' },
  { value: 'system', icon: 'pi pi-desktop', labelKey: 'settings.themeSystem' },
];

const DENSITY_OPTIONS: readonly DensityOption[] = [
  { value: 'compact', icon: 'pi pi-objects-column', labelKey: 'recipes.density.compact' },
  { value: 'comfortable', icon: 'pi pi-columns-2', labelKey: 'recipes.density.comfortable' },
  { value: 'large', icon: 'pi pi-square', labelKey: 'recipes.density.large' },
];

@Component({
  selector: 'app-settings',
  imports: [TranslatePipe, LanguageSelectorComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './settings.component.html',
})
export class SettingsComponent {
  protected readonly theme = inject(ThemeService);
  protected readonly density = inject(RecipeDensityService);
  protected readonly themeOptions = THEME_OPTIONS;
  protected readonly densityOptions = DENSITY_OPTIONS;
}
