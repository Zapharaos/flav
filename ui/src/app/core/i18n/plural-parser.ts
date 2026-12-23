import { Injectable } from '@angular/core';
import { InterpolateFunction, InterpolationParameters, TranslateDefaultParser } from '@ngx-translate/core';

/**
 * Adds plurals to the translations: "{{ count }} recipe || {{ count }} recipes" shows the
 * first form or the second one depending on the `count` parameter and the language
 * (in French, 0 takes the singular).
 */
@Injectable()
export class PluralParser extends TranslateDefaultParser {
  override interpolate(
    expr: InterpolateFunction | string,
    params?: InterpolationParameters,
  ): string | undefined {
    if (typeof expr === 'string' && expr.includes('||')) {
      const [one, other] = expr.split('||');
      const count = Number((params as { count?: number } | undefined)?.count ?? 0);
      const rule = new Intl.PluralRules(document.documentElement.lang || 'fr').select(count);
      expr = (rule === 'one' ? one : other).trim();
    }
    return super.interpolate(expr, params);
  }
}
