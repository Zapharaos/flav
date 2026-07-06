import { computed, inject, Injectable, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';

import {
  COURSES,
  DIETS,
  DIFFICULTIES,
  PRICE_LEVELS,
  SCORES,
  STATUSES,
} from './vocab';

export interface VocabOption {
  label: string;
  value: string;
}

/**
 * Builds translated `{ label, value }` option arrays for the controlled
 * vocabularies. Options rebuild reactively when the UI language changes so
 * PrimeNG selects stay localized.
 */
@Injectable({ providedIn: 'root' })
export class VocabService {
  private readonly translate = inject(TranslateService);
  private readonly lang = signal(this.translate.currentLang ?? this.translate.getDefaultLang());

  constructor() {
    this.translate.onLangChange.subscribe((e) => this.lang.set(e.lang));
  }

  private options(prefix: string, values: readonly string[]): VocabOption[] {
    this.lang(); // establish reactive dependency on the active language
    return values.map((value) => ({ label: this.translate.instant(prefix + value), value }));
  }

  readonly permissionOptions = computed(() => this.options('share.permission.', ['read', 'edit']));
  readonly statusOptions = computed(() => this.options('vocab.status.', STATUSES));
  readonly difficultyOptions = computed(() => this.options('vocab.difficulty.', DIFFICULTIES));
  readonly priceLevelOptions = computed(() => this.options('vocab.priceLevel.', PRICE_LEVELS));
  readonly courseOptions = computed(() => this.options('vocab.course.', COURSES));
  readonly dietOptions = computed(() => this.options('vocab.diet.', DIETS));
  readonly scoreOptions = computed(() => this.options('vocab.score.', SCORES));

  /** Course options including an explicit "unset" entry (empty string value). */
  readonly courseOptionsWithEmpty = computed<VocabOption[]>(() => [
    { label: this.translate.instant('vocab.course.none'), value: '' },
    ...this.courseOptions(),
  ]);

  /** Resolve a single label, e.g. label('vocab.course.', 'main'). */
  label(prefix: string, value: string | undefined | null): string {
    if (!value) {
      return '';
    }
    return this.translate.instant(prefix + value);
  }
}
