import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Textarea } from 'primeng/textarea';
import { ToggleSwitch } from 'primeng/toggleswitch';

import { RecipeCollectionsService, RecipesCollection } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { CardSkeletonComponent } from '@shared/components/card-skeleton/card-skeleton.component';
import { SourceBadgeComponent } from '@shared/components/source-badge/source-badge.component';
import { SourceFilterComponent, SourceFilterValue } from '@shared/components/source-filter/source-filter.component';

@Component({
  selector: 'app-collections-list',
  imports: [
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Textarea,
    ToggleSwitch,
    CardSkeletonComponent,
    SourceBadgeComponent,
    SourceFilterComponent,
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
  /** Origin filter (client-side): empty = all; the endpoint returns mine + family + shared unified. */
  protected readonly sourceFilter = signal<SourceFilterValue[]>([]);
  /** Free-text search, sent to the server (GET /collections?q=). */
  protected readonly search = new FormControl('', { nonNullable: true });

  /** Collections matching the active origin filter ('mine' covers items with no explicit source). */
  protected readonly visibleCollections = computed(() => {
    const f = this.sourceFilter();
    const list = this.collections();
    return f.length === 0
      ? list
      : list.filter((c) => f.includes((c.source || 'mine') as SourceFilterValue));
  });

  /** True when any fetched collection comes from family/shared — gates the origin filter UI. */
  protected readonly hasSharedCollections = computed(() =>
    this.collections().some((c) => c.source === 'family' || c.source === 'shared'),
  );

  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    description: new FormControl('', { nonNullable: true }),
    familyPrivate: new FormControl(false, { nonNullable: true }),
  });

  ngOnInit(): void {
    this.load();
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.load());
  }

  protected openCreate(): void {
    this.form.reset({ name: '', description: '', familyPrivate: false });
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
    const { name, description, familyPrivate } = this.form.getRawValue();
    this.api.createCollection({ name, description: description || undefined, familyPrivate }).subscribe({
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
    this.api.listCollections(undefined, this.search.value.trim() || undefined).subscribe({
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
