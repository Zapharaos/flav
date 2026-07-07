import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { debounceTime, distinctUntilChanged } from 'rxjs/operators';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { ProgressSpinner } from 'primeng/progressspinner';
import { Tag } from 'primeng/tag';
import { TooltipModule } from 'primeng/tooltip';

import { RecipesLibraryStat } from '@core/api';
import { LibraryAdminService, LibraryImage, LibraryKind } from '@core/admin';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';

@Component({
  selector: 'app-admin-library-detail',
  imports: [
    DatePipe,
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    ProgressSpinner,
    Tag,
    TooltipModule,
    AuthImageComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './library-detail.component.html',
})
export class LibraryDetailComponent implements OnInit {
  private readonly api = inject(LibraryAdminService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly kind = input.required<LibraryKind>();
  readonly id = input.required<string>();

  protected readonly entry = signal<RecipesLibraryStat | null>(null);
  protected readonly images = signal<LibraryImage[]>([]);
  protected readonly saving = signal(false);
  protected readonly mergeOpen = signal(false);
  protected readonly mergeResults = signal<RecipesLibraryStat[]>([]);

  protected readonly name = new FormControl('', { nonNullable: true });
  protected readonly mergeSearch = new FormControl('', { nonNullable: true });

  ngOnInit(): void {
    this.load();
    this.loadImages();
    this.mergeSearch.valueChanges
      .pipe(debounceTime(300), distinctUntilChanged())
      .subscribe(() => this.searchMerge());
  }

  /** Singular kind label key for the header badge. */
  protected readonly kindKey = computed(() =>
    this.kind() === 'ingredients' ? 'admin.library.kind.ingredient' : 'admin.library.kind.utensil',
  );
  /** Single image per entry (the backend enforces 0 or 1). */
  protected readonly image = computed<LibraryImage | null>(() => this.images()[0] ?? null);

  protected imgLoader(img: LibraryImage): (() => Observable<Blob>) | null {
    if (!img.id) {
      return null;
    }
    const imageId = img.id;
    return () => this.api.downloadImage(this.kind(), this.id(), imageId);
  }

  protected rename(): void {
    if (this.name.invalid || this.saving()) {
      return;
    }
    this.saving.set(true);
    this.api.rename(this.kind(), this.id(), this.name.value.trim()).subscribe({
      next: () => {
        this.saving.set(false);
        this.name.markAsPristine();
        this.toast('admin.library.renamed');
        this.load();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected upload(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    if (!file) {
      return;
    }
    this.api.uploadImage(this.kind(), this.id(), file).subscribe({
      next: () => {
        input.value = '';
        this.toast('admin.library.uploaded');
        this.loadImages();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected deleteImage(img: LibraryImage): void {
    if (!img.id) {
      return;
    }
    this.api.deleteImage(this.kind(), this.id(), img.id).subscribe({
      next: () => this.loadImages(),
      error: (err: ApiError) => this.error(err),
    });
  }

  protected openMerge(): void {
    this.mergeOpen.set(true);
    this.searchMerge();
  }

  protected doMerge(target: RecipesLibraryStat): void {
    if (!target.id) {
      return;
    }
    this.api.merge(this.kind(), this.id(), target.id).subscribe({
      next: () => {
        this.toast('admin.library.merged');
        void this.router.navigate(['/admin', this.kind()]);
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('admin.library.deleteConfirmHeader'),
      message: this.translate.instant('admin.library.deleteConfirm'),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () =>
        this.api.remove(this.kind(), this.id()).subscribe({
          next: () => {
            this.toast('admin.library.deleted');
            void this.router.navigate(['/admin', this.kind()]);
          },
          error: (err: ApiError) => this.error(err),
        }),
    });
  }

  private load(): void {
    this.api.get(this.kind(), this.id()).subscribe((e) => {
      this.entry.set(e);
      this.name.setValue(e.name ?? '');
      this.name.markAsPristine();
    });
  }

  private loadImages(): void {
    this.api.listImages(this.kind(), this.id()).subscribe((imgs) => this.images.set(imgs));
  }

  private searchMerge(): void {
    this.api
      .list(this.kind(), { q: this.mergeSearch.value.trim() || undefined, limit: 20 })
      .subscribe((res) => this.mergeResults.set((res.items ?? []).filter((r) => r.id !== this.id())));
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
