import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';

import { RecipesNotebookShare, RecipeSharingService } from '@core/api';
import { ApiError } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';

/**
 * Button + dialog to share the whole notebook (every current and future recipe).
 * Self-contained so it can drop into the recipes list header.
 */
@Component({
  selector: 'app-notebook-share-button',
  imports: [TranslatePipe, ButtonModule, ShareDialogComponent],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './notebook-share-button.component.html',
})
export class NotebookShareButtonComponent {
  private readonly api = inject(RecipeSharingService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  protected readonly dialogOpen = signal(false);
  protected readonly saving = signal(false);
  protected readonly shares = signal<RecipesNotebookShare[]>([]);

  protected readonly entries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  protected open(): void {
    this.dialogOpen.set(true);
    this.load();
  }

  protected doShare(req: ShareRequest): void {
    this.saving.set(true);
    this.api
      .shareNotebook({ email: req.email, permission: req.permission })
      .subscribe({
        next: () => {
          this.saving.set(false);
          // A permission change is not a new share — stay quiet.
          if (!req.update) {
            this.toast('share.shared');
          }
          this.load();
        },
        error: (err: ApiError) => {
          this.saving.set(false);
          this.error(err);
        },
      });
  }

  protected doUnshare(userId: string): void {
    this.api.unshareNotebook(userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  private load(): void {
    this.api.listNotebookShares().subscribe((s) => this.shares.set(s));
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
