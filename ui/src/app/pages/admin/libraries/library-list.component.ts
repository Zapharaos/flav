import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { ToggleSwitch } from 'primeng/toggleswitch';
import { TableModule } from 'primeng/table';
import { Paginator, PaginatorState } from 'primeng/paginator';
import { Skeleton } from 'primeng/skeleton';

import { RecipesLibraryStat } from '@core/api';
import { LibraryAdminService, LibraryKind } from '@core/admin';
import { ApiError } from '@core/auth';
import { LanguageService } from '@core/i18n/language.service';
import { apiErrorMessage } from '@core/i18n/error-message';
import { TranslateService } from '@ngx-translate/core';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';

const PAGE_SIZE = 25;

@Component({
  selector: 'app-admin-library-list',
  imports: [
    DatePipe,
    FormsModule,
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Select,
    ToggleSwitch,
    TableModule,
    Paginator,
    Skeleton,
    LibraryThumbComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './library-list.component.html',
})
export class LibraryListComponent {
  protected readonly language = inject(LanguageService);
  private readonly api = inject(LibraryAdminService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  /** Bound from route data ({ kind: 'ingredients' | 'utensils' }). */
  readonly kind = input.required<LibraryKind>();

  protected readonly pageSize = PAGE_SIZE;
  protected readonly items = signal<RecipesLibraryStat[]>([]);
  protected readonly total = signal(0);
  protected readonly count = signal(0);
  protected readonly offset = signal(0);
  protected readonly loading = signal(false);
  protected readonly search = new FormControl('', { nonNullable: true });
  protected unusedOnly = false;
  protected sort = 'name:asc';

  protected readonly createOpen = signal(false);
  protected readonly saving = signal(false);
  protected newName = '';
  /** Optional image to attach to the entry being created. */
  protected newImageFile: File | null = null;
  protected readonly newImageName = signal<string | null>(null);

  protected readonly sortOptions = computed(() => [
    { value: 'name:asc', label: this.translate.instant('admin.library.sort.nameAsc') },
    { value: 'usage:desc', label: this.translate.instant('admin.library.sort.usageDesc') },
    { value: 'created:desc', label: this.translate.instant('admin.library.sort.recent') },
  ]);

  /** Singular kind expected by the library thumbnail component. */
  protected readonly thumbKind = computed<'ingredient' | 'utensil'>(() =>
    this.kind() === 'utensils' ? 'utensil' : 'ingredient',
  );

  constructor() {
    // React to kind changes (route reuse between ingredients/utensils tabs).
    effect(() => {
      this.kind();
      this.offset.set(0);
      this.load();
      this.api.count(this.kind()).subscribe((c) => this.count.set(c));
    });
    this.search.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.reload());
  }

  protected reload(): void {
    this.offset.set(0);
    this.load();
  }

  protected onPage(e: PaginatorState): void {
    this.offset.set(e.first ?? 0);
    this.load();
  }

  protected openCreate(): void {
    this.newName = '';
    this.newImageFile = null;
    this.newImageName.set(null);
    this.createOpen.set(true);
  }

  protected onImageSelected(event: Event): void {
    const file = (event.target as HTMLInputElement).files?.[0] ?? null;
    this.newImageFile = file;
    this.newImageName.set(file?.name ?? null);
  }

  protected submitCreate(): void {
    const name = this.newName.trim();
    if (!name || this.saving()) {
      return;
    }
    this.saving.set(true);
    this.api.create(this.kind(), name).subscribe({
      next: (created) => {
        const id = created?.id;
        const file = this.newImageFile;
        if (file && id) {
          // Attach the chosen image, then finish (best-effort — the entry exists either way).
          this.api.uploadImage(this.kind(), id, file).subscribe({
            next: () => this.finishCreate(),
            error: () => this.finishCreate(),
          });
        } else {
          this.finishCreate();
        }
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

  private finishCreate(): void {
    this.saving.set(false);
    this.createOpen.set(false);
    this.messages.add({
      severity: 'success',
      summary: this.translate.instant('toast.success'),
      detail: this.translate.instant('admin.library.created'),
    });
    this.reload();
    this.api.count(this.kind()).subscribe((c) => this.count.set(c));
  }

  protected open(row: RecipesLibraryStat): void {
    if (row.id) {
      void this.router.navigate(['/admin', this.kind(), row.id]);
    }
  }

  private load(): void {
    const [sortBy, sortDir] = this.sort.split(':');
    this.loading.set(true);
    this.api
      .list(this.kind(), {
        q: this.search.value.trim() || undefined,
        unusedOnly: this.unusedOnly || undefined,
        sortBy,
        sortDir,
        limit: this.pageSize,
        offset: this.offset(),
      })
      .subscribe({
        next: (res) => {
          this.items.set(res.items ?? []);
          this.total.set(res.total ?? 0);
          this.loading.set(false);
        },
        error: () => this.loading.set(false),
      });
  }
}
