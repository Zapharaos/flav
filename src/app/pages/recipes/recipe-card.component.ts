import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { TranslatePipe } from '@ngx-translate/core';
import { Observable } from 'rxjs';

import { RecipesRecipeImage, RecipesService } from '@core/api';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { VocabService } from '@shared/vocab/vocab.service';

/** Minimal fields the card renders — satisfied by both owned and shared recipes. */
export interface RecipeCardData {
  id?: string;
  title?: string;
  status?: string;
  course?: string;
  difficulty?: string;
  totalTimeMinutes?: number;
  images?: RecipesRecipeImage[];
}

/** Grid card for a recipe: cover image, title, course/difficulty and time. */
@Component({
  selector: 'app-recipe-card',
  imports: [TranslatePipe, AuthImageComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button
      type="button"
      (click)="open.emit()"
      class="group flex flex-col text-left rounded-xl border border-surface-200 dark:border-surface-800 overflow-hidden bg-surface-0 dark:bg-surface-900/40 hover:border-primary-300 dark:hover:border-primary-500/40 transition-colors">
      <div class="aspect-[4/3] w-full bg-surface-100 dark:bg-surface-800">
        @if (coverLoader(); as loader) {
          <app-auth-image [load]="loader" [alt]="recipe().title ?? ''" />
        } @else {
          <div class="w-full h-full flex items-center justify-center text-surface-300 dark:text-surface-600">
            <i class="pi pi-image text-3xl"></i>
          </div>
        }
      </div>
      <div class="flex flex-col gap-2 p-4">
        <div class="flex items-start justify-between gap-2">
          <h3 class="text-sm font-semibold m-0 line-clamp-2">{{ recipe().title }}</h3>
          @if (recipe().status; as st) {
            <span class="shrink-0 px-2 py-0.5 rounded-full text-[10px] font-medium bg-surface-100 dark:bg-surface-800 text-surface-500">
              {{ 'vocab.status.' + st | translate }}
            </span>
          }
        </div>
        <div class="flex flex-wrap items-center gap-1.5 text-xs text-surface-500">
          @if (recipe().course) {
            <span class="px-2 py-0.5 rounded-full bg-primary-50 dark:bg-primary-500/10 text-primary-600 dark:text-primary-400">
              {{ 'vocab.course.' + recipe().course | translate }}
            </span>
          }
          @if (recipe().difficulty) {
            <span>{{ 'vocab.difficulty.' + recipe().difficulty | translate }}</span>
          }
          @if (recipe().totalTimeMinutes) {
            <span class="inline-flex items-center gap-1">
              <i class="pi pi-clock text-[10px]"></i>{{ recipe().totalTimeMinutes }}'
            </span>
          }
        </div>
      </div>
    </button>
  `,
})
export class RecipeCardComponent {
  private readonly recipesApi = inject(RecipesService);
  protected readonly vocab = inject(VocabService);

  readonly recipe = input.required<RecipeCardData>();
  readonly open = output<void>();

  protected readonly coverLoader = computed<(() => Observable<Blob>) | null>(() => {
    const r = this.recipe();
    const images = r.images ?? [];
    if (!r.id || images.length === 0) {
      return null;
    }
    const cover: RecipesRecipeImage = images.find((i) => i.role === 'cover') ?? images[0];
    if (!cover.id) {
      return null;
    }
    const recipeId = r.id;
    const imageId = cover.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
  });
}
