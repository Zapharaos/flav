import { ApplicationConfig, provideZonelessChangeDetection } from '@angular/core';
import { registerLocaleData } from '@angular/common';
import localeFr from '@angular/common/locales/fr';
import localeEn from '@angular/common/locales/en';
import {
  provideRouter,
  withComponentInputBinding,
  withInMemoryScrolling,
  withRouterConfig,
} from '@angular/router';
import { provideHttpClient, withFetch, withInterceptors } from '@angular/common/http';
import { provideAnimationsAsync } from '@angular/platform-browser/animations/async';
import { providePrimeNG } from 'primeng/config';
import { ConfirmationService, MessageService } from 'primeng/api';
import { provideTranslateParser, provideTranslateService } from '@ngx-translate/core';
import { provideTranslateHttpLoader } from '@ngx-translate/http-loader';

import { AppPreset } from '@core/theme/app-preset';
import { provideApi } from '@core/api';
import { authInterceptor, LocalStorageTokenStorage, TokenStorage } from '@core/auth';
import { DEFAULT_LANGUAGE } from '@core/i18n/language.service';
import { PluralParser } from '@core/i18n/plural-parser';
import { environment } from '@environments/environment';

import { routes } from './app.routes';

registerLocaleData(localeFr);
registerLocaleData(localeEn);

export const appConfig: ApplicationConfig = {
  providers: [
    provideZonelessChangeDetection(),
    provideRouter(
      routes,
      withComponentInputBinding(),
      // Keeps the history right when a page refuses to be left (unsaved changes).
      withRouterConfig({ canceledNavigationResolution: 'computed' }),
      // Forward goes to the top, back returns to where the page was.
      withInMemoryScrolling({ scrollPositionRestoration: 'enabled' }),
    ),
    // Required by PrimeNG overlays (p-select panel, etc.) to size/animate
    // correctly — without it, overlays can render collapsed (0×0).
    provideAnimationsAsync(),
    provideHttpClient(withFetch(), withInterceptors([authInterceptor])),

    // Generated OpenAPI client: base host only, /api/v1 is added per-endpoint.
    provideApi(environment.apiUrl),
    // Swap for InMemoryTokenStorage to trade persistence for reduced XSS exposure.
    { provide: TokenStorage, useClass: LocalStorageTokenStorage },

    providePrimeNG({
      theme: {
        preset: AppPreset,
        options: {
          // Matches the Tailwind dark-mode selector (see tailwind.config.js).
          darkModeSelector: '.dark',
        },
      },
    }),

    provideTranslateService({
      loader: provideTranslateHttpLoader({ prefix: '/assets/i18n/', suffix: '.json' }),
      parser: provideTranslateParser(PluralParser),
      fallbackLang: DEFAULT_LANGUAGE,
      lang: DEFAULT_LANGUAGE,
    }),

    MessageService,
    ConfirmationService,
  ],
};
