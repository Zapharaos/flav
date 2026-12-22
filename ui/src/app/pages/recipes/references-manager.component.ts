import { ChangeDetectionStrategy, Component, effect, ElementRef, inject, OnInit, signal, viewChild } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';

import { ReferencesService, RecipesReference } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { ReferenceKind, REFERENCE_KINDS } from '@shared/vocab/vocab';

@Component({
  selector: 'app-references-manager',
  imports: [FormsModule, TranslatePipe, ButtonModule, InputText],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './references-manager.component.html',
})
export class ReferencesManagerComponent implements OnInit {
  private readonly api = inject(ReferencesService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  protected kind: ReferenceKind = 'cuisine';
  protected newName = '';
  /** Id of the reference being renamed. */
  protected readonly editingId = signal<string | null>(null);
  protected editName = '';
  private readonly editInput = viewChild<ElementRef<HTMLInputElement>>('editInput');

  protected readonly items = signal<RecipesReference[]>([]);
  protected readonly saving = signal(false);

  protected readonly kindOptions = signal(
    REFERENCE_KINDS.map((value) => ({ label: this.translate.instant('references.kind.' + value), value })),
  );

  constructor() {
    // The autofocus attribute only works once per page load.
    effect(() => this.editInput()?.nativeElement.focus());
  }

  ngOnInit(): void {
    this.load();
  }

  protected selectKind(kind: ReferenceKind): void {
    if (this.kind === kind) {
      return;
    }
    this.kind = kind;
    this.editingId.set(null);
    this.load();
  }

  protected load(): void {
    const kind = this.kind;
    this.api.listReferences(kind).subscribe((refs) => {
      if (kind === this.kind) {
        this.items.set(refs);
      }
    });
  }

  protected create(): void {
    const name = this.newName.trim();
    if (!name || this.saving()) {
      return;
    }
    this.saving.set(true);
    this.api.createReference(this.kind, { name }).subscribe({
      next: () => {
        this.saving.set(false);
        this.newName = '';
        this.toast('references.created');
        this.load();
      },
      error: (err: ApiError) => {
        this.saving.set(false);
        this.error(err);
      },
    });
  }

  protected startRename(ref: RecipesReference): void {
    this.editName = ref.name ?? '';
    this.editingId.set(ref.id ?? null);
  }

  protected rename(ref: RecipesReference): void {
    const name = this.editName.trim();
    if (!ref.id || !name || this.saving()) {
      return;
    }
    if (name === ref.name) {
      this.editingId.set(null);
      return;
    }
    this.saving.set(true);
    // The update replaces the whole reference: send the color back as it is.
    this.api.updateReference(this.kind, ref.id, { name, color: ref.color }).subscribe({
      next: () => {
        this.saving.set(false);
        this.editingId.set(null);
        this.toast('references.renamed');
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
