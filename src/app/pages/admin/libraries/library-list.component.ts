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
import { ProgressSpinner } from 'primeng/progressspinner';

import { RecipesLibraryStat } from '@core/api';
import { LibraryAdminService, LibraryKind } from '@core/admin';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { TranslateService } from '@ngx-translate/core';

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
    ProgressSpinner,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-baseline gap-2">
          <h2 class="text-base font-semibold m-0">{{ 'admin.library.' + kind() + '.title' | translate }}</h2>
          <span class="text-sm text-surface-500 dark:text-surface-400">{{ 'admin.library.count' | translate: { count: count() } }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <label class="flex items-center gap-2 text-sm text-surface-500">
            <p-toggleswitch [(ngModel)]="unusedOnly" (ngModelChange)="reload()" />
            {{ 'admin.library.unusedOnly' | translate }}
          </label>
          <p-select [options]="sortOptions()" optionLabel="label" optionValue="value" [(ngModel)]="sort" (ngModelChange)="reload()" styleClass="w-44" />
          <span class="relative w-full sm:w-72">
            <i class="pi pi-search absolute left-3 top-1/2 -translate-y-1/2 text-surface-400 text-xs"></i>
            <input pInputText [formControl]="search" [placeholder]="'admin.library.searchPlaceholder' | translate" class="w-full !pl-9" />
          </span>
          <p-button size="small" icon="pi pi-plus" [label]="'admin.library.create' | translate" (onClick)="openCreate()" />
        </div>
      </div>

      <div class="rounded-xl border border-surface-200 dark:border-surface-800 overflow-hidden">
        @if (loading()) {
          <div class="flex justify-center py-12"><p-progressspinner strokeWidth="4" [style]="{ width: '2.25rem', height: '2.25rem' }" /></div>
        } @else {
          <p-table [value]="items()" [rowHover]="true" [tableStyle]="{ 'min-width': '40rem' }">
            <ng-template pTemplate="header">
              <tr>
                <th>{{ 'admin.library.name' | translate }}</th>
                <th class="text-right">{{ 'admin.library.usage' | translate }}</th>
                <th class="text-right">{{ 'admin.library.images' | translate }}</th>
                <th>{{ 'admin.library.updatedAt' | translate }}</th>
              </tr>
            </ng-template>
            <ng-template pTemplate="body" let-row>
              <tr class="cursor-pointer" (click)="open(row)">
                <td class="font-medium">{{ row.name }}</td>
                <td class="text-right">{{ row.usageCount ?? 0 }}</td>
                <td class="text-right text-surface-500">{{ row.imageCount ?? 0 }}</td>
                <td class="text-surface-500">{{ row.updatedAt | date: 'mediumDate' }}</td>
              </tr>
            </ng-template>
            <ng-template pTemplate="emptymessage">
              <tr><td colspan="4" class="text-center text-surface-500 py-8">{{ 'admin.library.empty' | translate }}</td></tr>
            </ng-template>
          </p-table>
        }
      </div>
      <p-paginator [rows]="pageSize" [totalRecords]="total()" [first]="offset()" (onPageChange)="onPage($event)" />
    </div>

    <p-dialog [visible]="createOpen()" (visibleChange)="createOpen.set($event)" [modal]="true" [style]="{ width: '26rem' }" [header]="'admin.library.create' | translate">
      <div class="flex flex-col gap-4 pt-2">
        <div class="flex flex-col gap-1.5">
          <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'admin.library.name' | translate }}</label>
          <input pInputText [(ngModel)]="newName" class="w-full" (keydown.enter)="submitCreate()" />
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <p-button type="button" size="small" severity="secondary" [text]="true" [label]="'common.cancel' | translate" (onClick)="createOpen.set(false)" />
          <p-button type="button" size="small" [label]="'admin.library.create' | translate" [loading]="saving()" [disabled]="saving() || !newName.trim()" (onClick)="submitCreate()" />
        </div>
      </div>
    </p-dialog>
  `,
})
export class LibraryListComponent {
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

  protected readonly sortOptions = computed(() =>
    [
      { value: 'name:asc', label: 'A → Z' },
      { value: 'usage:desc', label: '★ Usage' },
      { value: 'created:desc', label: '🕑 Recent' },
    ],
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
    this.createOpen.set(true);
  }

  protected submitCreate(): void {
    const name = this.newName.trim();
    if (!name || this.saving()) {
      return;
    }
    this.saving.set(true);
    this.api.create(this.kind(), name).subscribe({
      next: () => {
        this.saving.set(false);
        this.createOpen.set(false);
        this.messages.add({
          severity: 'success',
          summary: this.translate.instant('toast.success'),
          detail: this.translate.instant('admin.library.created'),
        });
        this.reload();
        this.api.count(this.kind()).subscribe((c) => this.count.set(c));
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
