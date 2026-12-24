import { ChangeDetectionStrategy, Component, inject, input, model, output, signal } from '@angular/core';
import { FormControl, FormGroup, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Select } from 'primeng/select';

import { FamiliesStore } from '@core/family';
import { VocabService } from '@shared/vocab/vocab.service';
import { FamilySharesSelectComponent } from '@shared/components/family-shares-select/family-shares-select.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';

import { ShareEntry, ShareRequest } from './share-types';

/**
 * The sharing dialog for every shareable entity.
 *
 * Top to bottom: the family groups (a toggle chip each, saved at once), the people
 * (invite form, then their permission and a revoke button), and last the link.
 *
 * The parent owns all API calls and feeds `shares` / `familyIds` back in after
 * each mutation.
 *
 * Family sharing is opt-in via {@link showFamilies}: notebooks have no per-group
 * grants, and only the owner may change them elsewhere. A family grant carries no
 * permission and no include-note choice — it is always `edit` and always exposes
 * the owner's note — so a plain toggle is its whole model.
 *
 * When {@link shareUrl} is set, the footer offers the native share sheet (iOS /
 * Android, https only). The link grants nothing on its own.
 */
@Component({
  selector: 'app-share-dialog',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Select,
    FamilySharesSelectComponent,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <p-dialog
      [draggable]="false"
      [dismissableMask]="true"
      [visible]="visible()"
      (visibleChange)="onVisibleChange($event)"
      [modal]="true"
      [focusOnShow]="false"
      [style]="{ width: '36rem' }"
      [header]="header()">
      <div class="flex flex-col gap-5">
        <!-- Optional lead paragraph (entity-specific sharing caveats). -->
        <ng-content />

        <!-- Who has access: hidden in link-only mode, a recipient must not learn who else
             the owner shared with. -->
        @if (!linkOnly()) {
          @if (showFamilies() && families().length) {
            <section class="flex flex-col gap-2">
              <h3 class="m-0 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'sharing.section.families' | translate }}</h3>
              <app-family-shares-select
                [value]="familyIds()"
                [disabled]="!canManage() || familySaving()"
                [showPrivate]="false"
                (valueChange)="onFamiliesChange($event)" />
            </section>
          }

          <section class="flex flex-col gap-2">
            <h3 class="m-0 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'sharing.section.people' | translate }}</h3>
            @if (canManage()) {
              <form [formGroup]="form" (ngSubmit)="submit()" class="flex items-center gap-2">
                <input
                  pInputText
                  pSize="small"
                  type="email"
                  formControlName="email"
                  [placeholder]="'share.emailPlaceholder' | translate"
                  [attr.aria-label]="'share.emailPlaceholder' | translate"
                  class="flex-1 min-w-0" />
                <p-button
                  type="submit"
                  size="small"
                  [label]="'share.add' | translate"
                  [loading]="saving()"
                  [disabled]="saving() || form.invalid" />
              </form>
            }
            @if (shares().length) {
              <ul class="flex flex-col divide-y divide-surface-100 dark:divide-surface-800 list-none p-0 m-0">
                @for (s of shares(); track s.userId) {
                  <li class="flex items-center gap-3 py-2.5">
                    <app-user-avatar
                      [userId]="s.userId"
                      [name]="s.name || s.email || ''"
                      sizeClass="w-9 h-9 text-xs" />
                    <div class="flex flex-col min-w-0 flex-1">
                      <span class="text-sm font-medium truncate">{{ s.name || s.email }}</span>
                      <span class="text-xs text-surface-500 truncate">{{ s.email }}</span>
                    </div>
                    @if (canManage() && s.email) {
                      <!-- Re-sharing the same email updates the permission server-side. -->
                      <p-select
                        size="small"
                        [options]="permissionOptions()"
                        [ngModel]="s.permission || 'read'"
                        [ngModelOptions]="{ standalone: true }"
                        (ngModelChange)="setPermission(s, $event)"
                        optionLabel="label"
                        optionValue="value"
                        appendTo="body"
                        styleClass="w-28 shrink-0 text-xs" />
                    } @else {
                      <span class="shrink-0 text-xs text-surface-500">
                        {{ 'share.permission.' + (s.permission || 'read') | translate }}
                      </span>
                    }
                    @if (canManage()) {
                      <p-button
                        size="small"
                        severity="danger"
                        [text]="true"
                        icon="pi pi-user-minus"
                        [title]="'share.revoke' | translate"
                        [ariaLabel]="'share.revoke' | translate"
                        (onClick)="remove.emit(s.userId)" />
                    }
                  </li>
                }
              </ul>
            }
          </section>
        }

        @if (shareUrl(); as url) {
          <section class="flex flex-col gap-1.5">
            <h3 class="m-0 text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'share.linkLabel' | translate }}</h3>
            <div class="flex items-center gap-2">
              <input
                pInputText
                pSize="small"
                type="text"
                readonly
                [value]="url"
                [attr.aria-label]="'share.linkLabel' | translate"
                [title]="url"
                (click)="selectAll($event)"
                class="flex-1 min-w-0 text-xs text-surface-500" />
              <p-button
                size="small"
                severity="secondary"
                [outlined]="true"
                [icon]="copied() ? 'pi pi-check' : 'pi pi-copy'"
                [label]="(copied() ? 'share.copied' : 'share.copyLink') | translate"
                (onClick)="copyLink(url)" />
            </div>
            <span class="text-xs text-surface-400">{{ 'share.linkHint' | translate }}</span>
          </section>
        }
      </div>

      <ng-template pTemplate="footer">
        <div class="flex items-center justify-between gap-2 w-full">
          @if (canNativeShare && shareUrl(); as url) {
            <p-button
              size="small"
              icon="pi pi-share-ios"
              [label]="'share.sendLink' | translate"
              (onClick)="nativeShare(url)" />
          }
          <p-button
            class="ml-auto"
            size="small"
            severity="secondary"
            [text]="true"
            [label]="'common.close' | translate"
            (onClick)="visible.set(false)" />
        </div>
      </ng-template>
    </p-dialog>
  `,
})
export class ShareDialogComponent {
  private readonly store = inject(FamiliesStore);
  private readonly vocab = inject(VocabService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  readonly visible = model(false);
  readonly header = input('');

  // Families (listed first: sharing with a household is the common case)
  readonly showFamilies = input(false);
  readonly familyIds = input<string[]>([]);
  readonly familySaving = input(false);
  readonly grantFamily = output<string>();
  readonly revokeFamily = output<string>();

  // People
  readonly shares = input<ShareEntry[]>([]);
  readonly canManage = input(true);
  readonly saving = input(false);
  readonly add = output<ShareRequest>();
  readonly remove = output<string>();

  /** Absolute URL of the entity. Omit to hide the link row (e.g. the notebook). */
  readonly shareUrl = input<string>();
  /**
   * Strip the dialog down to the link: no families, no people. For recipients,
   * who may pass the page on but may neither see nor change who has access.
   */
  readonly linkOnly = input(false);

  protected readonly families = this.store.families;
  protected readonly permissionOptions = this.vocab.permissionOptions;

  protected readonly form = new FormGroup({
    email: new FormControl('', {
      nonNullable: true,
      validators: [Validators.required, Validators.email],
    }),
  });

  protected onVisibleChange(open: boolean): void {
    this.visible.set(open);
    if (open) {
      this.store.ensureLoaded();
      this.form.reset({ email: '' });
    }
  }

  /** The link field is readonly: clicking it should hand the whole URL to Ctrl+C. */
  protected selectAll(event: Event): void {
    (event.target as HTMLInputElement).select();
  }

  protected submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const { email } = this.form.getRawValue();
    // New grants start read-only; raise them afterwards from the recipient's menu.
    this.add.emit({ email, permission: 'read' });
    this.form.reset({ email: '' });
  }

  /**
   * Raise or lower a recipient's permission. There is no dedicated endpoint: the
   * server treats re-sharing the same email as an update, so this reuses `add`.
   */
  protected setPermission(entry: ShareEntry, permission: string): void {
    if (!entry.email || permission === (entry.permission || 'read')) {
      return;
    }
    this.add.emit({ email: entry.email, permission, update: true });
  }

  /** Each grant is saved on its own, so report the one group that was toggled. */
  protected onFamiliesChange(ids: string[]): void {
    const current = this.familyIds();
    const added = ids.find((id) => !current.includes(id));
    const removed = current.find((id) => !ids.includes(id));
    if (added) {
      this.grantFamily.emit(added);
    } else if (removed) {
      this.revokeFamily.emit(removed);
    }
  }

  /** The OS share sheet. Present on iOS/Android Safari & Chrome, https only. */
  protected readonly canNativeShare = typeof navigator !== 'undefined' && !!navigator.share;
  protected readonly copied = signal(false);

  protected async nativeShare(url: string): Promise<void> {
    try {
      await navigator.share({ title: this.header(), url });
    } catch {
      // The user dismissed the sheet, or the browser refused — nothing to report.
    }
  }

  protected async copyLink(url: string): Promise<void> {
    try {
      await navigator.clipboard.writeText(url);
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      this.messages.add({
        severity: 'error',
        summary: this.translate.instant('toast.error'),
        detail: this.translate.instant('share.copyFailed'),
      });
    }
  }
}
