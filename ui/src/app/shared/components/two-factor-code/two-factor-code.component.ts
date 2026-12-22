import { ChangeDetectionStrategy, Component, computed, input, model, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { TranslatePipe } from '@ngx-translate/core';
import { InputOtp } from 'primeng/inputotp';
import { InputText } from 'primeng/inputtext';

/** Second factor field: the 6 digits of the authenticator app, or a recovery code. */
@Component({
  selector: 'app-two-factor-code',
  imports: [FormsModule, TranslatePipe, InputOtp, InputText],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-2">
      @if (recovery()) {
        <label for="recovery-code" class="text-sm font-medium">
          {{ 'auth.twoFactor.recoveryLabel' | translate }}
        </label>
        <input
          pInputText
          id="recovery-code"
          name="recovery-code"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          maxlength="11"
          placeholder="xxxxx-xxxxx"
          class="w-full"
          [attr.aria-invalid]="invalid()"
          [ngModel]="code()"
          (ngModelChange)="code.set($event.trim())" />
      } @else {
        <span id="two-factor-code-label" class="text-sm font-medium">
          {{ 'auth.twoFactor.codeLabel' | translate }}
        </span>
        <div role="group" aria-labelledby="two-factor-code-label">
          <p-inputotp
            name="two-factor-code"
            class="flex justify-between"
            [integerOnly]="true"
            [length]="6"
            [autofocus]="autofocus()"
            [ngModel]="code()"
            (ngModelChange)="onDigits($event)" />
        </div>
      }
      @if (invalid()) {
        <small role="alert" class="text-red-500">{{ 'errors.two-factor-code-invalid' | translate }}</small>
      }
      @if (allowRecovery()) {
        <button
          type="button"
          class="self-start text-sm text-primary-500 hover:underline"
          (click)="toggle()">
          {{ (recovery() ? 'auth.twoFactor.useApp' : 'auth.twoFactor.useRecovery') | translate }}
        </button>
      }
    </div>
  `,
})
export class TwoFactorCodeComponent {
  readonly code = model('');
  readonly invalid = input(false);
  readonly allowRecovery = input(true);
  readonly autofocus = input(false);
  /** Emits once the 6 digits are typed. */
  readonly completed = output<void>();

  private readonly recoveryChosen = signal(false);
  readonly recovery = computed(() => this.allowRecovery() && this.recoveryChosen());
  readonly complete = computed(() =>
    this.recovery() ? this.code().length > 0 : /^\d{6}$/.test(this.code()),
  );

  protected onDigits(value: string | null): void {
    if ((value ?? '') === this.code()) {
      return;
    }
    this.code.set(value ?? '');
    if (this.complete()) {
      this.completed.emit();
    }
  }

  protected toggle(): void {
    this.recoveryChosen.update((v) => !v);
    this.code.set('');
  }
}
