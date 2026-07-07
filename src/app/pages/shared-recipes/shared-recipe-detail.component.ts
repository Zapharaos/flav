import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import { HandlersSharedRecipeResponse, RecipeSharingService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { canEdit } from '@shared/utils/permission';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeDetailSkeletonComponent } from '../recipes/recipe-detail-skeleton.component';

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
    RecipeDetailSkeletonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './shared-recipe-detail.component.html',
})
export class SharedRecipeDetailComponent implements OnInit {
  private readonly api = inject(RecipeSharingService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  protected readonly vocab = inject(VocabService);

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
