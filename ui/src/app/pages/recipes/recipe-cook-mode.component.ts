import {
  ChangeDetectionStrategy,
  Component,
  HostListener,
  OnDestroy,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';

import { RecipesRecipeStep, RecipesService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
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
    <div role="dialog" aria-modal="true" [attr.aria-label]="'recipes.cookMode' | translate"
      class="fixed inset-0 z-[100] bg-surface-0 dark:bg-surface-950 overflow-y-auto">
      <div class="mx-auto max-w-5xl px-5 py-6 sm:px-8 sm:py-8">
        <header class="flex items-start justify-between gap-4 mb-8">
          <h1 class="text-2xl sm:text-3xl font-semibold tracking-tight m-0">{{ title() }}</h1>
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
                <div class="hidden lg:block aspect-[4/3] rounded-xl overflow-hidden border border-surface-200 dark:border-surface-800 bg-surface-50 dark:bg-surface-900">
                  <app-recipe-cover [recipe]="c" [alt]="title()" iconClass="text-4xl" />
                </div>
              }
              <div class="rounded-xl border border-surface-200 dark:border-surface-800 p-5">
                <h2 class="text-base font-semibold m-0 mb-3">
                  {{ 'recipes.field.ingredients' | translate }}
                </h2>
                <ul class="flex flex-col gap-2.5 text-base">
                  @for (line of ingredients(); track line.key) {
                    <li class="flex items-center gap-2.5 leading-snug">
                      <app-library-thumb kind="ingredient" [id]="line.ingredientId" size="2.25rem" />
                      <span>{{ line.text }}</span>
                    </li>
                  } @empty {
                    <li class="text-surface-500">{{ 'recipes.emptyIngredients' | translate }}</li>
                  }
                </ul>
              </div>
            </div>
          </aside>

          <!-- steps: large, spaced -->
          <div class="lg:col-span-2 flex flex-col gap-8">
            @for (st of steps(); track st.id; let i = $index) {
              <div class="flex gap-4 sm:gap-5">
                <button
                  type="button"
                  (click)="toggleDone(st.id)"
                  [attr.aria-pressed]="done().has(st.id!)"
                  [attr.aria-label]="'recipes.cookStepDone' | translate: { step: i + 1 }"
                  class="inline-flex items-center justify-center w-11 h-11 sm:w-12 sm:h-12 rounded-full text-lg sm:text-xl font-semibold shrink-0 transition-colors focus:outline-none focus-visible:ring-2 focus-visible:ring-primary-400 focus-visible:ring-offset-2"
                  [class]="done().has(st.id!) ? 'bg-surface-200 dark:bg-surface-700' : 'bg-primary-500 text-surface-950'">
                  @if (done().has(st.id!)) {
                    <i class="pi pi-check"></i>
                  } @else {
                    {{ i + 1 }}
                  }
                </button>
                <div class="flex flex-col items-start gap-1.5 pt-1 min-w-0">
                  <div class="flex flex-col gap-1.5 transition-opacity" [class.opacity-60]="done().has(st.id!)">
                    @if (st.title) {
                      <span class="text-lg sm:text-xl font-medium">{{ st.title }}</span>
                    }
                    <p class="text-lg sm:text-xl leading-relaxed text-surface-700 dark:text-surface-200 m-0">
                      {{ st.instruction }}
                    </p>
                  </div>
                  @if (st.durationMinutes) {
                    @let left = remaining(st.id);
                    <p-button
                      class="mt-1"
                      size="small"
                      [rounded]="true"
                      [outlined]="left !== 0"
                      [severity]="left === null ? 'secondary' : 'primary'"
                      [icon]="left === null ? 'pi pi-stopwatch' : left === 0 ? 'pi pi-bell' : 'pi pi-times'"
                      styleClass="tabular-nums"
                      [label]="
                        left === null
                          ? ('recipes.timerStart' | translate: { minutes: st.durationMinutes })
                          : left === 0
                            ? ('recipes.timerDone' | translate)
                            : clock(left)
                      "
                      [ariaLabel]="left ? ('recipes.timerStop' | translate: { left: clock(left) }) : undefined"
                      (onClick)="toggleTimer(st)" />
                  }
                </div>
              </div>
            } @empty {
              <p class="text-surface-500">{{ 'recipes.emptySteps' | translate }}</p>
            }
            <div class="flex justify-end pt-4 border-t border-surface-200 dark:border-surface-800">
              <p-button
                icon="pi pi-check"
                [label]="'recipes.cookedIt' | translate"
                [loading]="saving()"
                (onClick)="markCooked()" />
            </div>
          </div>
        </div>
      </div>
    </div>
  `,
})
export class RecipeCookModeComponent implements OnDestroy {
  private readonly recipesApi = inject(RecipesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly recipeId = input.required<string>();
  readonly title = input('');
  readonly steps = input<RecipesRecipeStep[]>([]);
  readonly ingredients = input<CookIngredientLine[]>([]);
  readonly cover = input<RecipeCoverData | null>(null);

  readonly close = output<void>();

  private wakeLock: WakeLockSentinel | null = null;
  protected readonly hasWakeLock = signal(typeof navigator !== 'undefined' && 'wakeLock' in navigator);

  // shortcut: ticked steps and timers are lost when the view closes, store them if people leave it mid-recipe.
  /** Ids of the steps ticked off. */
  protected readonly done = signal<ReadonlySet<string>>(new Set());
  /** End time (epoch ms) of each started timer, by step id. */
  private readonly timers = signal<ReadonlyMap<string, number>>(new Map());
  private readonly now = signal(Date.now());
  private ticker: ReturnType<typeof setInterval> | undefined;
  private readonly rung = new Set<string>();
  private audio: AudioContext | null = null;
  protected readonly saving = signal(false);

  constructor() {
    this.requestWakeLock();
  }

  protected toggleDone(id: string | undefined): void {
    if (!id) {
      return;
    }
    const next = new Set(this.done());
    if (!next.delete(id)) {
      next.add(id);
    }
    this.done.set(next);
  }

  /** Seconds left on a step's timer: null when not started, 0 when it is over. */
  protected remaining(id: string | undefined): number | null {
    const end = this.timers().get(id ?? '');
    return end === undefined ? null : Math.max(0, Math.ceil((end - this.now()) / 1000));
  }

  protected clock(seconds: number): string {
    const pad = (n: number) => String(n).padStart(2, '0');
    const h = Math.floor(seconds / 3600);
    const rest = `${pad(Math.floor(seconds / 60) % 60)}:${pad(seconds % 60)}`;
    return h ? `${h}:${rest}` : rest;
  }

  /** Start the timer of a step, or clear it when it runs or is over. */
  protected toggleTimer(step: RecipesRecipeStep): void {
    if (!step.id || !step.durationMinutes) {
      return;
    }
    // Browsers only allow sound from a context created or resumed by a click.
    this.audio ??= typeof AudioContext === 'undefined' ? null : new AudioContext();
    void this.audio?.resume();
    const next = new Map(this.timers());
    this.now.set(Date.now());
    if (!next.delete(step.id)) {
      next.set(step.id, Date.now() + step.durationMinutes * 60_000);
    }
    this.rung.delete(step.id);
    this.timers.set(next);
    clearInterval(this.ticker);
    this.ticker = next.size ? setInterval(() => this.tick(), 500) : undefined;
  }

  private tick(): void {
    this.now.set(Date.now());
    for (const [id, end] of this.timers()) {
      if (end <= this.now() && !this.rung.has(id)) {
        this.rung.add(id);
        this.beep();
      }
    }
  }

  /** Three short beeps. */
  private beep(): void {
    const audio = this.audio;
    if (!audio) {
      return;
    }
    for (const delay of [0, 0.4, 0.8]) {
      const tone = audio.createOscillator();
      const volume = audio.createGain();
      tone.frequency.value = 880;
      volume.gain.value = 0.3;
      tone.connect(volume).connect(audio.destination);
      tone.start(audio.currentTime + delay);
      tone.stop(audio.currentTime + delay + 0.2);
    }
  }

  /** Record that the recipe was cooked today, then leave. */
  protected markCooked(): void {
    this.saving.set(true);
    this.recipesApi.markRecipeCooked(this.recipeId()).subscribe({
      next: () => {
        this.saving.set(false);
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('recipes.cookedSaved'),
        });
        this.close.emit();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.messages.add({
          severity: 'error',
          summary: this.translate.instant('toast.error'),
          detail: apiErrorMessage(this.translate, err),
        });
      },
    });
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
    clearInterval(this.ticker);
    void this.audio?.close();
    void this.wakeLock?.release().catch(() => undefined);
    this.wakeLock = null;
  }
}
