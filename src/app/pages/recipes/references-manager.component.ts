import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { ColorPicker } from 'primeng/colorpicker';
import { InputText } from 'primeng/inputtext';

import { ReferencesService, RecipesReference } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { ReferenceKind, REFERENCE_KINDS } from '@shared/vocab/vocab';

const DEFAULT_COLOR = '#6366f1';

@Component({
  selector: 'app-references-manager',
  imports: [FormsModule, TranslatePipe, ButtonModule, ColorPicker, InputText],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <header class="flex flex-col gap-1">
        <h1 class="text-xl font-semibold tracking-tight m-0">{{ 'references.title' | translate }}</h1>
        <p class="text-sm text-surface-500 dark:text-surface-400 m-0">{{ 'references.subtitle' | translate }}</p>
      </header>

      <nav class="flex gap-1 border-b border-surface-200 dark:border-surface-800 -mb-px">
        @for (opt of kindOptions(); track opt.value) {
          <button
            type="button"
            (click)="selectKind(opt.value)"
            class="px-4 py-2.5 text-sm border-b-2 transition-colors whitespace-nowrap"
            [class]="
              kind === opt.value
                ? '!border-primary-500 !text-primary-500 font-medium'
                : 'border-transparent text-surface-500 dark:text-surface-400 hover:text-surface-800 dark:hover:text-surface-200'
            ">
            {{ opt.label }}
          </button>
        }
      </nav>

      <p class="text-sm text-surface-500 dark:text-surface-400 -mt-2 flex items-start gap-2">
        <i class="pi pi-info-circle text-primary-500 mt-0.5 !text-xs"></i>
        <span>{{ 'references.desc.' + kind | translate }}</span>
      </p>

      <section class="rounded-xl border border-surface-200 dark:border-surface-800 p-6 flex flex-col gap-4">
        <div class="flex flex-wrap items-end gap-2">
          <div class="flex flex-col gap-1.5 flex-1 min-w-[12rem]">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'references.name' | translate }}</label>
            <input pInputText [(ngModel)]="newName" class="w-full" (keydown.enter)="create()" />
          </div>
          <div class="flex flex-col gap-1.5">
            <label class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'references.color' | translate }}</label>
            <p-colorpicker [(ngModel)]="pickerColor" format="hex" [appendTo]="'body'" />
          </div>
          <p-button [label]="'references.add' | translate" icon="pi pi-plus" (onClick)="create()" [disabled]="!newName.trim() || saving()" [loading]="saving()" />
        </div>

        <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800">
          @for (ref of items(); track ref.id) {
            <li class="flex items-center gap-3 py-3 first:pt-0">
              <span class="w-4 h-4 rounded-full shrink-0 border border-surface-200 dark:border-surface-700" [style.background]="ref.color || defaultColor"></span>
              <span class="flex-1 text-sm">{{ ref.name }}</span>
              <button type="button" class="text-surface-400 hover:text-red-500 px-1" (click)="confirmDelete(ref)">
                <i class="pi pi-trash"></i>
              </button>
            </li>
          } @empty {
            <li class="py-6 text-center text-sm text-surface-500">{{ 'references.empty' | translate }}</li>
          }
        </ul>
      </section>
    </div>
  `,
})
export class ReferencesManagerComponent implements OnInit {
  private readonly api = inject(ReferencesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  protected readonly defaultColor = DEFAULT_COLOR;
  protected kind: ReferenceKind = 'cuisine';
  protected newName = '';
  protected newColor = DEFAULT_COLOR;

  /**
   * PrimeNG's color picker stores the hex value without a leading `#`, while the
   * backend/UI use `#RRGGBB`. This accessor bridges the two representations.
   */
  protected get pickerColor(): string {
    return this.newColor.replace('#', '');
  }
  protected set pickerColor(value: string) {
    this.newColor = value ? (value.startsWith('#') ? value : `#${value}`) : DEFAULT_COLOR;
  }

  protected readonly items = signal<RecipesReference[]>([]);
  protected readonly saving = signal(false);

  protected readonly kindOptions = signal(
    REFERENCE_KINDS.map((value) => ({ label: this.translate.instant('references.kind.' + value), value })),
  );

  ngOnInit(): void {
    this.load();
  }

  protected selectKind(kind: ReferenceKind): void {
    if (this.kind === kind) {
      return;
    }
    this.kind = kind;
    this.load();
  }

  protected load(): void {
    this.api.listReferences(this.kind).subscribe((refs) => this.items.set(refs));
  }

  protected create(): void {
    const name = this.newName.trim();
    if (!name || this.saving()) {
      return;
    }
    this.saving.set(true);
    this.api.createReference(this.kind, { name, color: this.newColor }).subscribe({
      next: () => {
        this.saving.set(false);
        this.newName = '';
        this.newColor = DEFAULT_COLOR;
        this.toast('references.created');
        this.load();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected confirmDelete(ref: RecipesReference): void {
    this.confirmation.confirm({
      header: this.translate.instant('references.deleteConfirmHeader'),
      message: this.translate.instant('references.deleteConfirm', { name: ref.name }),
      icon: 'pi pi-exclamation-triangle',
      acceptButtonStyleClass: 'p-button-danger',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.remove(ref),
    });
  }

  private remove(ref: RecipesReference): void {
    if (!ref.id) {
      return;
    }
    this.api.deleteReference(this.kind, ref.id).subscribe({
      next: () => {
        this.toast('references.deleted');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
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
