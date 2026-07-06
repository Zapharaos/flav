import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { ProgressSpinner } from 'primeng/progressspinner';

import { RecipeCollectionsService, RecipesCollection } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';

@Component({
  selector: 'app-collections-list',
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
    <div class="flex flex-col gap-6">
      <header class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-col gap-1">
          <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'collections.title' | translate }}</h1>
          <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'collections.subtitle' | translate }}</p>
        </div>
        <div class="flex items-center gap-2">
          <a routerLink="/app/shared/collections" class="inline-flex items-center gap-1.5 h-9 px-3 rounded-md text-sm text-surface-500 hover:text-primary-500 border border-surface-200 dark:border-surface-800">
            <i class="pi pi-users text-xs"></i>{{ 'shared.collections.title' | translate }}
          </a>
          <p-button icon="pi pi-plus" [label]="'collections.create' | translate" (onClick)="openCreate()" />
        </div>
      </header>

      @if (loading()) {
        <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
      } @else if (collections().length === 0) {
        <div class="rounded-xl border border-dashed border-surface-300 dark:border-surface-700 py-16 text-center text-surface-500">{{ 'collections.empty' | translate }}</div>
      } @else {
        <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          @for (c of collections(); track c.id) {
            <button type="button" (click)="open(c)" class="flex flex-col text-left gap-2 rounded-xl border border-surface-200 dark:border-surface-800 p-5 hover:border-primary-300 dark:hover:border-primary-500/40 transition-colors">
              <div class="flex items-center gap-2">
                <i class="pi pi-folder text-primary-500"></i>
                <h3 class="text-sm font-semibold m-0">{{ c.name }}</h3>
              </div>
              @if (c.description) { <p class="text-xs text-surface-500 m-0 line-clamp-2">{{ c.description }}</p> }
              <span class="text-xs text-surface-400 mt-auto">{{ 'collections.recipeCount' | translate: { count: c.recipeCount ?? 0 } }}</span>
            </button>
          }
        </div>
      }
    </div>

    <p-dialog [visible]="dialogOpen()" (visibleChange)="dialogOpen.set($event)" [modal]="true" [style]="{ width: '28rem' }" [header]="'collections.create' | translate">
      <form [formGroup]="form" (ngSubmit)="submit()" class="flex flex-col gap-4 pt-2">
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'collections.name' | translate }}</label>
          <input pInputText formControlName="name" class="w-full" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'collections.description' | translate }}</label>
          <textarea pTextarea formControlName="description" rows="2" class="w-full"></textarea>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <p-button type="button" size="small" severity="secondary" [text]="true" [label]="'common.cancel' | translate" (onClick)="dialogOpen.set(false)" />
          <p-button type="submit" size="small" [label]="'common.save' | translate" [loading]="saving()" [disabled]="saving() || form.invalid" />
        </div>
      </form>
    </p-dialog>
  `,
})
export class CollectionsListComponent implements OnInit {
  private readonly api = inject(RecipeCollectionsService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  protected readonly collections = signal<RecipesCollection[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  ngOnInit(): void {
    this.load();
  }

  protected openCreate(): void {
    this.form.reset({ name: '', description: '' });
    this.dialogOpen.set(true);
  }

  protected open(c: RecipesCollection): void {
    if (c.id) {
      void this.router.navigate(['/app/collections', c.id]);
    }
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description } = this.form.getRawValue();
    this.api.createCollection({ name, description: description || undefined }).subscribe({
      next: () => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        this.toast('collections.created');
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
    this.api.listCollections().subscribe({
      next: (c) => {
        this.collections.set(c);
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
