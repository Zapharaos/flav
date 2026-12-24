import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { LanguageService } from '@core/i18n/language.service';
import { LanguageSelectorComponent } from '@shared/components/language-selector/language-selector.component';

const REPOSITORY = 'https://github.com/Zapharaos/flav';

/** Public home page. The signed-in users never see it, see landingGuard. */
@Component({
  selector: 'app-landing',
  imports: [RouterLink, TranslatePipe, LanguageSelectorComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './landing.component.html',
  styleUrl: './landing.component.scss',
})
export class LandingComponent {
  /** The screenshots exist in both languages. */
  protected readonly lang = inject(LanguageService).current;

  protected readonly repository = REPOSITORY;
  protected readonly guide = `${REPOSITORY}/blob/main/deploy/README.md`;
  protected readonly commands = [
    `git clone ${REPOSITORY}.git`,
    'cd flav/deploy',
    'cp .env.example .env && chmod 600 .env',
    './deploy.sh <version>',
  ].join('\n');
  protected readonly more = ['family', 'wishes', 'ai', 'security'] as const;
}
