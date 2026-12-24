import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { ButtonModule } from 'primeng/button';
import { Checkbox } from 'primeng/checkbox';
import { Dialog } from 'primeng/dialog';

/** Asked before copying someone else's recipe: says who will see the version. */
@Component({
  selector: 'app-make-version-dialog',
  imports: [FormsModule, TranslatePipe, ButtonModule, Checkbox, Dialog],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-dialog [visible]="true" (visibleChange)="closed.emit()" [modal]="true" [draggable]="false"
      [style]="{ width: '28rem' }" [breakpoints]="{ '640px': '95vw' }" [header]="'recipes.version.make' | translate">
      <p class="mt-0 mb-4">{{ 'recipes.version.intro' | translate }}</p>
      <label class="flex items-start gap-3 cursor-pointer">
        <p-checkbox [binary]="true" [ngModel]="visible()" (ngModelChange)="visible.set($event)" />
        <span class="flex flex-col gap-0.5">
          <span class="text-sm font-medium">{{ 'recipes.version.show' | translate: { author: author() } }}</span>
          <span class="text-xs text-surface-500">{{ 'recipes.version.showHint' | translate }}</span>
        </span>
      </label>
      <ng-template #footer>
        <p-button size="small" severity="secondary" [text]="true" [label]="'common.cancel' | translate" (onClick)="closed.emit()" />
        <p-button size="small" [label]="'recipes.version.create' | translate" [loading]="busy()" [disabled]="busy()" (onClick)="create.emit(!visible())" />
      </ng-template>
    </p-dialog>
  `,
})
export class MakeVersionDialogComponent {
  /** Name of the author of the original. */
  readonly author = input('');
  readonly busy = input(false);
  /** Emits whether the version is kept private. */
  readonly create = output<boolean>();
  readonly closed = output<void>();

  protected readonly visible = signal(true);
}
