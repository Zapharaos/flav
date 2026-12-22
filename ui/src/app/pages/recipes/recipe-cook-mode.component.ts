import {
  ChangeDetectionStrategy,
  Component,
  HostListener,
  OnDestroy,
  computed,
  input,
  output,
  signal,
} from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';

import { RecipesRecipeStep } from '@core/api';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { RecipeCoverComponent, RecipeCoverData } from './recipe-cover.component';

/** A single ingredient line, pre-scaled to the selected servings by the parent. */
export interface CookIngredientLine {
  key: string;
  text: string;
  ingredientId?: string;
}

/**
 * Full-screen, distraction-free cooking view: large, spaced-out steps with the
 * ingredient list always at hand. Keeps the screen awake via the Wake Lock API
 * while active and closes on Escape.
 */
@Component({
  selector: 'app-recipe-cook-mode',
  imports: [TranslatePipe, ButtonModule, LibraryThumbComponent, RecipeCoverComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="fixed inset-0 z-[100] bg-surface-0 dark:bg-surface-950 overflow-y-auto">
      <div class="mx-auto max-w-5xl px-5 py-6 sm:px-8 sm:py-8">
        <header class="flex items-start justify-between gap-4 mb-8">
          <div class="flex flex-col gap-1">
            <span class="text-xs uppercase tracking-wide text-primary-500 font-semibold">
              {{ 'recipes.cookMode' | translate }}
            </span>
            <h1 class="text-2xl sm:text-3xl font-semibold tracking-tight m-0">{{ title() }}</h1>
          </div>
          <p-button
            severity="secondary"
            icon="pi pi-times"
            [label]="'common.close' | translate"
            (onClick)="close.emit()" />
        </header>

        <div class="grid grid-cols-1 lg:grid-cols-3 gap-8">
          <!-- ingredients: sticky reference -->
          <aside class="lg:col-span-1">
            <div class="lg:sticky lg:top-6 flex flex-col gap-4">
              @if (cover(); as c) {
                <div class="aspect-[4/3] rounded-xl overflow-hidden border border-surface-200 dark:border-surface-800 bg-surface-50 dark:bg-surface-900">
                  <app-recipe-cover [recipe]="c" [alt]="title()" iconClass="text-4xl" />
                </div>
              }
              <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-5">
                <h2 class="text-sm font-semibold uppercase tracking-wide text-surface-500 m-0 mb-3">
                  {{ 'recipes.field.ingredients' | translate }}
                </h2>
                <ul class="flex flex-col gap-2.5 text-base">
                  @for (line of ingredients(); track line.key) {
                    <li class="flex items-center gap-2.5 leading-snug">
                      <app-library-thumb kind="ingredient" [id]="line.ingredientId" size="2.25rem" />
                      <span>{{ line.text }}</span>
                    </li>
                  } @empty {
                    <li class="text-surface-400">{{ 'recipes.emptyIngredients' | translate }}</li>
                  }
                </ul>
              </div>
            </div>
          </aside>

          <!-- steps: large, spaced -->
          <div class="lg:col-span-2 flex flex-col gap-8">
            @for (st of steps(); track st.id; let i = $index) {
              <div class="flex gap-4 sm:gap-5">
                <span
                  class="inline-flex items-center justify-center w-10 h-10 sm:w-12 sm:h-12 rounded-full bg-primary-500 text-white text-lg sm:text-xl font-semibold shrink-0">
                  {{ i + 1 }}
                </span>
                <div class="flex flex-col gap-1.5 pt-1">
                  @if (st.title) {
                    <span class="text-lg sm:text-xl font-medium">{{ st.title }}</span>
                  }
                  <p class="text-lg sm:text-xl leading-relaxed text-surface-700 dark:text-surface-200 m-0">
                    {{ st.instruction }}
                  </p>
                  @if (st.durationMinutes) {
                    <span class="text-sm text-surface-400 mt-0.5">
                      <i class="pi pi-clock text-xs"></i> {{ st.durationMinutes }} {{ 'recipes.field.min' | translate }}
                    </span>
                  }
                </div>
              </div>
            } @empty {
              <p class="text-surface-400">{{ 'recipes.emptySteps' | translate }}</p>
            }
          </div>
        </div>
      </div>
    </div>
  `,
})
export class RecipeCookModeComponent implements OnDestroy {
  readonly title = input('');
  readonly steps = input<RecipesRecipeStep[]>([]);
  readonly ingredients = input<CookIngredientLine[]>([]);
  readonly cover = input<RecipeCoverData | null>(null);

  readonly close = output<void>();

  private wakeLock: WakeLockSentinel | null = null;
  protected readonly hasWakeLock = signal(typeof navigator !== 'undefined' && 'wakeLock' in navigator);

  constructor() {
    this.requestWakeLock();
  }

  @HostListener('document:keydown.escape')
  protected onEscape(): void {
    this.close.emit();
  }

  /** Re-acquire the lock when the tab becomes visible again (locks drop on hide). */
  @HostListener('document:visibilitychange')
  protected onVisibilityChange(): void {
    if (document.visibilityState === 'visible' && !this.wakeLock) {
      this.requestWakeLock();
    }
  }

  private requestWakeLock(): void {
    if (!this.hasWakeLock()) {
      return;
    }
    // Wake Lock is best-effort: unsupported browsers or a denied request must not break cook mode.
    navigator.wakeLock
      .request('screen')
      .then((lock) => {
        this.wakeLock = lock;
        lock.addEventListener('release', () => (this.wakeLock = null));
      })
      .catch(() => {
        this.wakeLock = null;
      });
  }

  ngOnDestroy(): void {
    void this.wakeLock?.release().catch(() => undefined);
    this.wakeLock = null;
  }
}
