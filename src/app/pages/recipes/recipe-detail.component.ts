import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { RouterLink, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';

import {
  RecipesRecipeImage,
  RecipesRecipeShare,
  RecipesRecipeWithRelations,
  RecipesService,
  RecipeSharingService,
} from '@core/api';
import { ApiError, AuthService } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { environment } from '@environments/environment';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
import { UserAvatarComponent } from '@shared/components/user-avatar/user-avatar.component';
import {
  ShareEntry,
  SharePanelComponent,
  ShareRequest,
} from '@shared/components/share-panel/share-panel.component';
import { VocabService } from '@shared/vocab/vocab.service';
import { RecipeDetailSkeletonComponent } from './recipe-detail-skeleton.component';

@Component({
  selector: 'app-recipe-detail',
  imports: [
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    RecipeDetailSkeletonComponent,
    AuthImageComponent,
    LibraryThumbComponent,
    SharePanelComponent,
    UserAvatarComponent,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './recipe-detail.component.html',
})
export class RecipeDetailComponent implements OnInit {
  private readonly recipesApi = inject(RecipesService);
  private readonly sharingApi = inject(RecipeSharingService);
  private readonly facade = inject(RecipeFacade);
  private readonly router = inject(Router);
  private readonly translate = inject(TranslateService);
  private readonly messages = inject(MessageService);
  private readonly confirmation = inject(ConfirmationService);
  protected readonly vocab = inject(VocabService);
  private readonly authService = inject(AuthService);

  readonly id = input.required<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly loading = signal(false);
  protected readonly exporting = signal(false);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesRecipeShare[]>([]);

  protected readonly mediaImages = computed(() =>
    (this.recipe()?.images ?? []).filter((img) => img.role !== 'video'),
  );

  protected readonly mediaVideos = computed(() =>
    (this.recipe()?.images ?? []).filter((img) => img.role === 'video'),
  );

  protected readonly orderedSteps = computed(() =>
    [...(this.recipe()?.steps ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  protected readonly orderedUtensils = computed(() =>
    [...(this.recipe()?.utensils ?? [])].sort((a, b) => (a.position ?? 0) - (b.position ?? 0)),
  );

  protected readonly shareEntries = computed<ShareEntry[]>(() =>
    this.shares().map((s) => ({
      userId: s.sharedWithId ?? '',
      email: s.sharedWithEmail,
      name: s.sharedWithName,
      permission: s.permission,
      includeNote: s.includeNote,
    })),
  );

  ngOnInit(): void {
    this.load();
  }

  protected imgLoader(recipeId: string, img: RecipesRecipeImage): (() => Observable<Blob>) | null {
    if (!img.id) {
      return null;
    }
    const imageId = img.id;
    return () => this.recipesApi.downloadRecipeImage(recipeId, imageId);
  }

  /**
   * Builds an authenticated media URL using the ?token= query param so that
   * <video src> can stream with native Range request support. Reading
   * authService.token() inside a template expression makes this reactive —
   * the URL regenerates automatically when the JWT changes (login / logout).
   */
  protected mediaUrl(recipeId: string, imageId: string): string {
    const token = this.authService.token();
    const path = `/api/v1/user/recipes/${recipeId}/images/${imageId}`;
    return token
      ? `${environment.apiUrl}${path}?token=${encodeURIComponent(token)}`
      : `${environment.apiUrl}${path}`;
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
    this.loadShares();
  }

  protected doShare(req: ShareRequest): void {
    const id = this.recipe()?.id;
    if (!id) {
      return;
    }
    this.sharing.set(true);
    this.sharingApi
      .shareRecipe(id, { email: req.email, permission: req.permission, includeNote: req.includeNote })
      .subscribe({
        next: () => {
          this.sharing.set(false);
          this.toast('share.shared');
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


  protected exportPdf(): void {
    const r = this.recipe();
    if (!r?.id || this.exporting()) {
      return;
    }
    this.exporting.set(true);
    this.recipesApi.exportRecipePDF(r.id).subscribe({
      next: (blob) => {
        this.exporting.set(false);
        this.downloadBlob(blob, `${this.slugify(r.title) || 'recipe'}.pdf`);
        this.toast('recipes.exported');
      },
      error: (err: ApiError) => {
        this.exporting.set(false);
        this.error(err);
      },
    });
  }

  private downloadBlob(blob: Blob, fileName: string): void {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  }

  private slugify(value: string | undefined): string {
    return (value ?? '')
      .normalize('NFD')
      .replace(/[̀-ͯ]/g, '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/(^-|-$)/g, '');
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

  private load(): void {
    this.loading.set(true);
    this.recipesApi.getRecipe(this.id()).subscribe({
      next: (r) => {
        this.recipe.set(r);
        this.loading.set(false);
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
