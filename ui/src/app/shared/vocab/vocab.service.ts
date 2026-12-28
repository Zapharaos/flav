import { computed, effect, inject, Injectable, signal } from '@angular/core';
import { TranslateService } from '@ngx-translate/core';

import { RecipesService, RecipesVocabulary } from '@core/api';
import { AuthService } from '@core/auth';

import {
  COURSES,
  DIETS,
  DIFFICULTIES,
  PRICE_LEVELS,
  SCORES,
  STATUSES,
  UNITS,
} from './vocab';

export interface VocabOption {
  label: string;
  value: string;
}

/**
 * Builds translated `{ label, value }` option arrays for the controlled
 * vocabularies. The list of codes comes from the backend vocabulary endpoint
 * (single source of truth), fetched once and cached; the hardcoded constants in
 * `vocab.ts` act as a resilient fallback until (or if) that fetch resolves.
 * Options rebuild reactively when the UI language or the server vocabulary
 * changes so PrimeNG selects stay localized and in sync.
 */
@Injectable({ providedIn: 'root' })
export class VocabService {
  private readonly translate = inject(TranslateService);
  private readonly recipesApi = inject(RecipesService);
  private readonly auth = inject(AuthService);

  private readonly lang = signal(this.translate.getCurrentLang() ?? this.translate.getFallbackLang() ?? 'fr');
  /** Server-provided vocabulary, or null before it has loaded. */
  private readonly vocabulary = signal<RecipesVocabulary | null>(null);
  private loading = false;

  constructor() {
    this.translate.onLangChange.subscribe((e) => this.lang.set(e.lang));
    // The vocabulary endpoint is authenticated: load it once the user is signed
    // in, and drop it on logout so a later session re-fetches fresh values.
    effect(() => {
      if (this.auth.isAuthenticated()) {
        this.loadVocabulary();
      } else {
        this.vocabulary.set(null);
        this.loading = false;
      }
    });
  }

  /** Fetch the server vocabulary once; safe to call repeatedly. */
  loadVocabulary(): void {
    if (this.loading || this.vocabulary()) {
      return;
    }
    this.loading = true;
    this.recipesApi.getRecipeVocabulary().subscribe({
      next: (v) => this.vocabulary.set(v),
      error: () => {
        // Keep using the fallback constants and allow a later retry.
        this.loading = false;
      },
    });
  }

  /** Server list for a vocabulary, falling back to the mirrored constant. */
  private codes(
    pick: (v: RecipesVocabulary) => string[] | undefined,
    fallback: readonly string[],
  ): readonly string[] {
    const server = this.vocabulary();
    const list = server ? pick(server) : undefined;
    return list && list.length ? list : fallback;
  }

  private options(prefix: string, values: readonly string[]): VocabOption[] {
    this.lang(); // establish reactive dependency on the active language
    return values.map((value) => {
      const key = prefix + value;
      const label = this.translate.instant(key);
      // Fall back to the raw code for values without a translation (e.g. a
      // server code the front's i18n does not know yet) instead of the key.
      return { label: label === key ? value : label, value };
    });
  }

  readonly permissionOptions = computed(() => this.options('share.permission.', ['read', 'edit']));
  /** Sharing supervision filter options; value null = no filter (everything). */
  readonly sharingOptions = computed<{ label: string; value: 'private' | 'shared' | null }[]>(() => {
    this.lang();
    return [
      { label: this.translate.instant('sharing.filter.all'), value: null },
      { label: this.translate.instant('sharing.filter.private'), value: 'private' },
      { label: this.translate.instant('sharing.filter.shared'), value: 'shared' },
    ];
  });
  readonly statusOptions = computed(() =>
    this.options('vocab.status.', this.codes((v) => v.statuses, STATUSES)),
  );
  readonly difficultyOptions = computed(() =>
    this.options('vocab.difficulty.', this.codes((v) => v.difficulties, DIFFICULTIES)),
  );
  readonly priceLevelOptions = computed(() =>
    this.options('vocab.priceLevel.', this.codes((v) => v.priceLevels, PRICE_LEVELS)),
  );
  readonly courseOptions = computed(() =>
    this.options('vocab.course.', this.codes((v) => v.courses, COURSES)),
  );
  readonly dietOptions = computed(() =>
    this.options('vocab.diet.', this.codes((v) => v.diets, DIETS)),
  );
  readonly scoreOptions = computed(() =>
    this.options('vocab.score.', this.codes((v) => v.scores, SCORES)),
  );

  /**
   * Ingredient unit options for the (filterable) unit select: value = neutral
   * code, label = translation. Leads with an explicit "no unit" entry (empty
   * value) since counted ingredients (e.g. "3 eggs") carry no unit.
   */
  readonly unitOptions = computed<VocabOption[]>(() => [
    { label: this.translate.instant('vocab.unit.none'), value: '' },
    ...this.options('vocab.unit.', this.codes((v) => v.units, UNITS)),
  ]);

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

  /**
   * Translate a measurement unit code to its display label. The unit field is
   * free-form, so any value outside the mirrored {@link UNITS} list (imports,
   * legacy data, custom units) falls back to the raw code rather than leaking
   * the missing translation key. An empty unit maps to an empty string.
   */
  unitLabel(code: string | undefined | null): string {
    if (!code) {
      return '';
    }
    const key = 'vocab.unit.' + code;
    const label = this.translate.instant(key);
    return label === key ? code : label;
  }
}
