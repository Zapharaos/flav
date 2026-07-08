import { ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { RouterLink, Router } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Observable } from 'rxjs';
import { ConfirmationService, MessageService } from 'primeng/api';
import { ButtonModule } from 'primeng/button';
import { Dialog } from 'primeng/dialog';
import { Select } from 'primeng/select';

import {
  RecipesRecipeImage,
  RecipesRecipeShare,
  RecipesRecipeWithRelations,
  RecipesService,
  RecipeSharingService,
} from '@core/api';
import { ApiError } from '@core/auth';
import { RecipeFacade } from '@core/recipes';
import { apiErrorMessage } from '@core/i18n/error-message';
import { AuthImageComponent } from '@shared/components/auth-image/auth-image.component';
import { LibraryThumbComponent } from '@shared/components/library-thumb/library-thumb.component';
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
    FormsModule,
    RouterLink,
    TranslatePipe,
    ButtonModule,
    Dialog,
    Select,
    RecipeDetailSkeletonComponent,
    AuthImageComponent,
    LibraryThumbComponent,
    SharePanelComponent,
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

  readonly id = input.required<string>();

  protected readonly recipe = signal<RecipesRecipeWithRelations | null>(null);
  protected readonly loading = signal(false);
  protected readonly exporting = signal(false);
  protected readonly shareOpen = signal(false);
  protected readonly sharing = signal(false);
  protected readonly shares = signal<RecipesRecipeShare[]>([]);
  protected uploadRole = 'gallery';

  protected readonly roleOptions = computed(() =>
    (['cover', 'gallery'] as const).map((value) => ({
      label: this.vocab.label('recipes.images.role.', value),
      value,
    })),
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

  protected upload(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    const id = this.recipe()?.id;
    if (!file || !id) {
      return;
    }
    this.recipesApi.uploadRecipeImage(id, file, this.uploadRole).subscribe({
      next: () => {
        input.value = '';
        this.toast('recipes.images.uploaded');
        this.load();
      },
      error: (err: ApiError) => this.error(err),
    });
  }

  protected deleteImage(img: RecipesRecipeImage): void {
    const id = this.recipe()?.id;
    if (!id || !img.id) {
      return;
    }
    this.recipesApi.deleteRecipeImage(id, img.id).subscribe({
      next: () => this.load(),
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
