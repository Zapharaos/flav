import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { ProgressSpinner } from 'primeng/progressspinner';

import { HandlersSharedRecipeResponse, RecipeSharingService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { canEdit } from '@shared/utils/permission';

@Component({
  selector: 'app-shared-recipe-detail',
  imports: [
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Textarea,
    ProgressSpinner,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (loading()) {
      <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
    } @else if (recipe(); as r) {
      <div class="flex flex-col gap-6">
        <a routerLink="/app/shared/recipes" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'shared.recipes.title' | translate }}
        </a>

        <header class="flex flex-wrap items-start justify-between gap-3">
          <div class="flex flex-col gap-2">
            <h1 class="text-2xl font-semibold tracking-tight m-0">{{ r.title }}</h1>
            @if (r.description) { <p class="text-surface-500 dark:text-surface-400 m-0">{{ r.description }}</p> }
            @if (r.permission; as p) {
              <span class="w-fit px-2 py-0.5 rounded-full text-xs bg-surface-100 dark:bg-surface-800 text-surface-500">
                {{ 'share.permission.' + p | translate }}
              </span>
            }
          </div>
          <div class="flex items-center gap-2">
            @if (editable()) {
              <p-button size="small" severity="secondary" icon="pi pi-pencil" [label]="'common.edit' | translate" (onClick)="openEdit()" />
            }
            <p-button size="small" icon="pi pi-copy" [label]="'shared.recipes.copy' | translate" [loading]="copying()" (onClick)="copy()" />
          </div>
        </header>

        <div class="flex flex-wrap gap-2 text-xs">
          @if (r.course) { <span class="px-2.5 py-1 rounded-full bg-primary-50 dark:bg-primary-500/10 text-primary-600 dark:text-primary-400">{{ 'vocab.course.' + r.course | translate }}</span> }
          @if (r.difficulty) { <span class="px-2.5 py-1 rounded-full bg-surface-100 dark:bg-surface-800">{{ 'vocab.difficulty.' + r.difficulty | translate }}</span> }
          @for (d of r.diets ?? []; track d) { <span class="px-2.5 py-1 rounded-full bg-green-50 dark:bg-green-500/10 text-green-600 dark:text-green-400">{{ 'vocab.diet.' + d | translate }}</span> }
          @if (r.totalTimeMinutes) { <span class="px-2.5 py-1 rounded-full bg-surface-100 dark:bg-surface-800"><i class="pi pi-clock text-[10px]"></i> {{ r.totalTimeMinutes }}'</span> }
        </div>

        <div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
          <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-5 flex flex-col gap-3">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.field.ingredients' | translate }}</h2>
            <ul class="flex flex-col gap-1.5 text-sm">
              @for (ing of r.ingredients ?? []; track ing.id) {
                <li class="flex gap-2"><span class="text-surface-400">·</span><span>@if (ing.quantity) { <strong>{{ ing.quantity }}</strong> } {{ ing.unit }} {{ ing.name }}</span></li>
              } @empty { <li class="text-surface-500">{{ 'recipes.emptyIngredients' | translate }}</li> }
            </ul>
          </section>
          <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-5 flex flex-col gap-3 lg:col-span-2">
            <h2 class="text-base font-semibold m-0">{{ 'recipes.field.steps' | translate }}</h2>
            <ol class="flex flex-col gap-3">
              @for (st of orderedSteps(); track st.id) {
                <li class="flex gap-3">
                  <span class="inline-flex items-center justify-center w-6 h-6 rounded-full bg-primary-500 text-white text-xs shrink-0">{{ $index + 1 }}</span>
                  <div class="flex flex-col gap-0.5">
                    @if (st.title) { <span class="text-sm font-medium">{{ st.title }}</span> }
                    <span class="text-sm text-surface-600 dark:text-surface-300">{{ st.instruction }}</span>
                  </div>
                </li>
              } @empty { <li class="text-surface-500 text-sm">{{ 'recipes.emptySteps' | translate }}</li> }
            </ol>
          </section>
        </div>

        @if (r.note) {
          <section class="rounded-xl border border-amber-200 dark:border-amber-500/30 bg-amber-50 dark:bg-amber-500/10 p-5">
            <h2 class="text-sm font-semibold m-0 mb-1">{{ 'recipes.field.note' | translate }}</h2>
            <p class="text-sm m-0">{{ r.note }}</p>
          </section>
        }
      </div>

      <p-dialog [visible]="editOpen()" (visibleChange)="editOpen.set($event)" [modal]="true" [style]="{ width: '32rem' }" [header]="'common.edit' | translate">
        <form [formGroup]="form" (ngSubmit)="saveEdit()" class="flex flex-col gap-4 pt-2">
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.title' | translate }}</label>
            <input pInputText formControlName="title" class="w-full" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'recipes.field.description' | translate }}</label>
            <textarea pTextarea formControlName="description" rows="3" class="w-full"></textarea>
          </div>
          <div class="flex justify-end gap-2 pt-2">
            <p-button type="button" size="small" severity="secondary" [text]="true" [label]="'common.cancel' | translate" (onClick)="editOpen.set(false)" />
            <p-button type="submit" size="small" [label]="'common.save' | translate" [loading]="saving()" [disabled]="saving() || form.invalid" />
          </div>
        </form>
      </p-dialog>
    }
  `,
})
export class SharedRecipeDetailComponent implements OnInit {
  private readonly api = inject(RecipeSharingService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly id = input.required<string>();

  protected readonly recipe = signal<HandlersSharedRecipeResponse | null>(null);
  protected readonly loading = signal(false);
  protected readonly copying = signal(false);
  protected readonly editOpen = signal(false);
  protected readonly saving = signal(false);

  protected readonly editable = computed(() => canEdit(this.recipe()?.permission));
  protected readonly orderedSteps = computed(() =>
    [...(this.recipe()?.steps ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  protected readonly form = new FormGroup({
    title: new FormControl('', { nonNullable: true }),
    description: new FormControl('', { nonNullable: true }),
  });

  ngOnInit(): void {
    this.load();
  }

  protected copy(): void {
    this.copying.set(true);
    this.api.copySharedRecipe(this.id()).subscribe({
      next: (r) => {
        this.copying.set(false);
        this.toast('shared.recipes.copied');
        void this.router.navigate(['/app/recipes', r.id]);
      },
      error: (err: ApiError) => {
        this.copying.set(false);
        this.error(err);
      },
    });
  }

  protected openEdit(): void {
    const r = this.recipe();
    this.form.reset({ title: r?.title ?? '', description: r?.description ?? '' });
    this.editOpen.set(true);
  }

  protected saveEdit(): void {
    if (this.saving()) {
      return;
    }
    this.saving.set(true);
    const { title, description } = this.form.getRawValue();
    this.api.patchSharedRecipe(this.id(), { title, description }).subscribe({
      next: () => {
        this.saving.set(false);
        this.editOpen.set(false);
        this.toast('recipes.updated');
        this.load();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  private load(): void {
    this.loading.set(true);
    this.api.getSharedRecipe(this.id()).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  private toast(key: string): void {
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant(key),
    });
  }
  private error(err: ApiError): void {
    this.messages.add({
      severity: 'error',
      summary: this.translate.instant('toast.error'),
      detail: apiErrorMessage(this.translate, err),
    });
  }
}
