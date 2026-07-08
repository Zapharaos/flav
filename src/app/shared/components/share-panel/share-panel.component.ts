import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';
import { Checkbox } from 'primeng/checkbox';

import { InfoHintComponent } from '@shared/components/info-hint/info-hint.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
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
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './share-panel.component.html',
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
