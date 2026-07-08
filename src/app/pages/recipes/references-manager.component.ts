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
  templateUrl: './references-manager.component.html',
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
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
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
