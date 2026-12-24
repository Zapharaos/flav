import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Location } from '@angular/common';
import { Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { ConfirmationService, MessageService } from 'primeng/api';

import {
  HandlersSharedRecipeResponse,
  RecipesRecipeShare,
  RecipesService,
  RecipeSharingService,
} from '@core/api';
import { Observable } from 'rxjs';

import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { FamiliesStore } from '@core/family';
import { apiErrorMessage } from '@core/i18n/error-message';
import { absoluteUrl } from '@shared/utils/url';
import { canEdit } from '@shared/utils/permission';
import { ShareDialogComponent } from '@shared/components/share-dialog/share-dialog.component';
import { ShareEntry, ShareRequest } from '@shared/components/share-dialog/share-types';
import { MakeVersionDialogComponent } from './make-version-dialog.component';
import { RecipeDetailSkeletonComponent } from './recipe-detail-skeleton.component';
import { RecipeViewComponent } from './recipe-view.component';

@Component({
  selector: 'app-recipe-detail',
  imports: [
    TranslatePipe,
    MakeVersionDialogComponent,
    RecipeDetailSkeletonComponent,
    ShareDialogComponent,
    RecipeViewComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-detail.component.html',
})
export class RecipeDetailComponent {
  private readonly recipesApi = inject(RecipesService);
  private readonly sharingApi = inject(RecipeSharingService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly location = inject(Location);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);

  readonly id = input.required<string>();

  /** Absolute URL of this page, offered for copy / native share. */
  protected readonly shareUrl = computed(() => absoluteUrl('/app/recipes/' + this.id()));

  protected readonly recipe = signal<HandlersSharedRecipeResponse | null>(null);
  /** Viewer's effective permission on this recipe ('owner' | 'edit' | 'read'). */
  protected readonly permission = signal<string | undefined>(undefined);
  protected readonly loading = signal(false);
  protected readonly copying = signal(false);
  protected readonly versionOpen = signal(false);

  /** The viewer owns the recipe (empty permission = the owner's own read). */
  protected readonly owns = computed(() => {
    const p = this.permission();
    return !p || p === 'owner';
  });

  private readonly families = inject(FamiliesStore);
  /** Family grants are the owner's call — recipients get a 403. */
  protected readonly canShareFamilies = computed(
    () => this.owns() && this.families.families().length > 0,
  );

  // ── Family grants on the share dialog (per-group toggles) ─────────────────
  protected readonly shareFamilyIds = signal<string[]>([]);
  protected readonly familySharing = signal(false);

  private reloadFamilyShares(): void {
    this.sharingApi.listRecipeFamilyShares(this.id()).subscribe({
      next: (ids) => this.shareFamilyIds.set(ids ?? []),
      error: () => {},
    });
  }

  /** Grant/revoke one group. Both endpoints are idempotent and return 204. */
  protected onGrantFamily(familyId: string): void {
    this.mutateFamilyShare(this.sharingApi.shareRecipeWithFamily(this.id(), familyId));
  }

  protected onRevokeFamily(familyId: string): void {
    this.mutateFamilyShare(this.sharingApi.unshareRecipeFromFamily(this.id(), familyId));
  }

  private mutateFamilyShare(req: Observable<unknown>): void {
    this.familySharing.set(true);
    req.subscribe({
      next: () => {
        this.familySharing.set(false);
        this.reloadFamilyShares();
      },
      error: (err: ApiError) => {
        this.familySharing.set(false);
        this.error(err);
        this.reloadFamilyShares();
      },
    });
  }

  /** The viewer may edit (owner or an 'edit' share grant). */
  protected readonly mayEdit = computed(() => this.owns() || canEdit(this.permission()));
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesRecipeShare[]>([]);

  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
    })),
  );

  constructor() {
    // The router keeps this component when going from a recipe to one of its versions.
    effect(() => {
      this.id();
      untracked(() => this.load());
    });
  }

  /** Go back to the previous in-app page, falling back to the recipe list. */
  protected goBack(): void {
    if (history.length > 1) {
      this.location.back();
    } else {
      void this.router.navigate(['/app/recipes']);
    }
  }

  /** Optimistically flip the favorite flag; revert + toast on failure. */
  protected toggleFavorite(): void {
    const r = this.recipe();
    if (!r?.id) {
      return;
    }
    const next = !r.isFavorite;
    this.recipe.set({ ...r, isFavorite: next });
    this.facade.setFavorite(r.id, next).subscribe({
      error: (err: ApiError) => {
        this.recipe.set({ ...r, isFavorite: !next });
        this.error(err);
      },
    });
  }

  protected openShare(): void {
    this.shareOpen.set(true);
  }

  protected doShare(req: ShareRequest): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharing.set(true);
    this.sharingApi
      .shareRecipe(id, { email: req.email, permission: req.permission })
      .subscribe({
        next: () => {
          this.sharing.set(false);
          // A permission change is not a new share — stay quiet.
          if (!req.update) {
            this.toast('share.shared');
          }
          this.loadShares();
        },
        error: (err: ApiError) => {
          this.sharing.set(false);
          this.error(err);
        },
      });
  }

  protected doUnshare(userId: string): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharingApi.unshareRecipe(id, userId).subscribe({
      next: () => {
        this.toast('share.revoked');
        this.loadShares();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected confirmDelete(): void {
    this.confirmation.confirm({
      header: this.translate.instant('recipes.deleteConfirmHeader'),
      message: this.translate.instant('recipes.deleteConfirm'),
      acceptButtonStyleClass: 'p-button-danger',
      rejectButtonStyleClass: 'p-button-outlined p-button-secondary',
      acceptLabel: this.translate.instant('common.delete'),
      rejectLabel: this.translate.instant('common.cancel'),
      accept: () => this.doDelete(),
    });
  }

  private doDelete(): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.recipesApi.deleteRecipe(id).subscribe({
      next: () => {
        this.toast('recipes.deleted');
        void this.router.navigate(['/app/recipes']);
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  /** Navigate to the edit form for this recipe. */
  protected edit(): void {
    const id = this.recipe()?.id;
    if (id) {
      void this.router.navigate(['/app/recipes', id, 'edit']);
    }
  }

  /** Duplicate one's own recipe at once; for someone else's, ask who sees the version. */
  protected copy(): void {
    if (this.owns()) {
      this.doCopy(false);
    } else {
      this.versionOpen.set(true);
    }
  }

  protected doCopy(keepPrivate: boolean): void {
    const version = !this.owns();
    const r = this.recipe();
    if (!r?.id || this.copying()) {
      return;
    }
    this.copying.set(true);
    this.recipesApi.copyRecipe(r.id, keepPrivate).subscribe({
      next: (copy) => {
        this.copying.set(false);
        this.versionOpen.set(false);
        this.toast(version ? 'recipes.version.created' : 'shared.recipes.copied');
        // A version is made to be changed: open it in the form.
        void this.router.navigate(['/app/recipes', copy.id, ...(version ? ['edit'] : [])]);
      },
      error: (err: ApiError) => {
        this.copying.set(false);
        this.error(err);
      },
    });
  }

  private load(): void {
    this.loading.set(true);
    this.recipesApi.getRecipe(this.id()).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.permission.set(r.permission);
        this.loading.set(false);
        // The header summarizes who has access, so the grants are page data now.
        // Owner-only: a recipient must not learn who else the owner shared with.
        if (this.owns()) {
          this.families.ensureLoaded();
          this.reloadFamilyShares();
          this.loadShares();
        }
      },
      error: () => this.loading.set(false),
    });
  }

  private loadShares(): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharingApi.listRecipeShares(id).subscribe((s) => this.shares.set(s));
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
