import { inject } from '@angular/core';
import { CanDeactivateFn } from '@angular/router';
import { TranslateService } from '@ngx-translate/core';
import { ConfirmationService } from 'primeng/api';

export interface UnsavedChanges {
  hasUnsavedChanges(): boolean;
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
      message: translate.instant('common.unsaved.message'),
      acceptLabel: translate.instant('common.unsaved.leave'),
      rejectLabel: translate.instant('common.unsaved.stay'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      accept: () => resolve(true),
      reject: () => resolve(false),
    }),
  );
};
