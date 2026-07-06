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

import { RecipesLibraryStat } from '@core/api';
import { LibraryAdminService, LibraryImage, LibraryKind } from '@core/admin';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';

@Component({
  selector: 'app-admin-library-detail',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    ProgressSpinner,
    AuthImageComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (entry(); as e) {
      <div class="flex flex-col gap-6">
        <a [routerLink]="['/admin', kind()]" class="inline-flex items-center gap-1.5 text-sm text-surface-500 hover:text-primary-500 w-fit">
          <i class="pi pi-arrow-left text-xs"></i>{{ 'admin.library.' + kind() + '.title' | translate }}
        </a>

        <!-- General -->
        <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-5">
          <div class="flex flex-wrap items-center gap-4">
            <div class="flex flex-col gap-1.5 flex-1 min-w-[14rem]">
              <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'admin.library.name' | translate }}</label>
              <input pInputText [formControl]="name" class="w-full" />
            </div>
            <div class="flex gap-6 text-sm">
              <div class="flex flex-col"><span class="text-surface-400 text-xs">{{ 'admin.library.usage' | translate }}</span><span class="font-semibold">{{ e.usageCount ?? 0 }}</span></div>
              <div class="flex flex-col"><span class="text-surface-400 text-xs">{{ 'admin.library.images' | translate }}</span><span class="font-semibold">{{ e.imageCount ?? 0 }}</span></div>
            </div>
          </div>
          <div class="flex justify-end">
            <p-button size="small" [label]="'common.save' | translate" [loading]="saving()" [disabled]="saving() || name.invalid || name.pristine" (onClick)="rename()" />
          </div>
        </section>

        <!-- Images -->
        <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h2 class="text-base font-semibold m-0">{{ 'admin.library.imagesTitle' | translate }}</h2>
            <div class="flex items-center gap-2">
              <p-button size="small" severity="secondary" icon="pi pi-refresh" [label]="'admin.library.refetch' | translate" [loading]="refetching()" (onClick)="refetch()" />
              <input #libFileInput type="file" accept="image/*" class="hidden" (change)="upload($event)" />
              <p-button size="small" icon="pi pi-upload" [label]="'admin.library.upload' | translate" (onClick)="libFileInput.click()" />
            </div>
          </div>
          @if (images().length) {
            <div class="grid grid-cols-2 sm:grid-cols-4 gap-3">
              @for (img of images(); track img.id) {
                <div class="relative group aspect-square rounded-lg overflow-hidden border border-surface-200 dark:border-surface-800">
                  <app-auth-image [load]="imgLoader(img)" [alt]="img.fileName ?? ''" />
                  <button type="button" class="absolute top-1 right-1 w-6 h-6 rounded bg-black/60 text-white opacity-0 group-hover:opacity-100 transition-opacity" (click)="deleteImage(img)"><i class="pi pi-times text-xs"></i></button>
                </div>
              }
            </div>
          } @else {
            <p class="text-sm text-surface-500 m-0">{{ 'admin.library.imagesEmpty' | translate }}</p>
          }
        </section>

        <!-- Danger / merge -->
        <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-4">
          <h2 class="text-base font-semibold m-0">{{ 'admin.library.actions' | translate }}</h2>
          <div class="flex flex-wrap gap-2">
            <p-button size="small" severity="secondary" icon="pi pi-sitemap" [label]="'admin.library.merge' | translate" (onClick)="openMerge()" />
            <p-button size="small" severity="danger" icon="pi pi-trash" [label]="'common.delete' | translate" (onClick)="confirmDelete()" />
          </div>
        </section>
      </div>

      <!-- Merge dialog -->
      <p-dialog [visible]="mergeOpen()" (visibleChange)="mergeOpen.set($event)" [modal]="true" [style]="{ width: '30rem' }" [header]="'admin.library.mergeTitle' | translate">
        <p class="text-sm text-surface-500 dark:text-surface-400 mt-0 mb-3">{{ 'admin.library.mergeHint' | translate }}</p>
        <span class="relative w-full block mb-3">
          <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
          <input pInputText [formControl]="mergeSearch" [placeholder]="'admin.library.searchPlaceholder' | translate" class="w-full !pl-9" />
        </span>
        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 max-h-80 overflow-auto">
          @for (t of mergeResults(); track t.id) {
            <li class="flex items-center gap-3 py-2">
              <span class="flex-1 text-sm">{{ t.name }} <span class="text-xs text-surface-400">({{ t.usageCount ?? 0 }})</span></span>
              <p-button size="small" [text]="true" icon="pi pi-check" [label]="'admin.library.mergeInto' | translate" (onClick)="doMerge(t)" />
            </li>
          } @empty {
            <li class="py-4 text-center text-sm text-surface-500">{{ 'admin.library.empty' | translate }}</li>
          }
        </ul>
      </p-dialog>
    } @else {
      <div class="flex justify-center py-16"><p-progressspinner strokeWidth="4" [style]="{ width: '2.5rem', height: '2.5rem' }" /></div>
    }
  `,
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
  protected readonly refetching = signal(false);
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

  protected refetch(): void {
    this.refetching.set(true);
    this.api.refetchImage(this.kind(), this.id()).subscribe({
      next: () => {
        this.refetching.set(false);
        this.toast('admin.library.refetched');
        this.loadImages();
      },
      error: (err: ApiError) => {
        this.refetching.set(false);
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
