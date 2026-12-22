import {
  ChangeDetectionStrategy,
  Component,
  ViewEncapsulation,
  computed,
  inject,
  input,
} from '@angular/core';
import { httpResource } from '@angular/common/http';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { Marked } from 'marked';

import { LanguageService } from '@core/i18n/language.service';

import { HELP_BASE_ROUTE, HELP_CHAPTERS, rewriteHelpLink } from './help-chapters';

const markdown = new Marked({
  walkTokens: (token) => {
    if (token.type === 'link') {
      token.href = rewriteHelpLink(token.href);
    }
  },
});

/** In-app user guide: renders the markdown chapters of `docs/user-guide`. */
@Component({
  selector: 'app-help',
  imports: [RouterLink, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  // The rendered markdown carries no encapsulation attribute; styles are scoped by class.
  encapsulation: ViewEncapsulation.None,
  templateUrl: './help.component.html',
  styleUrl: './help.component.scss',
})
export class HelpComponent {
  private readonly router = inject(Router);
  private readonly language = inject(LanguageService);

  /** Chapter slug from the route; none or unknown shows the contents page. */
  readonly page = input<string>();

  protected readonly base = HELP_BASE_ROUTE;
  protected readonly chapters = HELP_CHAPTERS;
  protected readonly index = computed(() =>
    Math.max(0, HELP_CHAPTERS.findIndex((c) => c.slug === this.page())),
  );
  protected readonly previous = computed(() => HELP_CHAPTERS[this.index() - 1]);
  protected readonly next = computed(() => HELP_CHAPTERS[this.index() + 1]);

  /** Reloads by itself when the chapter or the interface language changes. */
  protected readonly content = httpResource.text(
    () => {
      const folder = this.language.current() === 'fr' ? 'fr/' : '';
      return `/assets/user-guide/${folder}${HELP_CHAPTERS[this.index()].file}`;
    },
    // Bound to [innerHTML], so Angular still sanitizes the result.
    { parse: (md) => markdown.parse(md, { async: false }) },
  );

  /** Routes in-app links of the rendered markdown without reloading the page. */
  protected onContentClick(event: MouseEvent): void {
    const href = (event.target as HTMLElement).closest('a')?.getAttribute('href');
    if (href?.startsWith(HELP_BASE_ROUTE) && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
      event.preventDefault();
      void this.router.navigateByUrl(href);
    }
  }
}
