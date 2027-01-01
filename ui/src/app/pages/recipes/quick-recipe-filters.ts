import { TranslateService } from '@ngx-translate/core';

import { QuickFilter } from '@shared/components/quick-filters/quick-filters.component';
import { VocabService } from '@shared/vocab/vocab.service';

/** The filters behind the chips of a recipe list. */
export interface QuickRecipeQuery {
  maxTotalTime: number | null;
  diet: string[];
  course: string[];
}

const MINUTES = [15, 30];
/** One at a time: the API wants every diet asked for, and no recipe is both meat and vegetarian. */
const KINDS = ['meat', 'fish', 'vegetarian'];

/**
 * What decides a daily meal comes first: the time, then meat, fish or vegetarian. The courses
 * follow, without "main": most recipes are one, so it would hardly narrow the list.
 */
export function quickRecipeFilters(
  query: QuickRecipeQuery,
  vocab: VocabService,
  translate: TranslateService,
): QuickFilter[] {
  return [
    ...MINUTES.map((minutes) => ({
      key: 'time:' + minutes,
      label: translate.instant('recipes.quick.fast', { minutes }),
      active: query.maxTotalTime === minutes,
    })),
    ...KINDS.map((kind) => ({
      key: 'diet:' + kind,
      label: vocab.label('vocab.diet.', kind),
      active: query.diet.includes(kind),
    })),
    ...vocab
      .courseOptions()
      .filter((o) => o.value !== 'main')
      .map((o) => ({ key: 'course:' + o.value, label: o.label, active: query.course.includes(o.value) })),
  ];
}

export function toggleQuickRecipeFilter(query: QuickRecipeQuery, key: string): QuickRecipeQuery {
  const [filter, value] = key.split(':');
  switch (filter) {
    case 'time':
      return { ...query, maxTotalTime: query.maxTotalTime === +value ? null : +value };
    case 'diet': {
      const others = query.diet.filter((d) => !KINDS.includes(d));
      return { ...query, diet: query.diet.includes(value) ? others : [...others, value] };
    }
    default:
      return {
        ...query,
        course: query.course.includes(value)
          ? query.course.filter((c) => c !== value)
          : [...query.course, value],
      };
  }
}
