import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import { MealPlansService, PlanningMealPlan } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { LanguageService } from '@core/i18n/language.service';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';

@Component({
  selector: 'app-meal-plans-list',
  imports: [ReactiveFormsModule, RouterLink, TranslatePipe, ButtonModule, Dialog, InputText, Textarea, CardSkeletonComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './meal-plans-list.component.html',
})
export class MealPlansListComponent implements OnInit {
  private readonly api = inject(MealPlansService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly language = inject(LanguageService);

  protected readonly plans = signal<PlanningMealPlan[]>([]);
  protected readonly loading = signal(false);
  protected readonly saving = signal(false);
  protected readonly dialogOpen = signal(false);
  /** Active vs archived tab; archived plans are a disjoint set fetched with ?archived=true. */
  protected readonly archived = signal(false);

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
  });

  ngOnInit(): void {
    this.load();
  }

  protected openCreate(): void {
    this.form.reset({ name: this.defaultName(), description: '' });
    this.dialogOpen.set(true);
  }

  /** Locale-aware default like "Plan de repas du 7 juillet 2026". */
  private defaultName(): string {
    const date = new Date().toLocaleDateString(this.language.current(), {
      day: 'numeric',
      month: 'long',
      year: 'numeric',
    });
    return this.translate.instant('mealPlans.defaultName', { date });
  }

  protected open(p: PlanningMealPlan): void {
    if (p.id) {
      void this.router.navigate(['/app/meal-plans', p.id]);
    }
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    const { name, description } = this.form.getRawValue();
    this.api.createMealPlan({ name, description: description || undefined }).subscribe({
      next: (p) => {
        this.saving.set(false);
        this.dialogOpen.set(false);
        void this.router.navigate(['/app/meal-plans', p.id]);
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected onTabChange(archived: boolean): void {
    this.archived.set(archived);
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.api.listMealPlans(this.archived()).subscribe({
      next: (p) => {
        this.plans.set(p);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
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
