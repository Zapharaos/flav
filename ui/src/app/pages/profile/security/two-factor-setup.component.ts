import { ChangeDetectionStrategy, Component, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Password } from 'primeng/password';
import { Skeleton } from 'primeng/skeleton';
import { Step, StepList, Stepper } from 'primeng/stepper';

import { TwofactorSetup, TwoFactorService } from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { TwoFactorCodeComponent } from '@shared/components/two-factor-code/two-factor-code.component';
import { copyToClipboard } from '@shared/utils/clipboard';
import { applyServerFieldError } from '@shared/utils/server-errors';

import { RecoveryCodesComponent } from './recovery-codes.component';
import { SecurityPageHeaderComponent } from './security-page-header.component';

/**
 * Enable two-factor authentication: enter the current password (not for SSO accounts), link the authenticator app (QR code, then a first
 * code), then show the recovery codes once. The QR code comes from the Flav backend:
 * nothing is sent to a third party.
 */
@Component({
  selector: 'app-two-factor-setup',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    Password,
    Skeleton,
    Stepper,
    StepList,
    Step,
    TwoFactorCodeComponent,
    RecoveryCodesComponent,
    SecurityPageHeaderComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-6">
      <app-security-page-header
        title="profile.twoFactor.setup.pageTitle"
        description="profile.twoFactor.description" />

      <section
        class="rounded-xl border border-surface-200 dark:border-surface-800 bg-surface-0 dark:bg-surface-900/40 p-6 sm:p-8 flex flex-col gap-8">
        <p-stepper [value]="recoveryCodes() ? 2 : 1" [linear]="true" class="w-full max-w-[32rem] self-center">
          <p-step-list>
            <p-step [value]="1">{{ 'profile.twoFactor.setup.stepLink' | translate }}</p-step>
            <p-step [value]="2">{{ 'profile.twoFactor.setup.stepRecovery' | translate }}</p-step>
          </p-step-list>
        </p-stepper>

        <div class="w-full max-w-[32rem] self-center">
          @if (recoveryCodes(); as codes) {
            <app-recovery-codes [codes]="codes" />
            <div class="flex justify-end pt-6">
              <p-button
                icon="pi pi-check"
                [label]="'profile.twoFactor.recovery.saved' | translate"
                (onClick)="leave()" />
            </div>
          } @else if (setup(); as s) {
            <div class="flex flex-col gap-6">
              <ol class="m-0 pl-5 list-decimal flex flex-col gap-1 text-sm text-surface-600 dark:text-surface-300">
                <li>{{ 'profile.twoFactor.setup.install' | translate }}</li>
                <li>{{ 'profile.twoFactor.setup.scan' | translate }}</li>
                <li>{{ 'profile.twoFactor.setup.code' | translate }}</li>
              </ol>

              <div class="flex flex-col items-center gap-3">
                <img
                  [src]="s.qrCode"
                  width="192"
                  height="192"
                  class="rounded-lg bg-white p-2"
                  [alt]="'profile.twoFactor.setup.qrAlt' | translate" />
                <span class="text-xs text-surface-500 dark:text-surface-400">
                  {{ 'profile.twoFactor.setup.manual' | translate }}
                </span>
                <div class="flex items-center gap-2">
                  <code
                    class="rounded-md bg-surface-100 dark:bg-surface-800 px-3 py-2 font-mono text-xs break-words">
                    {{ groupSecret(s.secret) }}
                  </code>
                  <p-button
                    size="small"
                    severity="secondary"
                    [text]="true"
                    icon="pi pi-copy"
                    [ariaLabel]="'profile.twoFactor.setup.copySecret' | translate"
                    (onClick)="copySecret(s.secret)" />
                </div>
              </div>

              <form class="flex flex-col gap-4" (ngSubmit)="confirm()">
                <app-two-factor-code
                  #field
                  [(code)]="code"
                  [invalid]="codeError()"
                  [allowRecovery]="false"
                  (completed)="confirm()" />
                <p-button
                  type="submit"
                  styleClass="w-full"
                  [loading]="busy()"
                  [disabled]="!field.complete()"
                  [label]="'profile.twoFactor.setup.confirm' | translate" />
              </form>
            </div>
          } @else if (!isSso()) {
            <form class="flex flex-col gap-4" [formGroup]="form" (ngSubmit)="begin()">
              <div class="flex flex-col gap-1.5">
                <label for="setupPassword" class="text-xs font-medium uppercase tracking-wide text-surface-500">
                  {{ 'password.current' | translate }}
                </label>
                <p-password
                  inputId="setupPassword"
                  formControlName="currentPassword"
                  [feedback]="false"
                  [toggleMask]="true"
                  autocomplete="current-password"
                  styleClass="w-full"
                  [inputStyleClass]="'w-full'" />
                @if (passwordError(); as message) {
                  <small role="alert" class="text-red-500">{{ message }}</small>
                }
              </div>
              <p-button
                type="submit"
                styleClass="w-full"
                [loading]="busy()"
                [label]="'profile.twoFactor.setup.continue' | translate" />
            </form>
          } @else {
            <div class="flex flex-col items-center gap-4">
              <p-skeleton width="12rem" height="12rem" />
              <p-skeleton width="100%" height="3rem" />
            </div>
          }
        </div>
      </section>
    </div>
  `,
})
export class TwoFactorSetupComponent implements OnInit {
  private readonly api = inject(TwoFactorService);
  private readonly auth = inject(AuthService);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  protected readonly isSso = this.auth.isSso;
  protected readonly form = new FormGroup({
    currentPassword: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
  });
  protected readonly passwordError = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly setup = signal<TwofactorSetup | null>(null);
  protected readonly recoveryCodes = signal<string[] | null>(null);
  protected readonly code = signal('');
  protected readonly codeError = signal(false);

  ngOnInit(): void {
    if (this.isSso()) {
      this.begin();
    }
  }

  /** Asks for a new secret each time: an abandoned setup stays unused. */
  protected begin(): void {
    if (this.busy()) {
      return;
    }
    if (!this.isSso() && !this.form.getRawValue().currentPassword) {
      this.passwordError.set(this.translate.instant('validation.required'));
      return;
    }
    this.busy.set(true);
    this.passwordError.set(null);
    this.api.beginTwoFactorSetup(this.form.getRawValue()).subscribe({
      next: (setup) => {
        this.busy.set(false);
        this.setup.set(setup);
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        if (applyServerFieldError(this.form, err, this.translate)) {
          this.passwordError.set(this.form.controls.currentPassword.getError('server'));
          return;
        }
        this.toast('error', apiErrorMessage(this.translate, err));
        this.leave();
      },
    });
  }

  protected confirm(): void {
    const code = this.code();
    if (!code || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.codeError.set(false);
    this.api.confirmTwoFactorSetup({ code }).subscribe({
      next: (res) => {
        this.busy.set(false);
        this.recoveryCodes.set(res.recoveryCodes ?? []);
        this.toast('success', this.translate.instant('profile.twoFactor.messages.enabled'));
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        this.code.set('');
        if (err.code === 'two-factor-code-invalid') {
          this.codeError.set(true);
        } else {
          this.toast('error', apiErrorMessage(this.translate, err));
        }
      },
    });
  }

  protected leave(): void {
    void this.router.navigateByUrl('/app/profile/security');
  }

  /** "JBSW Y3DP ..." is easier to type in an authenticator app. */
  protected groupSecret(secret = ''): string {
    return secret.replace(/(.{4})/g, '$1 ').trim();
  }

  protected copySecret(secret = ''): void {
    void copyToClipboard(secret, this.messages, this.translate);
  }

  private toast(severity: 'success' | 'error', detail: string): void {
    this.messages.add({ severity, summary: this.translate.instant('toast.' + severity), detail });
  }
}
