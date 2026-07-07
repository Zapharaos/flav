import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';

import { RecipeCollectionsService, RecipesCollection } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';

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
    CardSkeletonComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './collections-list.component.html',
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
