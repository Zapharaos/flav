import { ChangeDetectionStrategy, Component, computed, inject, OnInit, signal } from '@angular/core';
import { FormControl, FormsModule, ReactiveFormsModule, Validators } from '@angular/forms';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { InputText } from 'primeng/inputtext';
import { Skeleton } from 'primeng/skeleton';

import { FamilyFamilyGroupDetail } from '@core/api';
import { FamiliesStore, FamilyFacade } from '@core/family';
import { ApiError, AuthService } from '@core/auth';
import { apiErrorMessage } from '@core/i18n/error-message';
import { FamilyAvatarComponent } from '@shared/components/family-avatar/family-avatar.component';
import { FamilyRoleBadgeComponent } from '@shared/components/family-role-badge/family-role-badge.component';
import { RecipeFacade } from '@core/recipes';
import { ShareExistingDialogComponent } from '../notifications/share-existing-dialog.component';

/**
 * Lists every family group the user belongs to, each linking to its own detail
 * page. Creating a group is always available — a user may belong to several.
 */
@Component({
  selector: 'app-family-page',
  imports: [
    FormsModule,
    ReactiveFormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    InputText,
    Skeleton,
    FamilyAvatarComponent,
    FamilyRoleBadgeComponent,
    ShareExistingDialogComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './family-page.component.html',
})
export class FamilyPageComponent implements OnInit {
  private readonly facade = inject(FamilyFacade);
  private readonly store = inject(FamiliesStore);
  private readonly recipes = inject(RecipeFacade);
  private readonly auth = inject(AuthService);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);

  protected readonly loading = signal(true);
  protected readonly families = signal<FamilyFamilyGroupDetail[]>([]);
  protected readonly busy = signal(false);

  protected readonly createName = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required],
  });
  protected readonly createOpen = signal(false);
  /** The family just created, while its owner is asked about the recipes they already have. */
  protected readonly created = signal<{ id: string; name: string; recipes: number } | null>(null);

  protected openCreate(): void {
    this.createName.reset();
    this.createOpen.set(true);
  }

  private readonly currentUserId = computed(() => this.auth.currentUser()?.id);

  ngOnInit(): void {
    this.load();
  }

  private load(): void {
    this.loading.set(true);
    this.facade.listMyFamilies().subscribe({
      next: (list) => {
        this.families.set(list ?? []);
        this.loading.set(false);
      },
      error: (err: ApiError) => {
        this.error(err);
        this.families.set([]);
        this.loading.set(false);
      },
    });
  }

  /** The caller's own role in a group, used for the badge on each card. */
  protected myRole(f: FamilyFamilyGroupDetail): string {
    const uid = this.currentUserId();
    return (f.members ?? []).find((m) => m.userId === uid)?.role ?? 'member';
  }

  protected memberCount(f: FamilyFamilyGroupDetail): number {
    return (f.members ?? []).length;
  }

  protected createFamily(): void {
    if (this.createName.invalid || this.busy()) {
      return;
    }
    this.busy.set(true);
    const name = this.createName.value.trim();
    this.facade.createFamily(name).subscribe({
      next: ({ id }) => {
        this.busy.set(false);
        this.createName.reset();
        this.createOpen.set(false);
        this.toast('family.toast.created');
        this.store.invalidate();
        this.load();
        this.recipes.list({ limit: 1 }).subscribe(({ total }) => {
          if (total) {
            this.created.set({ id, name, recipes: total });
          }
        });
      },
      error: (err: ApiError) => {
        this.busy.set(false);
        this.error(err);
      },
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
