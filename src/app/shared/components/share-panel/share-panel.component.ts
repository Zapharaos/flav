import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { Checkbox } from 'primeng/checkbox';

import { InfoHintComponent } from '@shared/components/info-hint/info-hint.component';
import { VocabService } from '@shared/vocab/vocab.service';

/** One existing grant, normalized from the various *Share DTOs. */
export interface ShareEntry {
  userId: string;
  email?: string;
  name?: string;
  permission?: string;
  includeNote?: boolean;
}

export interface ShareRequest {
  email: string;
  permission: string;
  includeNote: boolean;
}

/**
 * Generic sharing panel: lists recipients and lets the owner add a grant by
 * email (read/edit, optional include-note) or revoke one. The parent owns all
 * API calls and feeds `shares` back in after each mutation.
 */
@Component({
  selector: 'app-share-panel',
  imports: [
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    InputText,
    Select,
    Checkbox,
    InfoHintComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-4">
      @if (canManage()) {
        <form [formGroup]="form" (ngSubmit)="submit()" class="flex flex-col gap-3">
          <div class="flex flex-col sm:flex-row gap-2">
            <input
              pInputText
              pSize="small"
              type="email"
              formControlName="email"
              [placeholder]="'share.emailPlaceholder' | translate"
              class="flex-1" />
            <p-select
              size="small"
              formControlName="permission"
              [options]="permissionOptions()"
              optionLabel="label"
              optionValue="value"
              styleClass="sm:w-40" />
            <p-button
              type="submit"
              size="small"
              icon="pi pi-share-alt"
              [label]="'share.add' | translate"
              [loading]="saving()"
              [disabled]="saving() || form.invalid" />
          </div>
          @if (allowIncludeNote()) {
            <label class="flex items-center gap-2 text-sm text-surface-600 dark:text-surface-300">
              <p-checkbox formControlName="includeNote" [binary]="true" />
              {{ 'share.includeNote' | translate }}
              <app-info-hint [text]="'share.includeNoteHint' | translate" />
            </label>
          }
        </form>
      }

      <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800">
        @for (s of shares(); track s.userId) {
          <li class="flex items-center gap-3 py-3 first:pt-0">
            <span
              class="inline-flex items-center justify-center w-8 h-8 rounded-full bg-surface-100 dark:bg-surface-800 text-xs uppercase shrink-0">
              <i class="pi pi-user text-surface-500"></i>
            </span>
            <div class="flex flex-col min-w-0 flex-1">
              <span class="text-sm font-medium truncate">{{ s.name || s.email }}</span>
              <span class="text-xs text-surface-500 truncate">
                {{ 'share.permission.' + (s.permission || 'read') | translate }}
                @if (allowIncludeNote() && s.includeNote) {
                  · {{ 'share.noteIncluded' | translate }}
                }
              </span>
            </div>
            @if (canManage()) {
              <p-button
                size="small"
                severity="danger"
                [text]="true"
                icon="pi pi-times"
                (onClick)="remove.emit(s.userId)" />
            }
          </li>
        } @empty {
          <li class="py-4 text-center text-sm text-surface-500">{{ 'share.empty' | translate }}</li>
        }
      </ul>
    </div>
  `,
})
export class SharePanelComponent {
  private readonly vocab = inject(VocabService);

  readonly shares = input<ShareEntry[]>([]);
  readonly allowIncludeNote = input(false);
  readonly canManage = input(true);
  readonly saving = input(false);

  readonly add = output<ShareRequest>();
  readonly remove = output<string>();

  protected readonly permissionOptions = this.vocab.permissionOptions;

  protected readonly form = new FormGroup({
    email: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.email],
    }),
    permission: new FormControl<string>('read', { nonNullable: true }),
    includeNote: new FormControl(false, { nonNullable: true }),
  });

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const { email, permission, includeNote } = this.form.getRawValue();
    this.add.emit({ email, permission, includeNote });
    this.form.reset({ email: '', permission: 'read', includeNote: false });
  }
}
