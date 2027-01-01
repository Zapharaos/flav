import { inject } from '@angular/core';
import { CanDeactivateFn } from '@angular/router';
import { TranslateService } from '@ngx-translate/core';
import { ConfirmationService } from 'primeng/api';

export interface UnsavedChanges {
  hasUnsavedChanges(): boolean;
  /** Translation key of what would be lost, when it is not everything. */
  unsavedMessage?(): string;
}

/** Asks before leaving a page whose changes are not saved. */
export const unsavedChangesGuard: CanDeactivateFn<UnsavedChanges> = (component) => {
  const confirmation = inject(ConfirmationService);
  const translate = inject(TranslateService);
  if (!component.hasUnsavedChanges()) {
    return true;
  }
  return new Promise<boolean>((resolve) =>
    confirmation.confirm({
      header: translate.instant('common.unsaved.header'),
      message: translate.instant(component.unsavedMessage?.() ?? 'common.unsaved.message'),
      acceptLabel: translate.instant('common.unsaved.leave'),
      rejectLabel: translate.instant('common.unsaved.stay'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      accept: () => resolve(true),
      reject: () => resolve(false),
    }),
  );
};
